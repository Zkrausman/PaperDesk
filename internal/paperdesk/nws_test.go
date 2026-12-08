package paperdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type testRoundTripper func(*http.Request) (*http.Response, error)

func (f testRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Header: make(http.Header)}
}
func demoOffice() OfficeProfile {
	return OfficeProfile{Version: 1, Configured: true, City: "Demo Harbor", PostalCode: "12345", Latitude: 10.123, Longitude: -20.567, Zone: "America/New_York", WeatherProvider: "nws"}
}

var nwsTestTime = time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)

const fakePoints = `{"properties":{"forecast":"https://api.weather.gov/gridpoints/XYZ/12,34/forecast","timeZone":"America/New_York"}}`
const fakeForecast = `{"properties":{"updateTime":"2026-03-08T03:30:00Z","generatedAt":"2026-03-08T07:55:00Z","periods":[
 {"startTime":"2026-03-08T06:00:00-04:00","endTime":"2026-03-08T18:00:00-04:00","isDaytime":true,"temperature":50,"temperatureUnit":"F","probabilityOfPrecipitation":{"unitCode":"wmoUnit:percent","value":25}},
 {"startTime":"2026-03-08T18:00:00-04:00","endTime":"2026-03-09T06:00:00-04:00","isDaytime":false,"temperature":{"unitCode":"wmoUnit:degC","value":2},"probabilityOfPrecipitation":{"unitCode":"wmoUnit:percent","value":60}},
 {"startTime":"2026-03-09T18:00:00-04:00","endTime":"2026-03-10T06:00:00-04:00","isDaytime":false,"temperature":32,"temperatureUnit":"F","probabilityOfPrecipitation":{"unitCode":"wmoUnit:percent","value":null}}
 ]}}`

