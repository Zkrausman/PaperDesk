package paperdesk

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSunEstimatesCrossingsPolarAndDST(t *testing.T) {
	// At equator equinox, flat horizon produces rise/set within minutes of 06/18 UTC.
	d := time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	sun := sunDay(d, 0, 0)
	if sun.Rise == nil || sun.Set == nil || math.Abs(sun.Rise.Sub(time.Date(2026, 3, 20, 6, 4, 0, 0, time.UTC)).Minutes()) > 10 || math.Abs(sun.Set.Sub(time.Date(2026, 3, 20, 18, 11, 0, 0, time.UTC)).Minutes()) > 10 {
		t.Fatal(sun)
	}
	if s := sunDay(time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC), 89, 0); s.State != "SUN ABOVE HORIZON ALL DAY" || s.Rise != nil || s.Set != nil {
		t.Fatal(s)
	}
	if s := sunDay(time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC), 89, 0); s.State != "SUN BELOW HORIZON ALL DAY" || s.Rise != nil || s.Set != nil {
		t.Fatal(s)
	}
	loc, _ := time.LoadLocation("America/New_York")
	for _, date := range []string{"2026-03-08", "2026-11-01"} {
		day, _ := time.ParseInLocation("2006-01-02", date, loc)
		sun := sunDay(day, 40.7, -74.0)
		if sun.Rise == nil || sun.Set == nil || sun.Rise.Format("2006-01-02") != date || sun.Set.Format("2006-01-02") != date || sun.Rise.Location() != loc || sun.Set.Location() != loc {
			t.Fatal(date, sun)
		}
	}
}
func TestMoonMeanCycle(t *testing.T) {
	epoch := time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)
	for _, tc := range []struct {
		days  float64
		phase string
		illum float64
	}{{0, "New moon", 0}, {29.530588853 / 4, "First quarter", .5}, {29.530588853 / 2, "Full moon", 1}, {29.530588853 * 3 / 4, "Last quarter", .5}, {29.530588853, "New moon", 0}} {
		m := moonAt(epoch.Add(time.Duration(tc.days * 24 * float64(time.Hour))))
		if m.Phase != tc.phase || math.Abs(m.Illumination-tc.illum) > .001 {
			t.Fatal(m, tc)
		}
	}
}
func TestSkyValidationLocationPrivacyAndPersistence(t *testing.T) {
	s := DefaultConfig().Scenes[3]
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	frame, e := RenderAstronomy(s, now)
	if e != nil || !strings.Contains(frame, "LOCATION NOT SET") || !strings.Contains(frame, "NOT A STAR MAP") {
		t.Fatal(e)
	}
	lat, lon := 51.48, 0.0
	s.SkyLatitude = &lat
	if ValidateScene(s) == nil {
		t.Fatal("partial location accepted")
	}
	s.SkyLongitude = &lon
	s.SkyZone = "Europe/London"
	s.SkyDate = "2026-12-08"
	f, e := RenderAstronomy(s, now)
	f2, _ := RenderAstronomy(s, now.Add(48*time.Hour))
	if e != nil || f != f2 || strings.Contains(f, "LOCATION NOT SET") || !strings.Contains(f, "Europe/London") {
		t.Fatal(e)
	}
	if strings.Contains(f, "51.48") {
		t.Fatal("coordinate exposed on frame")
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, _ := OpenWorkspace(path)
	w := store.Get()
	w.Scenes[3] = s
	if _, e = store.Save(w); e != nil {
		t.Fatal(e)
	}
	other, e := OpenWorkspace(path)
	if e != nil || *other.Get().Scenes[3].SkyLatitude != lat {
		t.Fatal(e)
	}
	a := other.Get()
	*a.Scenes[3].SkyLatitude = 88
	if *other.Get().Scenes[3].SkyLatitude != lat {
		t.Fatal("mutable pointer exposed")
	}
	bad := s
	bad.SkyZone = "Local"
	if ValidateScene(bad) == nil {
		t.Fatal("guessed zone accepted")
	}
	bad = s
	v := 91.0
	bad.SkyLatitude = &v
	if ValidateScene(bad) == nil {
		t.Fatal("bad latitude accepted")
	}
}

func TestCivilMidnightDST(t *testing.T) {
	loc, _ := time.LoadLocation("America/Sao_Paulo")
	day := time.Date(2018, 11, 4, 12, 0, 0, 0, loc)
	start := civilBoundary(day, "2018-11-04")
	end := civilBoundary(day.Add(24*time.Hour), "2018-11-05")
	if start.Format("2006-01-02 15:04") != "2018-11-04 01:00" || end.Sub(start) != 23*time.Hour {
		t.Fatal(start, end)
	}
}
