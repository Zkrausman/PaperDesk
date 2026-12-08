package paperdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestOfficeProfileValidationPersistenceAndSharedSky(t *testing.T) {
	root := t.TempDir()
	s := NewOfficeStore(root)
	if p, e := s.Profile(); e != nil || p != DefaultOfficeProfile() {
		t.Fatal(p, e)
	}
	for _, invalid := range []string{
		`{"version":1,"configured":true,"city":"Demo","zone":"UTC","weatherProvider":"nws"}`,
		`{"version":1,"configured":true,"city":"Demo","latitude":0,"longitude":0,"zone":"UTC","weatherProvider":"arbitrary"}`,
		`{"version":1,"configured":true,"city":"Demo","latitude":91,"longitude":0,"zone":"UTC","weatherProvider":"nws"}`,
		`{"version":1,"configured":true,"city":"Demo","latitude":0,"longitude":0,"zone":"Local","weatherProvider":"nws"}`,
		`{"version":1,"configured":true,"city":"Demo","latitude":0,"longitude":0,"zone":"UTC","weatherProvider":"nws","url":"https://example.invalid"}`,
	} {
		var p OfficeProfile
		if json.Unmarshal([]byte(invalid), &p) == nil && ValidateOfficeProfile(p) == nil {
			t.Fatal("accepted invalid profile")
		}
	}
	p := demoOffice()
	p.WeatherProvider = "manual"
	saved, e := s.Set(p)
	if e != nil || saved.Latitude != 10.12 || saved.Longitude != -20.57 {
		t.Fatal(saved, e)
	}
	path := filepath.Join(root, "office-location.json")
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, e)
	}
	reopened := NewOfficeStore(root)
	got, e := reopened.Profile()
	if got != saved || e != nil {
		t.Fatal(got, e)
	}
	c := NewLocalContent(root)
	c.now = func() time.Time { return nwsTestTime }
	sky := DefaultConfig().Scenes[3]
	sky.SkyView = "approximate"
	frame, _, e := c.Render(sky, 0)
	if e != nil || !strings.Contains(string(frame), "Demo Harbor") || strings.Contains(string(frame), "LOCATION NOT SET") || strings.Contains(string(frame), "10.12") {
		t.Fatal(e, string(frame))
	}
	lat, lon := 0.0, 0.0
	sky.SkyLatitude = &lat
	sky.SkyLongitude = &lon
	sky.SkyZone = "UTC"
	override, _, e := c.Render(sky, 0)
	if e != nil || strings.Contains(string(override), "Demo Harbor") {
		t.Fatal(e)
	}
	if DefaultConfig().Scenes[0].WeatherUnit != "F" {
		t.Fatal("default Fahrenheit missing")
	}
}
func TestOfficeRefreshBackoffCacheAndModeSeparation(t *testing.T) {
	root := t.TempDir()
	s := NewOfficeStore(root)
	p := demoOffice()
	if _, e := s.Set(p); e != nil {
		t.Fatal(e)
	}
	calls := 0
	fixed := sampleNWSWeather(normalizedOffice(p), nwsTestTime)
	fail := false
	s.fetch = func(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
		calls++
		if fail {
			return WeatherSnapshot{}, errNWSRate
		}
		return fixed, nil
	}
	s.Refresh(context.Background(), nwsTestTime)
	w, status, active := s.State(nwsTestTime)
	if !active || w == nil || status.Stale || calls != 1 || status.Provider != "nws" || status.LastSuccessfulRefresh == nil {
		t.Fatal(w, status, calls)
	}
	path := filepath.Join(root, "weather-nws.json")
	before, e := os.Stat(path)
	if e != nil || before.Mode().Perm() != 0600 {
		t.Fatal(before, e)
	}
	s.Refresh(context.Background(), nwsTestTime.Add(59*time.Minute))
	if calls != 1 {
		t.Fatal(calls)
	}
	s.Refresh(context.Background(), nwsTestTime.Add(time.Hour))
	if calls != 2 {
		t.Fatal(calls)
	}
	after, e := os.Stat(path)
	if e != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("unchanged cache rewritten")
	}
	fail = true
	at := nwsTestTime.Add(2 * time.Hour)
	s.Refresh(context.Background(), at)
	_, status, _ = s.State(at)
	if !status.Stale || !status.Available || status.Problem != "nws-rate-limited" || !status.NextAttempt.Equal(at.Add(5*time.Minute)) {
		t.Fatal(status)
	}
	s.Refresh(context.Background(), at.Add(4*time.Minute))
	if calls != 3 {
		t.Fatal("premature retry")
	}
	s.Refresh(context.Background(), at.Add(5*time.Minute))
	if calls != 4 {
		t.Fatal(calls)
	}
	_, status, _ = s.State(at.Add(5 * time.Minute))
	if !status.NextAttempt.Equal(at.Add(15 * time.Minute)) {
		t.Fatal(status)
	}
	fail = false
	fixed = sampleNWSWeather(normalizedOffice(p), at.Add(15*time.Minute))
	s.Refresh(context.Background(), at.Add(15*time.Minute))
	_, status, _ = s.State(at.Add(15 * time.Minute))
	if status.Stale || status.Problem != "" || calls != 5 {
		t.Fatal(status, calls)
	}
	restart := NewOfficeStore(root)
	_, status, active = restart.State(at.Add(15 * time.Minute))
	if !active || !status.Available || status.Stale {
		t.Fatal(status)
	}
	restart.fetch = func(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
		t.Fatal("restart fetched before hourly cooldown")
		return WeatherSnapshot{}, errNWSUnavailable
	}
	restart.Refresh(context.Background(), at.Add(16*time.Minute))
	if !status.LastSuccessFromSaved {
		t.Fatal("saved verification timestamp unlabeled")
	}

	manual := NewWeatherStore(filepath.Join(root, "weather.json"))
	fixture, _ := fixtureWeather(t)
	if _, e = manual.Import(fixture, nwsTestTime); e != nil {
		t.Fatal(e)
	}
	p.WeatherProvider = "manual"
	if _, e = restart.Set(p); e != nil {
		t.Fatal(e)
	}
	c := NewLocalContent(root)
	_, status, e = c.WeatherState(nwsTestTime)
	if e != nil || !status.Synthetic || status.Provider != "manual" {
		t.Fatal(status, e)
	}
	p.WeatherProvider = "nws"
	p.City = "Other Town"
	if _, e = restart.Set(p); e != nil {
		t.Fatal(e)
	}
	_, status, active = restart.State(at)
	if !active || status.Available || status.Place != "Other Town" {
		t.Fatal(status)
	}
}
func TestOfficeLocationChangeDiscardsInFlightOldForecast(t *testing.T) {
	s := NewOfficeStore(t.TempDir())
	p := demoOffice()
	if _, e := s.Set(p); e != nil {
		t.Fatal(e)
	}
	started := make(chan struct{})
	done := make(chan struct{})
	s.fetch = func(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
		close(started)
		<-ctx.Done()
		return sampleNWSWeather(p, now), nil
	}
	go func() { s.Refresh(context.Background(), nwsTestTime); close(done) }()
	<-started
	p.City = "New Town"
	p.Latitude = 22
	if _, e := s.Set(p); e != nil {
		t.Fatal(e)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("old fetch not cancelled")
	}
	w, status, active := s.State(nwsTestTime)
	if !active || w != nil || status.Available || status.Place != "New Town" {
		t.Fatal(w, status)
	}
	count := 0
	s.fetch = func(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
		count++
		return sampleNWSWeather(p, now), nil
	}
	s.Refresh(context.Background(), nwsTestTime.Add(time.Second))
	if count != 0 {
		t.Fatal("location changes bypassed minimum request gap")
	}
	s.Refresh(context.Background(), nwsTestTime.Add(time.Minute))
	w, status, _ = s.State(nwsTestTime.Add(time.Minute))
	if count != 1 || w.Place != "New Town" || status.Stale {
		t.Fatal(count, w, status)
	}
}
func TestOfficeRoutesAndForecastUnavailableRender(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	c.now = func() time.Time { return nwsTestTime }
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, nil, c)
	do := func(method, path string, body []byte, contentType string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if contentType != "" {
			r.Header.Set("Content-Type", contentType)
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}
	if r := do("PUT", "/api/office", []byte(`{"version":1,"configured":true,"city":"Demo","zone":"UTC","weatherProvider":"nws"}`), "application/json"); r.Code != 400 {
		t.Fatal(r.Code)
	}
	p := demoOffice()
	b, _ := json.Marshal(p)
	if r := do("PUT", "/api/office", b, "application/json"); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := do("POST", "/api/weather", []byte("{}"), "application/octet-stream"); r.Code != 409 {
		t.Fatal(r.Code)
	}
	calls := 0
	c.Office.fetch = func(ctx context.Context, p OfficeProfile, now time.Time) (WeatherSnapshot, error) {
		calls++
		return WeatherSnapshot{}, errors.New("private provider URL")
	}
	// Rendering/status never dispatch outbound requests.
	for i := 0; i < 3; i++ {
		if _, _, e := c.Render(DefaultConfig().Scenes[0], 0); e != nil {
			t.Fatal(e)
		}
		if r := do("GET", "/api/weather/status", nil, ""); r.Code != 200 {
			t.Fatal(r.Code)
		}
	}
	if calls != 0 {
		t.Fatal("render triggered provider fetch")
	}
	c.Office.Refresh(context.Background(), nwsTestTime)
	frame, _, e := c.Render(DefaultConfig().Scenes[0], 0)
	if e != nil || !strings.Contains(string(frame), "NWS UNAVAILABLE") || !strings.Contains(string(frame), "Demo Harbor") {
		t.Fatal(e, string(frame))
	}
	r := do("GET", "/api/weather/status", nil, "")
	if r.Code != 200 || strings.Contains(r.Body.String(), "private provider URL") || !strings.Contains(r.Body.String(), "nws-unavailable") {
		t.Fatal(r.Code, r.Body.String())
	}
	var st WeatherStatus
	if e = json.Unmarshal(r.Body.Bytes(), &st); e != nil || !st.Stale || st.Available {
		t.Fatal(st, e)
	}
	clear, _ := json.Marshal(DefaultOfficeProfile())
	if r = do("PUT", "/api/office", clear, "application/json"); r.Code != 200 {
		t.Fatal(r.Code)
	}
	if _, _, active := c.Office.State(nwsTestTime); active {
		t.Fatal("cleared profile still enabled")
	}
}
