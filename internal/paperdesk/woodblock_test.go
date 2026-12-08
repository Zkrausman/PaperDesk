package paperdesk

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWoodblockThemesAndFallback(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	p := OfficeProfile{Version: 1, Configured: true, City: "Sample Harbor", Zone: "UTC", WeatherProvider: "manual", Latitude: 0, Longitude: 0}
	w := WeatherSnapshot{Version: 1, Place: p.City, Zone: p.Zone, IssuedAt: now.Add(-time.Hour), Days: []WeatherDay{{Date: "2026-12-08"}}}
	for _, tc := range []struct{ theme, id string }{{"clear", "red-fuji"}, {"wind", "ejiri"}, {"rain", "shono-rain"}, {"snow", "kanbara-snow"}} {
		w.Days[0].Theme = tc.theme
		got, reason, e := woodblockCandidates(now, &w, w.Status(now), p)
		if e != nil || len(got) != 5 || got[0].ID != tc.id || !strings.Contains(reason, tc.theme) {
			t.Fatalf("%+v %q %v", got, reason, e)
		}
	}
	w.Days[0].Theme = "clear"
	twilight := now.Add(6 * time.Hour)
	got, reason, e := woodblockCandidates(twilight, &w, w.Status(twilight), p)
	if e != nil || got[0].ID != "ryogoku-twilight" || !strings.Contains(reason, "twilight") {
		t.Fatalf("%+v %s %v", got, reason, e)
	}
	// A clock hour alone cannot qualify twilight for an unrelated place.
	p.City = "Unrelated"
	got, _, _ = woodblockCandidates(twilight, &w, w.Status(twilight), p)
	if got[0].ID != "red-fuji" {
		t.Fatal("unrelated solar location selected")
	}
	normal, _ := museumCandidates("daily", "woodblock", now)
	cases := []struct {
		snapshot *WeatherSnapshot
		status   WeatherStatus
	}{{nil, WeatherStatus{}}, {&w, WeatherStatus{Available: true, Stale: true}}, {&w, WeatherStatus{Available: true, Synthetic: true}}, {&w, WeatherStatus{Available: true, Problem: "nws-unavailable"}}}
	for _, tc := range cases {
		got, reason, e := woodblockCandidates(now, tc.snapshot, tc.status, p)
		if e != nil || got[0].ID != normal[0].ID || !strings.Contains(reason, "daily rotation") {
			t.Fatal(got, reason, e)
		}
	}
	w.Days[0].Theme = ""
	got, _, _ = woodblockCandidates(now, &w, w.Status(now), p)
	if got[0].ID != normal[0].ID {
		t.Fatal("unknown theme did not rotate")
	}
	w.Days[0].Theme = "rain"
	w.IssuedAt = now.Add(-12 * time.Hour)
	got, _, _ = woodblockCandidates(now, &w, WeatherStatus{Available: true}, p)
	if got[0].ID != normal[0].ID {
		t.Fatal("expired cache trusted")
	}
	all, _ := museumCandidates("daily", "all", now)
	japan, _ := museumCandidates("daily", "japan", now)
	if len(all) != 6 || len(japan) != 2 {
		t.Fatal("old collections changed")
	}
	seen := map[string]bool{}
	for i := 0; i < 5; i++ {
		group, _ := museumCandidates("daily", "woodblock", now.AddDate(0, 0, i))
		if seen[group[0].ID] {
			t.Fatal("daily rotation repeated")
		}
		seen[group[0].ID] = true
	}
}
func TestWoodblockForecastThemeParsing(t *testing.T) {
	for short, want := range map[string]string{"Sunny": "clear", "Mostly Sunny": "clear", "Breezy then Rain": "rain", "Rain and Snow": "snow", "Scattered Flurries": "snow", "Freezing Rain": "", "Cloudy": "", "Fog": "", "Chance Rain Showers": "rain", "Windy": "wind", "Calm": "", "Showers": ""} {
		if got := forecastWeatherTheme(short); got != want {
			t.Errorf("%q: %q != %q", short, got, want)
		}
	}
	var f nwsForecast
	if e := json.Unmarshal([]byte(strings.Replace(fakeForecast, `"temperature":50`, `"shortForecast":"Sunny","temperature":50`, 1)), &f); e != nil {
		t.Fatal(e)
	}
	f.Properties.Periods[1].ShortForecast = "Chance Snow"
	w, e := f.snapshot(demoOffice(), nwsTestTime)
	if e != nil || w.Days[0].Theme != "snow" {
		t.Fatal(w.Days, e)
	}
	raw, _ := json.Marshal(w)
	if _, e = ParseWeather(raw); e != nil {
		t.Fatal(e)
	}
	w.Days[0].Theme = "made-up"
	raw, _ = json.Marshal(w)
	if _, e = ParseWeather(raw); e == nil {
		t.Fatal("invalid theme accepted")
	}
}
func TestWoodblockVerifiedAssets(t *testing.T) {
	seen := map[string]bool{}
	for theme, id := range woodblockThemes {
		w, e := museumWorkFor(id, time.Time{})
		if e != nil {
			t.Fatal(theme, e)
		}
		rec, _, e := museumSource(w)
		if e != nil || !rec.PublicDomain || seen[rec.SHA256] {
			t.Fatal("invalid or duplicate art", theme, e)
		}
		seen[rec.SHA256] = true
		for _, suffix := range []string{"-caption.png", "-context.png"} {
			if _, e = museumPlate(id+suffix, nil); e != nil {
				t.Fatal(id, e)
			}
		}
		if id == "ryogoku-twilight" && rec.Date != "Edo period (1615–1868)" {
			t.Fatal("invented date", rec.Date)
		}
	}
}
