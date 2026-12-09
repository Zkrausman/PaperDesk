package paperdesk

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"testing"
	"time"
)

func TestSeasonalLocalSelection(t *testing.T) {
	p := OfficeProfile{Version: 1, Configured: true, City: "Example city", Zone: "America/New_York", Latitude: 45, Longitude: -70, WeatherProvider: "manual"}
	now := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		lat                      float64
		date, season, hemisphere string
	}{
		{45, "2026-11-30", "autumn", "north"}, {-45, "2026-11-30", "spring", "south"}, {0, "2026-11-30", "unknown", "tropical"},
	} {
		p.Latitude = v.lat
		s := ResolveSeasonal(now, p, "auto")
		if s.Season != v.season || s.Date != v.date || s.Hemisphere != v.hemisphere {
			t.Fatal(s)
		}
	}
	s := ResolveSeasonal(now, OfficeProfile{}, "auto")
	if s.Date != "2026-12-01" || s.Season != "unknown" || s.Hemisphere != "unknown" {
		t.Fatal(s)
	}
	s = ResolveSeasonal(now, p, "winter")
	if s.Season != "winter" {
		t.Fatal(s)
	}
	for _, season := range []string{"winter", "spring", "summer", "autumn", "unknown"} {
		st := SeasonalState{Date: "2026-12-08", Season: season}
		candidates, e := seasonalCandidates(st)
		if e != nil || len(candidates) < 2 {
			t.Fatal(candidates, e)
		}
		again, e := seasonalCandidates(st)
		if e != nil || again[0].ID != candidates[0].ID {
			t.Fatal(again, e)
		}
		st.Date = "2026-12-09"
		next, e := seasonalCandidates(st)
		if e != nil || next[0].ID == candidates[0].ID {
			t.Fatal(next, e)
		}
		for _, w := range candidates {
			info, e := museumInfo(w)
			if e != nil || info.Rights != "Public domain / CC0" || info.Artist == "" {
				t.Fatal(w, e)
			}
		}
	}
}
func TestSeasonalNativeArtAndTheme(t *testing.T) {
	s := SeasonalArtScene()
	if s.ShowHeader || s.ShowFooter || s.MuseumCaption {
		t.Fatal("unexpected chrome")
	}
	for _, season := range []string{"winter", "spring", "summer", "autumn", "unknown"} {
		st := SeasonalState{Date: "2026-12-08", Season: season}
		a, e := RenderSeasonalArt(s, st, nil)
		if e != nil {
			t.Fatal(e)
		}
		b, e := RenderSeasonalArt(s, st, nil)
		if e != nil || !bytes.Equal(a, b) {
			t.Fatal("nondeterministic", e)
		}
		img, e := png.Decode(bytes.NewReader(a))
		if e != nil || img.Bounds() != image.Rect(0, 0, 800, 480) {
			t.Fatal(e)
		}
		for y := 0; y < 480; y++ {
			for x := 0; x < 800; x++ {
				found := false
				for _, c := range photoPalette {
					r, g, b, a := c.RGBA()
					rr, gg, bb, aa := img.At(x, y).RGBA()
					if r == rr && g == gg && b == bb && a == aa {
						found = true
						break
					}
				}
				if !found {
					t.Fatal("non-device pixel")
				}
			}
		}
	}
	st := SeasonalState{Date: "2026-12-08", Season: "winter"}
	s.ArtFrame.Mat = 24
	s.ArtFrame.Border = 6
	s.ArtFrame.MatInk = yellow
	s.ArtFrame.ThemeInks = false
	a, e := RenderSeasonalArt(s, st, nil)
	if e != nil {
		t.Fatal(e)
	}
	for _, theme := range ThemePresets() {
		b, e := RenderSeasonalArt(s, st, &theme)
		if e != nil || !bytes.Equal(a, b) {
			t.Fatal("theme recolored artwork/mat", e)
		}
	}
	for _, mode := range []int{1, 2, 3} {
		s.ShowHeader = mode&1 != 0
		s.ShowFooter = mode&2 != 0
		b, e := RenderSeasonalArt(s, st, nil)
		if e != nil || bytes.Equal(a, b) {
			t.Fatal("chrome did not change frame", e)
		}
	}
	s.ShowHeader = false
	s.ShowFooter = false
	s.MuseumCaption = true
	b, e := RenderSeasonalArt(s, st, nil)
	if e != nil || bytes.Equal(a, b) {
		t.Fatal("caption did not change frame", e)
	}
	s.ArtFrame.Fit = "cover"
	if ValidateScene(s) == nil {
		t.Fatal("museum art crop accepted")
	}
}
func TestSeasonalMigrationPreservesRotation(t *testing.T) {
	w := DefaultWorkspace()
	w.Version = 13
	old := Scene{ID: "landscape", Kind: "landscape", Title: "Living Landscapes", Accent: blue, Widgets: []string{"landscape"}, ShowHeader: true, ArtFrame: &ArtFrame{Mat: 24, Border: 6, MatInk: white, BorderInk: black, Fit: "cover"}}
	second := old
	second.ID = "landscape-2"
	second.Title = "My art"
	w.Scenes = append(w.Scenes, old, second)
	w.Rotation.PageIDs = append(w.Rotation.PageIDs, old.ID, second.ID)
	w.Rotation.Adaptive = &AdaptiveSchedule{Zone: "UTC", Fallback: old.ID, Rules: []SceneRule{{PageID: second.ID, Mode: "time", Days: 127, Start: 360, End: 720}}}
	raw, e := json.Marshal(w)
	if e != nil {
		t.Fatal(e)
	}
	migrated, e := DecodeWorkspace(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if migrated.Version != WorkspaceVersion || migrated.Rotation.Adaptive.Fallback != old.ID || migrated.Rotation.Adaptive.Rules[0].PageID != second.ID {
		t.Fatal(migrated.Rotation)
	}
	for i, v := range migrated.Scenes[len(w.Scenes)-2:] {
		if v.ID != w.Scenes[len(w.Scenes)-2+i].ID || v.Kind != "seasonal" || v.Widgets[0] != "seasonal" || v.SeasonalMode != "auto" || !v.ShowHeader || v.ArtFrame.Mat != 24 || v.ArtFrame.Border != 6 || v.ArtFrame.Fit != "contain" {
			t.Fatal(v)
		}
	}
	if migrated.Scenes[len(w.Scenes)-2].Title != "Seasonal Art" || migrated.Scenes[len(w.Scenes)-1].Title != "My art" {
		t.Fatal("title not preserved")
	}
}
