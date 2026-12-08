package paperdesk

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func fixtureWeather(t *testing.T) ([]byte, WeatherSnapshot) {
	t.Helper()
	b, e := os.ReadFile("testdata/office-weather.json")
	if e != nil {
		t.Fatal(e)
	}
	w, e := ParseWeather(b)
	if e != nil {
		t.Fatal(e)
	}
	return b, w
}
func TestWeatherValidationFreshnessAndUnknown(t *testing.T) {
	b, w := fixtureWeather(t)
	for _, bad := range []string{
		strings.Replace(string(b), "\"version\": 1", "\"version\": 2", 1),
		strings.Replace(string(b), "\"highC\":12", "\"highC\":-40", 1),
		strings.Replace(string(b), "\"rainPercent\":10", "\"rainPercent\":101", 1),
		strings.Replace(string(b), "2026-12-09", "2026-12-10", 1),
		strings.Replace(string(b), "\"UTC\"", "\"Local\"", 1),
		string(b) + "{}", strings.Repeat(" ", MaxWeatherBytes+1),
	} {
		if _, e := ParseWeather([]byte(bad)); e == nil {
			t.Fatal("accepted invalid forecast")
		}
	}
	for _, tc := range []struct {
		d     time.Duration
		stale bool
	}{{-time.Second, true}, {0, false}, {12*time.Hour - time.Second, false}, {12 * time.Hour, true}, {24 * time.Hour, true}} {
		if got := w.Status(w.IssuedAt.Add(tc.d)); got.Stale != tc.stale {
			t.Fatal(got)
		}
	}
	if v := displayTemp(w.Days[0].HighC, "F"); v != "54°" {
		t.Fatal(v)
	}
	if v := displayTemp(nil, "F"); v != "—" {
		t.Fatal(v)
	}
	s := DefaultConfig().Scenes[0]
	for _, tc := range []struct {
		w        *WeatherSnapshot
		now      time.Time
		expected string
	}{{nil, w.IssuedAt, "NO FORECAST"}, {&w, w.IssuedAt, "SYNTHETIC DEMO"}, {&w, w.IssuedAt.Add(time.Hour * 13), "STALE"}} {
		frame, e := RenderWeather(s, tc.w, tc.now)
		again, _ := RenderWeather(s, tc.w, tc.now)
		if e != nil || frame != again || !strings.Contains(frame, tc.expected) || !strings.Contains(frame, "—") {
			t.Fatal(e, tc.expected)
		}
	}
	w.Days = nil
	data, _ := json.Marshal(w)
	empty, e := ParseWeather(data)
	if e != nil || !empty.Status(w.IssuedAt).Empty {
		t.Fatal(e)
	}
	frame, e := RenderWeather(s, &empty, w.IssuedAt)
	if e != nil || !strings.Contains(frame, "NO DAILY DATA") {
		t.Fatal(e)
	}
}
func TestWeatherContentRoutesAndPersistence(t *testing.T) {
	b, w := fixtureWeather(t)
	dir := t.TempDir()
	c := NewLocalContent(dir)
	c.now = func() time.Time { return w.IssuedAt }
	store, _ := OpenWorkspace(filepath.Join(dir, "workspace.json"))
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, store, c)
	post := func(data []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/weather", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/octet-stream")
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		return r
	}
	if r := post(b); r.Code != 200 || !strings.Contains(r.Body.String(), "Illustration Coast") {
		t.Fatal(r.Code, r.Body.String())
	}
	if r := post([]byte("{}")); r.Code != 422 {
		t.Fatal(r.Code)
	}
	if r := post(bytes.Repeat([]byte("x"), MaxWeatherBytes+1)); r.Code != 400 {
		t.Fatal(r.Code)
	}
	c = NewLocalContent(dir)
	got, e := c.Weather.Snapshot()
	if e != nil || !reflect.DeepEqual(got, &w) {
		t.Fatal(got, e)
	}
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("GET", "/api/weather/status", nil))
	if r.Code != 200 || strings.Contains(r.Body.String(), "highC") {
		t.Fatal(r.Code, r.Body.String())
	}
	scene := DefaultConfig().Scenes[0]
	scene.WeatherUnit = "F"
	req, _ := json.Marshal(map[string]any{"scene": scene, "photoIndex": 0})
	rendered := postJSON(h, "/api/render-content", req)
	if rendered.Code != 200 || !strings.Contains(rendered.Body.String(), "54°") {
		t.Fatal(rendered.Code)
	}
	doc := store.Get()
	doc.Scenes[0].WeatherUnit = "F"
	doc.Scenes[1].ArtStyle = "grove"
	if _, e = store.Save(doc); e != nil {
		t.Fatal(e)
	}
	reopened, e := OpenWorkspace(filepath.Join(dir, "workspace.json"))
	if e != nil || reopened.Get().Scenes[0].WeatherUnit != "F" || reopened.Get().Scenes[1].ArtStyle != "grove" {
		t.Fatal(e)
	}
}
func TestOfficeDefaultsAndLegacyMigration(t *testing.T) {
	w := DefaultWorkspace()
	if e := ValidateWorkspace(w); e != nil {
		t.Fatal(e)
	}
	if len(w.Scenes) != 5 || w.Scenes[0].Kind != "weather" || w.Scenes[1].Kind != "ambient" || w.Rotation.IntervalMinutes != 60 || w.Rotation.Enabled {
		t.Fatal(w)
	}
	legacy := legacyWorkspace()
	legacy.Version = 3
	legacy.Revision = 7
	legacy.Scenes[0].UseCalendar = true
	legacy.Scenes[0].CalendarDate = "2026-12-08"
	legacy.Rotation.Enabled = true
	b, _ := json.Marshal(legacy)
	m, e := DecodeWorkspace(bytes.NewReader(b))
	legacy.Version = WorkspaceVersion
	if e != nil || !reflect.DeepEqual(m, legacy) {
		t.Fatal(m, e)
	}
	for _, s := range w.Scenes {
		bad := s
		bad.UseCalendar = true
		if ValidateScene(bad) == nil {
			t.Fatal("calendar on office page")
		}
	}
}