func TestNWSFetchContractAndAggregation(t *testing.T) {
	var paths []string
	transport := testRoundTripper(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.URL.Scheme != "https" || r.URL.Host != "api.weather.gov" || r.URL.RawQuery != "" || r.Header.Get("User-Agent") == "" || r.Header.Get("Accept") != "application/geo+json" {
			t.Fatal(r)
		}
		paths = append(paths, r.URL.Path)
		if len(paths) == 1 {
			return mockResponse(200, fakePoints), nil
		}
		return mockResponse(200, fakeForecast), nil
	})
	n := &NWSFetcher{client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	w, e := n.Fetch(context.Background(), demoOffice(), nwsTestTime)
	if e != nil || len(paths) != 2 || paths[0] != "/points/10.12,-20.57" || paths[1] != "/gridpoints/XYZ/12,34/forecast" {
		t.Fatal(paths, e)
	}
	if w.Place != "Demo Harbor" || w.StartDate != "2026-03-08" || w.IssuedAt.Format(time.RFC3339) != "2026-03-08T03:30:00Z" || len(w.Days) != 7 || w.Status(nwsTestTime).Stale {
		t.Fatal(w)
	}
	a, b := w.Days[0], w.Days[1]
	if *a.HighC != 10 || *a.LowC != 2 || *a.Rain != 60 || b.HighC != nil || *b.LowC != 0 || b.Rain != nil || w.Days[6].HighC != nil {
		t.Fatal(a, b, w.Days[6])
	}
	svg, e := renderWeather(DefaultConfig().Scenes[0], &w, nwsTestTime, WeatherStatus{Provider: "nws", Available: true})
	if e != nil || !strings.Contains(svg, "NWS FORECAST") || !strings.Contains(svg, "PRECIP MAX") || !strings.Contains(svg, "50°") || !strings.Contains(svg, "60%") || !strings.Contains(svg, "03:30") && !strings.Contains(svg, "22:30") {
		t.Fatal(e, svg)
	}
}
func TestNWSRejectsUnexpectedProviderLinksAndResponses(t *testing.T) {
	for _, u := range []string{"http://api.weather.gov/gridpoints/XYZ/12,34/forecast", "https://example.invalid/gridpoints/XYZ/12,34/forecast", "https://api.weather.gov/alerts", "https://api.weather.gov/gridpoints/XYZ/12,34/forecast/hourly", "https://api.weather.gov/gridpoints/XYZ/12,34/forecast?extra=1"} {
		if _, e := nwsPath(u); e == nil {
			t.Fatal("accepted unexpected provider link", u)
		}
	}
	for _, tc := range []struct {
		code int
		body string
		want string
	}{{429, "{}", "nws-rate-limited"}, {503, "{}", "nws-unavailable"}, {200, strings.Repeat("x", maxNWSResponse+1), "nws-invalid-data"}, {200, `{"properties":{"forecast":"https://api.weather.gov/gridpoints/XYZ/12,34/forecast","timeZone":"UTC"}}`, "nws-timezone-mismatch"}, {200, "not JSON", "nws-invalid-data"}} {
		count := 0
		n := &NWSFetcher{client: &http.Client{Transport: testRoundTripper(func(*http.Request) (*http.Response, error) { count++; return mockResponse(tc.code, tc.body), nil })}}
		_, e := n.Fetch(context.Background(), demoOffice(), nwsTestTime)
		if e == nil || e.Error() != tc.want || count != 1 {
			t.Fatal(tc.want, e, count)
		}
	}
	for _, invalid := range []string{strings.Replace(fakeForecast, "\"value\":60", "\"value\":120", 1), strings.Replace(fakeForecast, "\"temperatureUnit\":\"F\"", "\"temperatureUnit\":\"K\"", 1), strings.Replace(fakeForecast, "\"isDaytime\":true", "\"isDaytime\":null", 1), strings.Replace(fakeForecast, "2026-03-09T18:00:00-04:00", "2026-03-08T18:00:00-04:00", 1)} {
		var f nwsForecast
		if e := json.Unmarshal([]byte(invalid), &f); e != nil {
			t.Fatal(e)
		}
		if _, e := f.snapshot(demoOffice(), nwsTestTime); e == nil {
			t.Fatal("accepted invalid provider periods")
		}
	}
}
func sampleNWSWeather(p OfficeProfile, now time.Time) WeatherSnapshot {
	loc, _ := calendarZone(p.Zone)
	start := now.In(loc).Format("2006-01-02")
	hi, lo, rain := 12.0, 3.0, 40
	return WeatherSnapshot{Version: 1, Place: p.City, Zone: p.Zone, IssuedAt: now.UTC(), StartDate: start, Days: []WeatherDay{{Date: start, HighC: &hi, LowC: &lo, Rain: &rain}}}
}
func TestNWSContextCancellationAndNoRedirect(t *testing.T) {
	n := NewNWSFetcher()
	if n.client.CheckRedirect == nil || n.client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("redirect allowed")
	}
	n.client.Transport = testRoundTripper(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, fmt.Errorf("cancelled")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := n.Fetch(ctx, demoOffice(), nwsTestTime); e == nil {
		t.Fatal("cancelled fetch succeeded")
	}
}

func TestNWSAllUnknownDayData(t *testing.T) {
	var f nwsForecast
	// A valid dated period can report no measurements; represent every value
	// as unknown rather than treating null precipitation as zero.
	const b = `{"properties":{"updateTime":"2026-03-08T07:00:00Z","periods":[{"startTime":"2026-03-08T06:00:00-04:00","endTime":"2026-03-08T18:00:00-04:00","isDaytime":true,"temperature":null,"probabilityOfPrecipitation":{"unitCode":"wmoUnit:percent","value":null}}]}}`
	if e := json.Unmarshal([]byte(b), &f); e != nil {
		t.Fatal(e)
	}
	w, e := f.snapshot(demoOffice(), nwsTestTime)
	if e != nil || !w.Status(nwsTestTime).Empty || w.Days[0].Rain != nil {
		t.Fatal(w, e)
	}
}
