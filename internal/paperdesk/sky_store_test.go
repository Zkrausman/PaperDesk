package paperdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func sampleSkyBodies() []SkyBody {
	mag := 1.0
	out := []SkyBody{}
	for _, t := range skyTargets {
		out = append(out, SkyBody{ID: t.ID, RA: 10, Dec: 20, Az: 85, Alt: 30, Mag: &mag})
	}
	out[0].Alt = -20
	return out
}
func TestSkySettingsDSTAndCacheSeparation(t *testing.T) {
	root := t.TempDir()
	p := demoOffice()
	p.WeatherProvider = "manual"
	s := NewSkyStore(root)
	config := SkySettings{Version: 1, Enabled: true, Observation: "21:00", Contact: "project@example.invalid"}
	if _, e := s.Set(config); e != nil {
		t.Fatal(e)
	}
	// Explicitly reject missing and repeated wall times.
	for _, tc := range []struct{ date, clock string }{{"2026-03-08", "02:30"}, {"2026-11-01", "01:30"}} {
		bad := config
		bad.Date = tc.date
		bad.Observation = tc.clock
		if _, e := resolveSkyQuery(p, bad, nwsTestTime); e == nil {
			t.Fatal("ambiguous/nonexistent time accepted")
		}
	}
	calls := 0
	s.fetch = func(ctx context.Context, q SkyQuery, contact string, usno, jpl bool) skyProviderResult {
		calls++
		if calls == 1 {
			if !usno || !jpl {
				t.Fatal("initial groups")
			}
			return skyProviderResult{Daily: &SkyDaily{Sunrise: "07:00", Sunset: "17:00"}, JPLErr: errSkyRate}
		}
		if usno || !jpl {
			t.Fatal("successful USNO refetched")
		}
		return skyProviderResult{Bodies: sampleSkyBodies()}
	}
	now := nwsTestTime
	s.Refresh(context.Background(), p, now)
	q, snap, st := s.State(p, now)
	if snap == nil || st.USNO != "verified" || st.JPL != "unavailable" || st.JPLProblem != "provider-rate-limited" || snap.Key != skyKey(q) {
		t.Fatal(st)
	}
	s.Refresh(context.Background(), p, now.Add(14*time.Minute))
	if calls != 1 {
		t.Fatal("retry early")
	}
	s.Refresh(context.Background(), p, now.Add(15*time.Minute))
	_, snap, st = s.State(p, now.Add(15*time.Minute))
	if st.JPL != "verified" || len(snap.Bodies) != 9 {
		t.Fatal(st)
	}
	for _, f := range []string{"sky-settings.json", "sky-ephemeris.json"} {
		i, e := os.Stat(filepath.Join(root, f))
		if e != nil || i.Mode().Perm() != 0600 {
			t.Fatal(i, e)
		}
	}
	restarted := NewSkyStore(root)
	restarted.fetch = func(context.Context, SkyQuery, string, bool, bool) skyProviderResult {
		t.Fatal("cached fixed sky refetched")
		return skyProviderResult{}
	}
	restarted.Refresh(context.Background(), p, now.Add(time.Hour))
	_, _, st = restarted.State(p, now.Add(time.Hour))
	if st.USNO != "verified" || st.JPL != "verified" {
		t.Fatal(st)
	}
	_, old, st := restarted.State(p, now.Add(24*time.Hour))
	if old != nil || st.USNO != "pending" || st.JPL != "pending" {
		t.Fatal("wrong day inherited", st)
	}
	p.City = "New Town"
	_, old, st = restarted.State(p, now)
	if old != nil || st.USNO != "pending" || st.JPL != "pending" {
		t.Fatal("wrong city inherited")
	}
}
func TestSkyRoutesNoContactExposureAndUnknownRender(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	c.now = func() time.Time { return nwsTestTime }
	p := demoOffice()
	p.WeatherProvider = "manual"
	if _, e := c.Office.Set(p); e != nil {
		t.Fatal(e)
	}
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, nil, c)
	do := func(method, path string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if method == "PUT" {
			r.Header.Set("Content-Type", "application/json")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}
	const contact = "project@example.invalid"
	b, _ := json.Marshal(SkySettings{Version: 1, Enabled: true, Observation: "21:00", Contact: contact})
	r := do("PUT", "/api/sky/settings", b)
	if r.Code != 200 || strings.Contains(r.Body.String(), contact) {
		t.Fatal(r.Code, r.Body.String())
	}
	for _, path := range []string{"/api/sky/settings", "/api/sky/status", "/api/content"} {
		r = do("GET", path, nil)
		if r.Code != 200 || strings.Contains(r.Body.String(), contact) {
			t.Fatal(path, r.Code, r.Body.String())
		}
	}
	c.Sky.fetch = func(context.Context, SkyQuery, string, bool, bool) skyProviderResult {
		t.Fatal("render triggered public fetch")
		return skyProviderResult{}
	}
	frame, _, e := c.Render(DefaultConfig().Scenes[3], 0)
	if e != nil || !strings.Contains(string(frame), "JPL  ·  PENDING") || !strings.Contains(string(frame), "DASHED BOUNDARIES") || strings.Contains(string(frame), contact) || len(frame) > 65536 {
		t.Fatal(e, len(frame))
	}
}
func TestSkyVisibilityHonest(t *testing.T) {
	sun := &SkyBody{Alt: -20}
	b := &SkyBody{ID: 599, Alt: 30, Mag: timeFloat(-2)}
	if skyVisibility(b, sun) != "Possible" {
		t.Fatal("bright dark sky")
	}
	b.Alt = -5
	if skyVisibility(b, sun) != "Below" {
		t.Fatal("below horizon")
	}
	b.Alt = 5
	if skyVisibility(b, sun) != "Low" {
		t.Fatal("low horizon")
	}
	b.Alt = 30
	sun.Alt = 0
	if skyVisibility(b, sun) != "Day/twi" {
		t.Fatal("daylight")
	}
	b.ID = 899
	sun.Alt = -20
	if skyVisibility(b, sun) != "Optics" {
		t.Fatal("Neptune naked eye")
	}
}
func timeFloat(f float64) *float64 { return &f }
func TestSkyStaleExactCacheAndLocationCancellation(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	p := demoOffice()
	p.WeatherProvider = "manual"
	if _, e := c.Office.Set(p); e != nil {
		t.Fatal(e)
	}
	cfg := SkySettings{Version: 1, Enabled: true, Observation: "21:00", Date: "2026-03-08", Contact: "project@example.invalid"}
	if _, e := c.Sky.Set(cfg); e != nil {
		t.Fatal(e)
	}
	c.Sky.fetch = func(context.Context, SkyQuery, string, bool, bool) skyProviderResult {
		return skyProviderResult{Daily: &SkyDaily{Sunset: "17:00"}, Bodies: sampleSkyBodies()}
	}
	c.Sky.Refresh(context.Background(), p, nwsTestTime)
	at := nwsTestTime.Add(skyCacheAge)
	_, snap, st := c.Sky.State(p, at)
	if snap == nil || st.JPL != "stale" || st.USNO != "stale" {
		t.Fatal(st)
	}
	c.Sky.fetch = func(context.Context, SkyQuery, string, bool, bool) skyProviderResult {
		return skyProviderResult{USNOErr: errSkyUnavailable, JPLErr: errSkyRate}
	}
	c.Sky.Refresh(context.Background(), p, at)
	_, snap, st = c.Sky.State(p, at)
	if snap == nil || st.JPL != "stale" || st.JPLProblem != "provider-rate-limited" || len(snap.Bodies) != 9 {
		t.Fatal(st)
	}
	cfg.Date = "2026-03-09"
	if _, e := c.Sky.Set(cfg); e != nil {
		t.Fatal(e)
	}
	started, done := make(chan struct{}), make(chan struct{})
	c.Sky.fetch = func(ctx context.Context, q SkyQuery, contact string, a, b bool) skyProviderResult {
		close(started)
		<-ctx.Done()
		return skyProviderResult{Daily: &SkyDaily{Sunset: "17:00"}, Bodies: sampleSkyBodies()}
	}
	go func() { c.Sky.Refresh(context.Background(), p, at.Add(time.Minute)); close(done) }()
	<-started
	p.City = "Another Town"
	if _, e := c.Office.Set(p); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("old request was not cancelled")
	}
	_, snap, st = c.Sky.State(p, at.Add(time.Minute))
	if snap != nil || st.JPL != "pending" {
		t.Fatal("wrong location published", st)
	}
}
