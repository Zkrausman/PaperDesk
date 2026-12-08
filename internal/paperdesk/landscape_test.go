package paperdesk

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestLandscapeResolveFreshSeasonDaylightFallback(t *testing.T) {
	now := time.Date(2026, 4, 12, 12, 0, 0, 0, time.UTC)
	p := OfficeProfile{Version: 1, Configured: true, City: "Example harbor", Zone: "UTC", Latitude: 45, Longitude: 0, WeatherProvider: "manual"}
	w := WeatherSnapshot{Version: 1, Place: p.City, Zone: "UTC", IssuedAt: now.Add(-time.Hour), Days: []WeatherDay{{Date: "2026-04-12", Theme: "wind"}}}
	st := ResolveLandscape(now, p, &w, w.Status(now))
	if st.Season != "spring" || st.Light != "day" || st.Weather != "wind" {
		t.Fatal(st)
	}
	p.Latitude = -45
	st = ResolveLandscape(now, p, &w, w.Status(now))
	if st.Season != "autumn" {
		t.Fatal(st)
	}
	p.Latitude = 0
	st = ResolveLandscape(now, p, &w, w.Status(now))
	if st.Season != "tropical" {
		t.Fatal(st)
	}
	dusk := now.Add(6 * time.Hour)
	st = ResolveLandscape(dusk, p, &w, w.Status(dusk))
	if st.Light != "dusk" {
		t.Fatal(st)
	}
	night := now.Add(10 * time.Hour)
	st = ResolveLandscape(night, p, &w, w.Status(night))
	if st.Light != "night" {
		t.Fatal(st)
	}
	st = ResolveLandscape(now, p, &w, WeatherStatus{Available: true, Stale: true})
	if st.Weather != "unknown" || st.Season != "tropical" || st.Light != "day" {
		t.Fatal(st)
	}
	st = ResolveLandscape(now, OfficeProfile{}, nil, WeatherStatus{})
	if st.Weather != "unknown" || st.Light != "unknown" || st.Season != "unknown" {
		t.Fatal(st)
	}
	p.City = "Different city"
	st = ResolveLandscape(now, p, &w, w.Status(now))
	if st.Weather != "unknown" {
		t.Fatal(st)
	}
	w.Synthetic = true
	st = ResolveLandscape(now, OfficeProfile{}, &w, w.Status(now))
	if st.Weather != "unknown" {
		t.Fatal(st)
	}
}
func TestLandscapeDeterministicAndNativeTheme(t *testing.T) {
	s := LivingLandscapeScene()
	base := LandscapeState{Date: "2026-04-12", Season: "spring", Light: "day", Weather: "clear"}
	first, e := RenderLivingLandscape(s, base)
	if e != nil {
		t.Fatal(e)
	}
	checkDisplaySVG(t, []byte(first))
	base.WeatherReason = "Different metadata"
	again, e := RenderLivingLandscape(s, base)
	if e != nil || again != first {
		t.Fatal("metadata changed art", e)
	}
	for _, modify := range []func(*LandscapeState){func(s *LandscapeState) { s.Weather = "snow" }, func(s *LandscapeState) { s.Season = "winter" }, func(s *LandscapeState) { s.Light = "night" }, func(s *LandscapeState) { s.Date = "2026-04-13" }} {
		v := base
		modify(&v)
		got, e := RenderLivingLandscape(s, v)
		if e != nil || got == first {
			t.Fatal("state did not change art", e)
		}
		checkDisplaySVG(t, []byte(got))
	}
	s.ShowHeader = true
	s.ShowFooter = true
	raw, e := RenderLivingLandscape(s, base)
	if e != nil || !strings.Contains(raw, "ILLUSTRATIVE") || !strings.Contains(raw, "LIVING LANDSCAPES") {
		t.Fatal(e)
	}
	theme := ThemePresets()[1]
	out, e := themeSVG([]byte(raw), s, theme)
	if e != nil {
		t.Fatal(e)
	}
	checkDisplaySVG(t, out)
	if !bytes.Equal([]byte(strings.Join(protectedInkSequence(t, []byte(raw)), ",")), []byte(strings.Join(protectedInkSequence(t, out), ","))) {
		t.Fatal("theme recolored art")
	}
}
