package paperdesk

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestMuseumVerifiedSourcesAndSixInkRendering(t *testing.T) {
	scene := DefaultConfig().Scenes[4]
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, work := range MuseumWorks() {
		t.Run(work.ID, func(t *testing.T) {
			rec, src, e := museumSource(work)
			if e != nil || !rec.PublicDomain || len(src) == 0 || rec.SHA256 == "" || rec.Artist == "" {
				t.Fatal(e)
			}
			svg, e := MuseumCaptionSVG(work.ID)
			if e != nil || !strings.Contains(svg, rec.Artist) || !strings.Contains(svg, "PUBLIC DOMAIN") {
				t.Fatal(e)
			}
			scene.MuseumWork = work.ID
			var previous []byte
			for _, caption := range []bool{true, false} {
				scene.MuseumCaption = caption
				data, e := RenderMuseum(scene, now)
				if e != nil {
					t.Fatal(e)
				}
				again, e := RenderMuseum(scene, now.Add(24*time.Hour))
				if e != nil || !bytes.Equal(data, again) {
					t.Fatal("fixed artwork nondeterministic", e)
				}
				im, e := png.Decode(bytes.NewReader(data))
				if e != nil || im.Bounds().Dx() != 800 || im.Bounds().Dy() != 480 {
					t.Fatal(e)
				}
				for y := 0; y < 480; y++ {
					for x := 0; x < 800; x++ {
						valid := false
						r, g, b, a := im.At(x, y).RGBA()
						for _, c := range photoPalette {
							rr, gg, bb, aa := c.RGBA()
							if r == rr && g == gg && b == bb && a == aa {
								valid = true
								break
							}
						}
						if !valid {
							t.Fatal("nondevice pixel", x, y)
						}
					}
				}
				if bytes.Equal(previous, data) {
					t.Fatal("caption switch unchanged")
				}
				previous = data
			}
		})
	}
}
func TestMuseumRotationPersistenceAndRoutes(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for i := 0; i < 3; i++ {
		d := now.Add(time.Duration(i) * 24 * time.Hour)
		w, e := museumWorkFor("daily", d)
		again, _ := museumWorkFor("daily", d.Add(time.Hour))
		if e != nil || seen[w.ID] || w.ID != again.ID {
			t.Fatal(w, e)
		}
		seen[w.ID] = true
	}
	root := t.TempDir()
	c := NewLocalContent(root)
	c.now = func() time.Time { return now }
	path := filepath.Join(root, "workspace.json")
	s, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	w := s.Get()
	scene := w.Scenes[4]
	scene.MuseumWork = "ejiri"
	scene.MuseumCaption = false
	w.Scenes[4] = scene
	if _, e = s.Save(w); e != nil {
		t.Fatal(e)
	}
	reopened, e := OpenWorkspace(path)
	if e != nil || reopened.Get().Scenes[4].MuseumWork != "ejiri" || reopened.Get().Scenes[4].MuseumCaption {
		t.Fatal(e)
	}
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, s, c)
	req, _ := json.Marshal(map[string]any{"scene": scene, "photoIndex": 0})
	r := postJSON(h, "/api/render-content", req)
	expected, e := RenderMuseum(scene, now)
	if e != nil || r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !bytes.Equal(expected, r.Body.Bytes()) {
		t.Fatal(r.Code, e)
	}
	setup, _ := json.Marshal(map[string]any{"sceneId": scene.ID, "scene": scene})
	if r := postJSON(h, "/api/setup-simulation", setup); r.Code != 200 || !strings.Contains(r.Body.String(), "\"physicalFlashAttempted\":false") {
		t.Fatal(r.Code)
	}
	req, _ = json.Marshal(scene)
	if r := postJSON(testHandler(), "/api/render", req); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" {
		t.Fatal(r.Code)
	}
	scene.MuseumWork = "../../anything"
	if ValidateScene(scene) == nil {
		t.Fatal("arbitrary asset accepted")
	}
	request := httptest.NewRequest("GET", "/museum_assets/36491.jpg", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, request)
	if rr.Code != 404 {
		t.Fatal("raw embedded image unexpectedly served")
	}
}
