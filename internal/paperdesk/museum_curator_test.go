package paperdesk

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"
)

func TestMuseumCollectionAndFallback(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for i := 0; i < 6; i++ {
		works, e := museumCandidates("daily", "all", now.AddDate(0, 0, i))
		if e != nil || len(works) != 6 || seen[works[0].ID] {
			t.Fatalf("bad six-work rotation %+v %v", works, e)
		}
		seen[works[0].ID] = true
	}
	works, e := museumCandidates("daily", "japan", now)
	if e != nil || len(works) != 2 || works[0].Collection != "japan" {
		t.Fatal("collection", e)
	}
	w, fallback, ok := firstVerifiedMuseum(works, func(w MuseumWork) bool { return w.ID == works[1].ID })
	if !ok || !fallback || w.ID != works[1].ID {
		t.Fatal("fallback not confined to collection")
	}
	s := DefaultConfig().Scenes[4]
	s.MuseumContext = true
	got, e := renderMuseumCandidates(works, func(w MuseumWork, f bool) ([]byte, error) {
		if !f {
			return nil, errors.New("corrupt primary")
		}
		if w.ID != works[1].ID {
			t.Fatal("wrong alternate")
		}
		_, src, e := museumSource(w)
		if e != nil {
			return nil, e
		}
		return renderMuseumContext(s, w, src, nil, f)
	}, func() ([]byte, error) { t.Fatal("verified alternate skipped"); return nil, nil })
	if e != nil {
		t.Fatal(e)
	}
	plate, e := museumPlate("museum-fallback.png", nil)
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(bytes.NewReader(got))
	if e != nil {
		t.Fatal(e)
	}
	for y := 0; y < 24; y++ {
		for x := 0; x < 800; x++ {
			if im.At(x, y) != plate.At(x, y) {
				r, g, b, a := im.At(x, y).RGBA()
				r2, g2, b2, a2 := plate.At(x, y).RGBA()
				if r != r2 || g != g2 || b != b2 || a != a2 {
					t.Fatal("fallback badge missing")
				}
			}
		}
	}
	fixed, e := museumCandidates("water-pitcher", "japan", now)
	if e != nil || len(fixed) != 1 {
		t.Fatal("fixed selection silently substituted")
	}
	empty, e := renderMuseumCandidates(fixed, func(MuseumWork, bool) ([]byte, error) { return nil, errors.New("unavailable") }, func() ([]byte, error) { return museumOfflineFrame(nil) })
	expected, _ := museumOfflineFrame(nil)
	if e != nil || !bytes.Equal(empty, expected) {
		t.Fatal("wrong no-art fallback", e)
	}
}
func TestMuseumCuratorVerifiedAndThemed(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, work := range MuseumWorks() {
		info, e := museumInfo(work)
		if e != nil || info.Era == "" || info.Context == "" || !(strings.HasPrefix(info.Source, "https://www.metmuseum.org/") || strings.HasPrefix(info.Source, "https://www.loc.gov/")) {
			t.Fatal(work.ID, e)
		}
		selected, e := museumSelection(work.ID, "all", now, true, true)
		if e != nil || selected.Selected == nil || selected.Selected.ID != work.ID || selected.Fallback {
			t.Fatal("unverified work", work.ID, e)
		}
		s := DefaultConfig().Scenes[4]
		s.MuseumWork = work.ID
		s.MuseumContext = true
		art, e := RenderMuseum(s, now)
		if e != nil {
			t.Fatal(e)
		}
		var dark Theme
		for _, th := range ThemePresets() {
			if th.ID == "midnight" {
				dark = th
			}
		}
		themed, e := renderMuseum(s, now, &dark)
		if e != nil {
			t.Fatal(e)
		}
		im, _ := png.Decode(bytes.NewReader(art))
		other, _ := png.Decode(bytes.NewReader(themed))
		if im.Bounds().Dx() != 800 || im.Bounds().Dy() != 480 {
			t.Fatal("wrong dimensions")
		}
		for y := 74; y < 438; y++ {
			for x := 24; x < 494; x++ {
				r, g, b, a := im.At(x, y).RGBA()
				rr, gg, bb, aa := other.At(x, y).RGBA()
				if r != rr || g != gg || b != bb || a != aa {
					t.Fatal("theme recolored artwork")
				}
			}
		}
	}
}
