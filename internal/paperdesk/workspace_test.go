package paperdesk

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWorkspaceRoundTripConflictAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "workspace.json")
	s, err := OpenWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	w := legacyWorkspace()
	w.Scenes[0].Title = "My desk"
	w.Scenes[0].Template = "mirror"
	w.Scenes[0].Widgets = []string{"calendar", "agenda", "gallery"}
	w.Rotation.Enabled = true
	w.Rotation.IntervalMinutes = 17
	w.Rotation.PageIDs = []string{"gallery", "agenda"}
	saved, err := s.Save(w)
	if err != nil || saved.Revision != 1 {
		t.Fatalf("save: %+v %v", saved, err)
	}
	if _, err := s.Save(w); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale write: %v", err)
	}
	reopened, err := OpenWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Get()
	if got.Scenes[0].Title != "My desk" || got.Scenes[0].Template != "mirror" || !got.Rotation.Enabled || got.Rotation.IntervalMinutes != 17 || got.Rotation.PageIDs[0] != "gallery" {
		t.Fatalf("reopened: %+v", got)
	}
	got.Scenes[0].Widgets[0] = "invalid"
	if reopened.Get().Scenes[0].Widgets[0] != "calendar" {
		t.Fatal("store exposed mutable slice")
	}
	bad := reopened.Get()
	bad.Rotation.IntervalMinutes = 4
	if _, err := reopened.Save(bad); err == nil {
		t.Fatal("invalid schedule saved")
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(b, []byte("My desk")) {
		t.Fatal("valid file lost")
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temporary files left: %v", entries)
	}
}
func TestWorkspaceMigrationAndBounds(t *testing.T) {
	w := legacyWorkspace()
	w.Version = 1
	w.Revision = 3
	w.Scenes[0].Title = "Legacy"
	data, _ := json.Marshal(w)
	got, err := DecodeWorkspace(bytes.NewReader(data))
	if err != nil || got.Version != WorkspaceVersion || got.Revision != 3 || got.Scenes[0].Title != "Legacy" {
		t.Fatalf("migrate: %+v %v", got, err)
	}
	for _, input := range []string{strings.Repeat(" ", MaxWorkspaceBytes+1), `{"version":99}`, string(data) + ` {}`, `{"version":2,"unknown":true}`} {
		if _, err := DecodeWorkspace(strings.NewReader(input)); err == nil {
			t.Fatal("accepted invalid workspace")
		}
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	if err := os.WriteFile(path, []byte(`{"version":99}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenWorkspace(path); err == nil {
		t.Fatal("opened unsupported file")
	}
}
func TestFailedWritePreservesState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace.json")
	s, err := OpenWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	w := s.Get()
	w.Scenes[0].Title = "New"
	if _, err := s.Save(w); err == nil {
		t.Fatal("unexpected save")
	}
	if s.Get().Revision != 0 || s.Get().Scenes[0].Title == "New" {
		t.Fatal("failed write changed state")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatal("temporary file leaked")
	}
}
func TestWorkspaceAPI(t *testing.T) {
	s, err := OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, s)
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest("GET", "/api/workspace", nil))
	if get.Code != 200 {
		t.Fatal(get.Code)
	}
	var w Workspace
	if err := json.Unmarshal(get.Body.Bytes(), &w); err != nil {
		t.Fatal(err)
	}
	w.Scenes[0].Title = "Saved through API"
	data, _ := json.Marshal(w)
	put := func() int {
		r := httptest.NewRequest("PUT", "/api/workspace", bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		out := httptest.NewRecorder()
		h.ServeHTTP(out, r)
		return out.Code
	}
	if code := put(); code != 200 {
		t.Fatal(code)
	}
	if code := put(); code != http.StatusConflict {
		t.Fatal(code)
	}
	w = s.Get()
	w.Rotation.PageIDs = []string{"agenda"}
	data, _ = json.Marshal(w)
	if code := put(); code != 422 {
		t.Fatal(code)
	}
}
func TestLayoutSlotsAndWidgetOrder(t *testing.T) {
	for _, name := range []string{"classic", "mirror", "columns"} {
		for n := 1; n <= 3; n++ {
			slots, err := LayoutSlots(name, n)
			if err != nil || len(slots) != n {
				t.Fatal(name, n, err)
			}
			for i, r := range slots {
				if r.X < 32 || r.Y < 166 || r.X+r.W > 768 || r.Y+r.H > 442 || r.W <= 0 || r.H <= 0 {
					t.Fatal(r)
				}
				for _, other := range slots[:i] {
					if r.X < other.X+other.W && r.X+r.W > other.X && r.Y < other.Y+other.H && r.Y+r.H > other.Y {
						t.Fatal("overlapping slots", r, other)
					}
				}
			}
		}
	}
	if _, err := LayoutSlots("bogus", 2); err == nil {
		t.Fatal("unknown template")
	}
	a := LegacyConfig().Scenes[0]
	a.Template = "mirror"
	a.Widgets = []string{"gallery", "calendar", "agenda"}
	first, err := RenderSVG(a)
	if err != nil {
		t.Fatal(err)
	}
	a.Widgets = []string{"agenda", "calendar", "gallery"}
	second, err := RenderSVG(a)
	if err != nil || first == second || !strings.Contains(first, `x="306" y="166"`) {
		t.Fatal("placement did not affect render")
	}
}

func TestVersionTwoMigrationPreservesM2(t *testing.T) {
	w := legacyWorkspace()
	w.Version = 2
	w.Revision = 15
	w.Scenes[0].Template = "mirror"
	w.Scenes[0].Widgets = []string{"gallery", "agenda", "calendar"}
	w.Rotation.Enabled = true
	w.Rotation.PageIDs = []string{"gallery", "agenda"}
	w.Rotation.IntervalMinutes = 19
	data, e := json.Marshal(w)
	if e != nil {
		t.Fatal(e)
	}
	migrated, e := DecodeWorkspace(bytes.NewReader(data))
	if e != nil || migrated.Version != WorkspaceVersion || migrated.Revision != 15 || migrated.Scenes[0].Template != "mirror" || migrated.Scenes[0].Widgets[0] != "gallery" || !migrated.Rotation.Enabled || migrated.Rotation.IntervalMinutes != 19 || migrated.Rotation.PageIDs[0] != "gallery" || migrated.Scenes[0].UseCalendar || len(migrated.Scenes[1].PhotoIDs) != 0 {
		t.Fatalf("unexpected migration: %+v %v", migrated, e)
	}
}

func legacyWorkspace() Workspace {
	c := LegacyConfig()
	return Workspace{Version: WorkspaceVersion, Scenes: c.Scenes, Rotation: c.Rotation, ThemeDefault: OriginalTheme}
}
