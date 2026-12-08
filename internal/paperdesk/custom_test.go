package paperdesk

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCustomCompositionValidation(t *testing.T) {
	base := CustomSampleScene()
	if e := ValidateScene(base); e != nil {
		t.Fatal(e)
	}
	cases := map[string]func(*Scene){
		"overlap":       func(s *Scene) { s.Composition[1].X = 0 },
		"bounds":        func(s *Scene) { s.Composition[0].W = 5 },
		"duplicate":     func(s *Scene) { s.Composition[1].ID = s.Composition[0].ID },
		"unknown font":  func(s *Scene) { s.Composition[0].Font = "url(https://example.invalid)" },
		"control":       func(s *Scene) { s.Composition[0].Body = "bad\u0000" },
		"long":          func(s *Scene) { s.Composition[0].Body = strings.Repeat("A", 121) },
		"wrong scene":   func(s *Scene) { s.Kind = "agenda"; s.ID = "test"; s.Widgets = []string{"agenda"} },
		"weather value": func(s *Scene) { s.Composition[3].Body = "invented value" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s := CustomSampleScene()
			change(&s)
			if ValidateScene(s) == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
}
func TestCustomRenderingAndThemes(t *testing.T) {
	s := CustomSampleScene()
	s.Composition[0].Body = "<svg>safe & escaped"
	svg, e := RenderCustom(s, CustomData{})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(svg, `width="800" height="480"`) || strings.Contains(svg, "<svg>safe") || !strings.Contains(svg, "&lt;svg&gt;") || !strings.Contains(svg, "NO FORECAST") {
		t.Fatal("missing exact frame or escaping/unknown status")
	}
	now := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	high, low := 12.0, 4.0
	w := WeatherSnapshot{Version: 1, Place: "Sample", Zone: "UTC", IssuedAt: now, Days: []WeatherDay{{Date: now.Format("2006-01-02"), HighC: &high, LowC: &low}}}
	s.Composition[4] = CustomWidget{ID: "local-agenda", Kind: "calendar", Title: "Local agenda", Font: "sans", X: 2, Y: 1, W: 2, H: 1}
	svg, e = RenderCustom(s, CustomData{Forecast: &w, Weather: WeatherStatus{Stale: true}, Now: now, Agenda: &AgendaView{Stale: true, Items: []AgendaItem{{Title: "Synthetic review"}}}})
	if e != nil || !strings.Contains(svg, "FORECAST · STALE") || !strings.Contains(svg, "LOCAL ICS · STALE") || !strings.Contains(svg, "Synthetic review") {
		t.Fatalf("missing stale local source indicators: %v", e)
	}
	for _, theme := range ThemePresets() {
		b, kind, e := ThemePreview(theme, "custom")
		if e != nil || !strings.HasPrefix(kind, "image/svg") || !bytes.Contains(b, []byte("SYNTHETIC")) {
			t.Fatalf("%s: %s: %v", theme.ID, kind, e)
		}
	}
}
func TestCustomWorkspaceMigrationAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	old := store.Get()
	old.Version = 5
	raw, _ := json.Marshal(old)
	migrated, e := DecodeWorkspace(bytes.NewReader(raw))
	if e != nil || migrated.Version != WorkspaceVersion || migrated.ThemeDefault != old.ThemeDefault {
		t.Fatalf("migration: %v", e)
	}
	w := store.Get()
	s := CustomSampleScene()
	w.Scenes = append(w.Scenes, s)
	w.Rotation.PageIDs = append(w.Rotation.PageIDs, s.ID)
	saved, e := store.Save(w)
	if e != nil {
		t.Fatal(e)
	}
	saved.Scenes[len(saved.Scenes)-1].Composition[0].Title = "Mutated copy"
	again, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	if again.Get().Scenes[len(w.Scenes)-1].Composition[0].Title != s.Composition[0].Title || store.Get().Scenes[len(w.Scenes)-1].Composition[0].Title != s.Composition[0].Title {
		t.Fatal("composition lost or aliased")
	}
}
