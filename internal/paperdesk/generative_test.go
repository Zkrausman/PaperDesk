package paperdesk

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDailyEditionDeterministicAndPersistent(t *testing.T) {
	s := DefaultConfig().Scenes[2]
	s.ShowFooter = true
	a := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for _, style := range []string{"geometry", "woodblock"} {
		s.ArtStyle = style
		for _, now := range []time.Time{a, a.Add(23 * time.Hour)} {
			got, e := RenderGenerative(s, now)
			first, _ := RenderGenerative(s, a)
			if e != nil || got != first || !strings.Contains(got, "2026-12-08 UTC") || strings.Contains(got, "%!") {
				t.Fatal(style, e)
			}
		}
		first, _ := RenderGenerative(s, a)
		next, _ := RenderGenerative(s, a.Add(24*time.Hour))
		if first == next {
			t.Fatal("no daily changes")
		}
		s.ArtDate = "2026-12-08"
		pinned, _ := RenderGenerative(s, a.Add(48*time.Hour))
		if first != pinned {
			t.Fatal("pinned date ignored")
		}
		s.ArtDate = ""
	}
	s.ArtDate = "2026-02-30"
	if ValidateScene(s) == nil {
		t.Fatal("invalid pin date")
	}
	s.ArtDate = "2026-12-08"
	s.ArtStyle = "woodblock"
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, _ := OpenWorkspace(path)
	w := store.Get()
	w.Scenes[2] = s
	if _, e := store.Save(w); e != nil {
		t.Fatal(e)
	}
	other, e := OpenWorkspace(path)
	if e != nil || other.Get().Scenes[2].ArtDate != s.ArtDate || other.Get().Scenes[2].ArtStyle != s.ArtStyle {
		t.Fatal(e)
	}
}
