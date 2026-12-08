package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"
)

func TestNaturalHistoryVerifiedSourcesAndCollection(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for i := 0; i < 6; i++ {
		works, e := museumCandidates("daily", "natural", now.AddDate(0, 0, i))
		if e != nil || len(works) != 6 || seen[works[0].ID] {
			t.Fatal("natural rotation", e)
		}
		seen[works[0].ID] = true
	}
	for _, collection := range []string{"botanical", "birds", "astronomical"} {
		works, e := museumCandidates("daily", collection, now)
		if e != nil || len(works) != 2 || works[0].Collection != collection {
			t.Fatal(collection, e)
		}
	}
	for _, collection := range []string{"all", "woodblock", "japan"} {
		works, _ := museumCandidates("daily", collection, now)
		want := map[string]int{"all": 6, "woodblock": 5, "japan": 2}[collection]
		if len(works) != want {
			t.Fatal("existing collection changed", collection)
		}
	}
	hashes := map[string]bool{}
	for _, w := range MuseumWorks() {
		rec, raw, e := museumSource(w)
		if e != nil || !rec.PublicDomain || hashes[rec.SHA256] || fmt.Sprintf("%x", sha256.Sum256(raw)) != rec.SHA256 {
			t.Fatal("source invalid or duplicate", w.ID, e)
		}
		hashes[rec.SHA256] = true
		if !seen[w.ID] {
			continue
		}
		info, e := museumInfo(w)
		if e != nil || info.Institution == "" || info.Rights == "" {
			t.Fatal(w.ID, e)
		}
		if w.Collection == "astronomical" {
			if info.Institution != "Library of Congress" || strings.Contains(info.Rights, "CC0") || !strings.Contains(info.Rights, "No known restrictions on publication in the U.S.") {
				t.Fatal("incorrect LOC rights", info)
			}
			bad := rec
			bad.RightsAdvisory = "copyright restricted"
			if validMuseumInstitution(bad) {
				t.Fatal("unverified rights accepted")
			}
			cropped, e := museumDisplaySource(w, raw)
			if e != nil {
				t.Fatal(e)
			}
			im, e := png.Decode(bytes.NewReader(cropped))
			r := museumScanCrops[w.ObjectID]
			if e != nil || im.Bounds() != image.Rect(0, 0, r.Dx(), r.Dy()) {
				t.Fatal("scan crop", e)
			}
		} else if info.Institution != "The Met / Open Access" || !strings.Contains(info.Rights, "CC0") {
			t.Fatal("incorrect Met rights", info)
		}
		if w.Collection == "birds" && !strings.HasPrefix(info.Artist, "After John James Audubon") {
			t.Fatal("missing exact artist role", info)
		}
		s := DefaultConfig().Scenes[4]
		s.MuseumWork = w.ID
		s.MuseumContext = true
		a, e := RenderMuseum(s, now)
		b, e2 := RenderMuseum(s, now.AddDate(0, 0, 1))
		if e != nil || e2 != nil || !bytes.Equal(a, b) {
			t.Fatal("fixed art nondeterministic", w.ID, e, e2)
		}
		im, e := png.Decode(bytes.NewReader(a))
		if e != nil || im.Bounds() != image.Rect(0, 0, 800, 480) {
			t.Fatal("native frame", e)
		}
		svg, e := MuseumContextSVG(w.ID)
		if e != nil {
			t.Fatal(e)
		}
		checkDisplaySVG(t, []byte(svg))
	}
}
