package paperdesk

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

var refSkyQuery = SkyQuery{City: "Greenwich example", Zone: "Europe/London", Date: "2026-12-08", LocalTime: "21:00", Lat: 51.48, Lon: 0, At: time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)}

const referenceJPL = `Target body name: Jupiter (599) {source: jup365_merged}
Center body name: Earth (399)
Center geodetic : 0.0, 51.48, 0.0 {E-lon(deg),Lat(deg),Alt(km)}
 Date__(UT)__HR:MN:SC.fff, , , R.A._(ICRF), DEC_(ICRF), Azi_(a-app), Elev_(a-app), APmag, S-brt,
$$SOE
2026-Dec-08 21:00:00.000, , , 149.13400, 13.42622, 60.688941, -5.393746, -2.247, 5.500,
$$EOE`
const referenceUSNO = `{"apiversion":"4.0.1","geometry":{"coordinates":[0,51.48]},"properties":{"data":{"day":8,"month":12,"year":2026,"tz":0,"curphase":"New Moon","fracillum":"0%","sundata":[{"phen":"Begin Civil Twilight","time":"07:12"},{"phen":"Rise","time":"07:52"},{"phen":"Set","time":"15:52"},{"phen":"End Civil Twilight","time":"16:31"}],"moondata":[{"phen":"Rise","time":"07:51"},{"phen":"Set","time":"14:50"}]}}}`

func TestSkyOfficialReferenceParsing(t *testing.T) {
	b, e := parseJPLRow(referenceJPL, refSkyQuery, skyTarget{599, "Jupiter"})
	if e != nil || math.Abs(b.Az-60.688941) > 1e-7 || math.Abs(b.Alt+5.393746) > 1e-7 || *b.Mag != -2.247 {
		t.Fatal(b, e)
	}
	for _, bad := range []string{strings.Replace(referenceJPL, "Jupiter (599)", "Mars (499)", 1), strings.Replace(referenceJPL, "51.48", "52.48", 1), strings.Replace(referenceJPL, "21:00:00.000", "21:01:00.000", 1), strings.Replace(referenceJPL, "Azi_(a-app)", "Azi_(r-app)", 1), strings.Replace(referenceJPL, "-5.393746", "101", 1)} {
		if _, e = parseJPLRow(bad, refSkyQuery, skyTarget{599, "Jupiter"}); e == nil {
			t.Fatal("invalid ephemeris accepted")
		}
	}
	var u usnoDay
	if e = json.Unmarshal([]byte(referenceUSNO), &u); e != nil {
		t.Fatal(e)
	}
	loc, _ := time.LoadLocation(refSkyQuery.Zone)
	d, e := u.snapshot(refSkyQuery, loc, 0)
	if e != nil || d.Sunrise != "07:52" || d.Sunset != "15:52" || d.CivilEnd != "16:31" || d.Moonrise != "07:51" || *d.MoonIllum != 0 {
		t.Fatal(d, e)
	}
}
func TestSkyFetcherFixedEndpointsSequentialAndContactPrivacy(t *testing.T) {
	const contact = "project@example.invalid"
	count := 0
	transport := testRoundTripper(func(r *http.Request) (*http.Response, error) {
		count++
		q := r.URL.Query()
		if r.Method != "GET" || r.URL.Scheme != "https" {
			t.Fatal(r.Method, r.URL.Scheme)
		}
		if count == 1 {
			if r.URL.Host != "aa.usno.navy.mil" || r.URL.Path != "/api/rstt/oneday" || q.Get("coords") != "51.48,0.00" || strings.Contains(r.Header.Get("User-Agent"), contact) {
				t.Fatal(r)
			}
			return mockResponse(200, referenceUSNO), nil
		}
		target := skyTargets[count-2]
		if r.URL.Host != "ssd.jpl.nasa.gov" || r.URL.Path != "/api/horizons.api" || q.Get("COMMAND") != quoteJPL(fmt.Sprint(target.ID)) || q.Get("SITE_COORD") != "'0.00,51.48,0'" || q.Get("TLIST") != "'2026-12-08 21:00:00'" || !strings.Contains(r.Header.Get("User-Agent"), contact) || strings.Contains(r.URL.RawQuery, contact) {
			t.Fatal("unexpected JPL contract")
		}
		text := strings.Replace(referenceJPL, "Jupiter (599)", fmt.Sprintf("%s (%d)", target.Name, target.ID), 1)
		data, _ := json.Marshal(map[string]any{"signature": map[string]string{"source": "NASA/JPL Horizons API", "version": "1.2"}, "result": text})
		return mockResponse(200, string(data)), nil
	})
	n := NewSkyFetcher()
	n.client.Transport = transport
	if n.client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("redirect not denied")
	}
	result := n.Fetch(context.Background(), refSkyQuery, contact, true, true)
	if result.USNOErr != nil || result.JPLErr != nil || !validSkyBodies(result.Bodies) || count != 10 {
		t.Fatal(result.USNOErr, result.JPLErr, count)
	}
	count = 0
	n.client.Transport = testRoundTripper(func(r *http.Request) (*http.Response, error) { count++; return mockResponse(429, "{}"), nil })
	result = n.Fetch(context.Background(), refSkyQuery, contact, false, true)
	if result.JPLErr != errSkyRate || count != 1 || len(result.Bodies) != 0 {
		t.Fatal("rate limit not respected", count, result.JPLErr)
	}
}
