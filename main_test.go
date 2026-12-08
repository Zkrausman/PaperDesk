package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the production embedded assets and same handler constructed by main,
// without binding a socket or running a browser.
func TestEmbeddedEditorEntryPoint(t *testing.T) {
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, route := range []struct{ path, fragment string }{{"/", "id=\"save-workspace\""}, {"/", "id=\"weather-import\""}, {"/", "id=\"office-save\""}, {"/", "id=\"sky-settings-save\""}, {"/", "id=\"theme-studio\""}, {"/api/themes", "\"id\":\"midnight\""}, {"/theme-studio.mjs", "contrastRatio"}, {"/sky-status.mjs", "skyFrameKey"}, {"/api/sky/settings", "\"contactSaved\":false"}, {"/api/office", "\"weatherProvider\":\"manual\""}, {"/", "id=\"sky-apply\""}, {"/", "id=\"museum-caption\""}, {"/daily-frame.mjs", "dailyFrameKey"}, {"/weather-status.mjs", "weatherFrameKey"}, {"/app.js", "/api/workspace"}, {"/api/museum", "\"fallback\":false"}, {"/", "id=\"museum-context\""}, {"/photo-curation.mjs", "collectionIDs"}, {"/", "id=\"photo-collection-filter\""}, {"/adaptive-scenes.mjs", "canSelectAdaptive"}, {"/", "id=\"adaptive-enabled\""}, {"/widget-studio.mjs", "validComposition"}, {"/", "id=\"custom-grid\""}, {"/virtual-device.mjs", "VirtualDevice"}, {"/", "id=\"virtual-offer\""}, {"/rotation.mjs", "pageAtElapsed"}, {"/quantize.mjs", "quantizeRGBA"}, {"/api/workspace", "\"version\":9"}, {"/api/content", "\"available\":false"}} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", route.path, nil))
		if w.Code != 200 || !strings.Contains(w.Body.String(), route.fragment) {
			t.Errorf("%s: status %d, missing %q", route.path, w.Code, route.fragment)
		}
		if strings.HasSuffix(route.path, ".mjs") && !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Errorf("%s has unexpected MIME type %s", route.path, w.Header().Get("Content-Type"))
		}
	}
}

func TestCustomWidgetEntryPoint(t *testing.T) {
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	scene := paperdesk.CustomSampleScene()
	send := func(method, path string, value any) *httptest.ResponseRecorder {
		data, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	w := send("POST", "/api/render-content", map[string]any{"scene": scene, "photoIndex": 0})
	if w.Code != 200 || !strings.Contains(w.Body.String(), "WIDGET STUDIO") {
		t.Fatalf("custom render %d: %s", w.Code, w.Body)
	}
	doc := store.Get()
	doc.Scenes = append(doc.Scenes, scene)
	doc.Rotation.PageIDs = append(doc.Rotation.PageIDs, scene.ID)
	w = send("PUT", "/api/workspace", doc)
	if w.Code != 200 {
		t.Fatalf("save %d: %s", w.Code, w.Body)
	}
	scene.Composition[1].X = 0
	w = send("POST", "/api/render-content", map[string]any{"scene": scene, "photoIndex": 0})
	if w.Code != 422 {
		t.Fatalf("overlap should fail, status=%d", w.Code)
	}
}

func TestAdaptiveSelectionEntryPoint(t *testing.T) {
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, tc := range []struct {
		body  string
		code  int
		match string
	}{
		{`{"schedule":{"zone":"UTC","fallback":"sky","rules":[{"pageId":"art","mode":"time","days":127,"start":480,"end":720}]},"pageIds":["art","sky"],"at":"2026-12-08T09:00:00Z"}`, 200, `"pageId":"art"`},
		{`{"schedule":{"zone":"office","fallback":"sky","rules":[{"pageId":"art","mode":"daylight","days":127,"start":0,"end":0}]},"pageIds":["art","sky"]}`, 200, `"reason":"office-location-required"`},
		{`{"schedule":{"zone":"UTC","fallback":"unknown","rules":[{"pageId":"art","mode":"time","days":127,"start":480,"end":720}]},"pageIds":["art","sky"]}`, 422, "fallback page"},
	} {
		req := httptest.NewRequest("POST", "/api/adaptive-preview", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != tc.code || !strings.Contains(w.Body.String(), tc.match) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
}

func TestPhotoCurationEntryPoint(t *testing.T) {
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	img := image.NewRGBA(image.Rect(0, 0, 120, 40))
	img.SetRGBA(90, 20, color.RGBA{216, 80, 69, 255})
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/photos", bytes.NewReader(buf.Bytes()))
	req.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	var info paperdesk.PhotoInfo
	if err = json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	scene := paperdesk.LegacyConfig().Scenes[1]
	scene.PhotoIDs = []string{info.ID}
	scene.PhotoFit = "smart"
	scene.PhotoDither = "diffusion"
	scene.PhotoIntervalMinutes = 30
	doc := store.Get()
	doc.Scenes = append(doc.Scenes, scene)
	doc.Rotation.PageIDs = append(doc.Rotation.PageIDs, scene.ID)
	doc.PhotoCuration = &paperdesk.PhotoCuration{Favorites: []string{info.ID}, Albums: []paperdesk.PhotoAlbum{{ID: "album-1", Name: "Synthetic", PhotoIDs: []string{info.ID}}}}
	send := func(method, path string, value any) *httptest.ResponseRecorder {
		data, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	w = send("PUT", "/api/workspace", doc)
	if w.Code != 200 {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	w = send("POST", "/api/render-content", map[string]any{"scene": scene, "photoIndex": 0})
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("render status %d", w.Code)
	}
	rendered, err := png.Decode(w.Body)
	if err != nil || rendered.Bounds().Dx() != 800 || rendered.Bounds().Dy() != 480 {
		t.Fatalf("not native PNG: %v", err)
	}
}
