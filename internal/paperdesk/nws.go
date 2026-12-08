package paperdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const nwsDomain = "https://api.weather.gov"
const maxNWSResponse = 512 << 10
const nwsRequestTimeout = 18 * time.Second

var nwsGridPath = regexp.MustCompile(`^/gridpoints/[A-Z]{3}/[0-9]{1,4},[0-9]{1,4}/forecast$`)
var errNWSUnavailable = errors.New("nws-unavailable")
var errNWSInvalid = errors.New("nws-invalid-data")
var errNWSZone = errors.New("nws-timezone-mismatch")
var errNWSRate = errors.New("nws-rate-limited")

type NWSFetcher struct{ client *http.Client }

func NewNWSFetcher() *NWSFetcher {
	// No environment proxy, credentials, cookies, arbitrary URLs or redirects.
	// The client uses TLS and one fixed official host.
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &NWSFetcher{client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (n *NWSFetcher) get(ctx context.Context, path string, dst any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, nwsDomain+path, nil)
	if e != nil {
		return errNWSInvalid
	}
	req.Header.Set("User-Agent", "PaperDesk/1.0 (local e-paper forecast client)")
	req.Header.Set("Accept", "application/geo+json")
	resp, e := n.client.Do(req)
	if e != nil {
		return errNWSUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return errNWSRate
	}
	if resp.StatusCode != http.StatusOK {
		return errNWSUnavailable
	}
	if resp.ContentLength > maxNWSResponse {
		return errNWSInvalid
	}
	data, e := io.ReadAll(io.LimitReader(resp.Body, maxNWSResponse+1))
	if e != nil {
		return errNWSUnavailable
	}
	if len(data) > maxNWSResponse {
		return errNWSInvalid
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if e = d.Decode(dst); e != nil {
		return errNWSInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errNWSInvalid
	}
	return nil
}
func nwsPath(raw string) (string, error) {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "api.weather.gov" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !nwsGridPath.MatchString(u.Path) {
		return "", errNWSInvalid
	}
	return u.Path, nil
}
func (n *NWSFetcher) Fetch(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
	if e := ValidateOfficeProfile(p); e != nil || !p.Configured || p.WeatherProvider != "nws" {
		return WeatherSnapshot{}, errNWSInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, nwsRequestTimeout)
	defer cancel()
	var points struct {
		Properties struct {
			Forecast string `json:"forecast"`
			TimeZone string `json:"timeZone"`
		} `json:"properties"`
	}
	// City-level precision only. City name and ZIP are not sent.
	if e := n.get(ctx, fmt.Sprintf("/points/%.2f,%.2f", p.Latitude, p.Longitude), &points); e != nil {
		return WeatherSnapshot{}, e
	}
	path, e := nwsPath(points.Properties.Forecast)
	if e != nil {
		return WeatherSnapshot{}, e
	}
	if points.Properties.TimeZone != p.Zone {
		return WeatherSnapshot{}, errNWSZone
	}
	var forecast nwsForecast
	if e = n.get(ctx, path, &forecast); e != nil {
		return WeatherSnapshot{}, e
	}
	return forecast.snapshot(p, now)
}

type nwsValue struct {
	Unit  string   `json:"unitCode"`
	Value *float64 `json:"value"`
}
type nwsPeriod struct {
	Start         time.Time       `json:"startTime"`
	End           time.Time       `json:"endTime"`
	Daytime       *bool           `json:"isDaytime"`
	Temperature   json.RawMessage `json:"temperature"`
	Unit          string          `json:"temperatureUnit"`
	ShortForecast string          `json:"shortForecast"`
	Precip        nwsValue        `json:"probabilityOfPrecipitation"`
}
type nwsForecast struct {
	Properties struct {
		Update    time.Time   `json:"updateTime"`
		Generated time.Time   `json:"generatedAt"`
		Periods   []nwsPeriod `json:"periods"`
	} `json:"properties"`
}

func nwsTemp(raw json.RawMessage, unit string) (*float64, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var value float64
	if raw[0] == '{' {
		var q nwsValue
		if json.Unmarshal(raw, &q) != nil {
			return nil, errNWSInvalid
		}
		if q.Value == nil {
			return nil, nil
		}
		value = *q.Value
		unit = q.Unit
	} else if json.Unmarshal(raw, &value) != nil {
		return nil, errNWSInvalid
	}
	switch unit {
	case "F", "wmoUnit:degF", "unit:degF":
		value = (value - 32) * 5 / 9
	case "C", "wmoUnit:degC", "unit:degC":
	default:
		return nil, errNWSInvalid
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value < -100 || value > 70 {
		return nil, errNWSInvalid
	}
	return &value, nil
}
func nwsPrecip(q nwsValue) (*int, error) {
	if q.Value == nil {
		return nil, nil
	}
	if (q.Unit != "wmoUnit:percent" && q.Unit != "unit:percent" && q.Unit != "percent") || *q.Value < 0 || *q.Value > 100 {
		return nil, errNWSInvalid
	}
	v := int(math.Round(*q.Value))
	return &v, nil
}
func (f nwsForecast) snapshot(p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
	loc, e := calendarZone(p.Zone)
	if e != nil {
		return WeatherSnapshot{}, errNWSInvalid
	}
	issue := f.Properties.Update
	// updateTime is the actual forecast issuance; generatedAt is a fallback
	// only when updateTime is absent in the provider response.
	if issue.IsZero() {
		issue = f.Properties.Generated
	}
	if issue.IsZero() || issue.After(now.Add(5*time.Minute)) || len(f.Properties.Periods) < 1 || len(f.Properties.Periods) > 20 {
		return WeatherSnapshot{}, errNWSInvalid
	}
	start := now.In(loc).Format("2006-01-02")
	day0, e := time.Parse("2006-01-02", start)
	if e != nil {
		return WeatherSnapshot{}, errNWSInvalid
	}
	w := WeatherSnapshot{Version: 1, Place: p.City, Zone: p.Zone, IssuedAt: issue, StartDate: start, Days: make([]WeatherDay, 7)}
	indices := map[string]int{}
	for i := range w.Days {
		d := day0.AddDate(0, 0, i).Format("2006-01-02")
		w.Days[i].Date = d
		indices[d] = i
	}
	var seen [7][2]bool
	matched := false
	for _, period := range f.Properties.Periods {
		if period.Start.IsZero() || period.End.IsZero() || !period.End.After(period.Start) || period.End.Sub(period.Start) > 36*time.Hour || period.Daytime == nil {
			return WeatherSnapshot{}, errNWSInvalid
		}
		v, e := nwsTemp(period.Temperature, period.Unit)
		if e != nil {
			return WeatherSnapshot{}, e
		}
		rain, e := nwsPrecip(period.Precip)
		if e != nil {
			return WeatherSnapshot{}, e
		}
		// A forecast period whose start has already passed is still useful
		// for that civil date; past dates and the eighth day are excluded.
		i, ok := indices[period.Start.In(loc).Format("2006-01-02")]
		if !ok {
			continue
		}
		j := 0
		if !*period.Daytime {
			j = 1
		}
		if seen[i][j] {
			return WeatherSnapshot{}, errNWSInvalid
		}
		seen[i][j] = true
		matched = true
		d := &w.Days[i]
		theme := forecastWeatherTheme(period.ShortForecast)
		if weatherThemeRank(theme) > weatherThemeRank(d.Theme) {
			d.Theme = theme
		}
		if j == 0 {
			d.HighC = v
		} else {
			d.LowC = v
		}
		if rain != nil && (d.Rain == nil || *rain > *d.Rain) {
			d.Rain = rain
		}
	}
	// A response whose periods do not cover any date in the selected window
	// is not a replacement for a previously verified snapshot.
	if !matched {
		return WeatherSnapshot{}, errNWSInvalid
	}
	for i := range w.Days {
		d := &w.Days[i]
		if d.HighC != nil && d.LowC != nil && *d.HighC < *d.LowC {
			d.HighC, d.LowC = d.LowC, d.HighC
		}
	}
	encoded, e := json.Marshal(w)
	if e != nil {
		return WeatherSnapshot{}, errNWSInvalid
	}
	valid, e := ParseWeather(encoded)
	if e != nil {
		return WeatherSnapshot{}, errNWSInvalid
	}
	return valid, nil
}
func nwsProblem(e error) string {
	for _, known := range []error{errNWSUnavailable, errNWSInvalid, errNWSRate, errNWSZone} {
		if errors.Is(e, known) {
			return known.Error()
		}
	}
	return errNWSUnavailable.Error()
}
