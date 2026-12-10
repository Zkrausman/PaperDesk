package paperdesk

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// Compare the real content handler's explicit per-page palette route against
// the supplied palette route used for classic and Next Studio draft previews.
// Freeze the clock and use synthetic, empty content in a private temp root.
func TestModernClassicThemeRenderAgreement(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "frontend", "tests", "scene-defaults.json"))
	if err != nil {
		t.Fatal(err)
	}
	var scenes []Scene
	if err := json.Unmarshal(raw, &scenes); err != nil || len(scenes) != 9 {
		t.Fatalf("scene defaults: %v", err)
	}
	root := t.TempDir()
	store, err := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	content := NewLocalContent(root)
	content.now = func() time.Time { return time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC) }
	handler := NewContentHandler(fstest.MapFS{}, store, content)
	render := func(t *testing.T, s Scene, p *Theme) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(struct {
			Scene      Scene  `json:"scene"`
			PhotoIndex int    `json:"photoIndex"`
			Theme      *Theme `json:"theme,omitempty"`
		}{Scene: s, Theme: p})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s render: %d", s.Kind, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private frame cache header")
		}
		return rec
	}
	for _, scene := range scenes {
		for _, id := range []string{OriginalTheme, "newspaper", "midnight"} {
			t.Run(scene.Kind+"/"+id, func(t *testing.T) {
				explicit := scene
				explicit.ThemeID = id
				legacy := render(t, explicit, nil)
				draft := scene
				var palette *Theme
				if id == OriginalTheme {
					draft.ThemeID = OriginalTheme
				} else {
					p, ok := presetTheme(id)
					if !ok {
						t.Fatal("missing palette")
					}
					palette = &p
				}
				modern := render(t, draft, palette)
				media := legacy.Header().Get("Content-Type")
				if modern.Header().Get("Content-Type") != media || !bytes.Equal(legacy.Body.Bytes(), modern.Body.Bytes()) {
					t.Fatal("explicit and draft theme paths differ")
				}
				switch {
				case media == "image/png":
					packed, err := PackFramePNG(modern.Body.Bytes())
					if err != nil || ValidateFrame(packed) != nil {
						t.Fatal("invalid native frame", err)
					}
				case strings.HasPrefix(media, "image/svg+xml"):
					if !strings.Contains(modern.Body.String(), `width="800"`) || !strings.Contains(modern.Body.String(), `height="480"`) {
						t.Fatal("wrong SVG size")
					}
				default:
					t.Fatalf("unexpected media %q", media)
				}
			})
		}
	}
	if store.Get().Revision != 0 {
		t.Fatal("preview changed workspace revision")
	}
}
