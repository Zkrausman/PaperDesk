package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the production embedded assets and same handler constructed by main,
// without binding a socket or running a browser.
func TestEmbeddedEditorEntryPoint(t *testing.T) {
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, route := range []struct{ path, fragment string }{{"/", "id=\"save-workspace\""}, {"/", "id=\"weather-import\""}, {"/", "id=\"office-save\""}, {"/", "id=\"sky-settings-save\""}, {"/", "id=\"theme-studio\""}, {"/api/themes", "\"id\":\"midnight\""}, {"/theme-studio.mjs", "contrastRatio"}, {"/sky-status.mjs", "skyFrameKey"}, {"/api/sky/settings", "\"contactSaved\":false"}, {"/api/office", "\"weatherProvider\":\"manual\""}, {"/", "id=\"sky-apply\""}, {"/", "id=\"museum-caption\""}, {"/daily-frame.mjs", "dailyFrameKey"}, {"/weather-status.mjs", "weatherFrameKey"}, {"/app.js", "/api/workspace"}, {"/api/museum", "\"fallback\":false"}, {"/", "id=\"museum-context\""}, {"/photo-curation.mjs", "collectionIDs"}, {"/", "id=\"photo-collection-filter\""}, {"/adaptive-scenes.mjs", "canSelectAdaptive"}, {"/", "id=\"adaptive-enabled\""}, {"/widget-studio.mjs", "validComposition"}, {"/", "id=\"custom-grid\""}, {"/virtual-device.mjs", "VirtualDevice"}, {"/setup-readiness.mjs", "setupFailureMessage"}, {"/setup-wizard.mjs", "deviceCompatibility"}, {"/", "id=\"restore-dialog\""}, {"/api/workspace/backup", "\"version\": 15"}, {"/", "id=\"virtual-offer\""}, {"/rotation.mjs", "pageAtElapsed"}, {"/quantize.mjs", "quantizeRGBA"}, {"/api/workspace", "\"version\":15"}, {"/api/content", "\"available\":false"}} {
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
	if w.Code != 200 || !strings.Contains(w.Body.String(), "A deliberate day") {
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

func TestWoodblockEditorEntryPoint(t *testing.T) {
	store, e := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	content := paperdesk.NewLocalContent(t.TempDir())
	handler := paperdesk.NewContentHandler(webFiles, store, content)
	now := time.Now().UTC().Truncate(time.Second)
	upload := func(at time.Time) {
		w := paperdesk.WeatherSnapshot{Version: 1, Place: "Forecast fixture", Zone: "UTC", IssuedAt: at, Days: []paperdesk.WeatherDay{{Date: at.Format("2006-01-02"), Theme: "snow"}}}
		data, e := json.Marshal(w)
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "/api/weather", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/octet-stream")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != 200 {
			t.Fatalf("upload: %d %s", rr.Code, rr.Body)
		}
	}
	selectWork := func() paperdesk.MuseumSelection {
		req := httptest.NewRequest("GET", "/api/museum?work=daily&collection=woodblock&context=true", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		var selection paperdesk.MuseumSelection
		if rr.Code != 200 {
			t.Fatalf("museum: %d %s", rr.Code, rr.Body)
		}
		if e := json.Unmarshal(rr.Body.Bytes(), &selection); e != nil {
			t.Fatal(e)
		}
		return selection
	}
	render := func(s paperdesk.Scene, theme *paperdesk.Theme) []byte {
		data, e := json.Marshal(map[string]any{"scene": s, "photoIndex": 0, "theme": theme})
		if e != nil {
			t.Fatal(e)
		}
		req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("render: %d %s", rr.Code, rr.Body)
		}
		return rr.Body.Bytes()
	}
	upload(now)
	result := selectWork()
	if len(result.Catalog) != 22 || result.Selected == nil || result.Selected.ID != "kanbara-snow" || !strings.Contains(result.SelectionReason, "snow") {
		t.Fatalf("unexpected fresh result %+v", result)
	}
	s := paperdesk.DefaultConfig().Scenes[4]
	s.MuseumWork = "daily"
	s.MuseumCollection = "woodblock"
	s.MuseumContext = true
	pinned := s
	pinned.MuseumWork = result.Selected.ID
	if !bytes.Equal(render(s, nil), render(pinned, nil)) {
		t.Fatal("cached forecast and native renderer disagree")
	}
	th := paperdesk.ThemePresets()[0]
	if !bytes.Equal(render(s, &th), render(pinned, &th)) {
		t.Fatal("themed native renderer disagrees")
	}
	upload(now.Add(-24 * time.Hour))
	result = selectWork()
	if result.Selected == nil || !strings.Contains(result.SelectionReason, "daily rotation") {
		t.Fatalf("stale fallback %+v", result)
	}
	pinned.MuseumWork = result.Selected.ID
	if !bytes.Equal(render(s, nil), render(pinned, nil)) {
		t.Fatal("stale metadata and fallback render disagree")
	}
}

func TestDisplayChromeEditorEntryPoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, err := paperdesk.OpenWorkspace(path)
	if err != nil {
		t.Fatal(err)
	}
	h := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	doc := store.Get()
	for i := 0; i < 4; i++ {
		doc.Scenes[i].ShowHeader = i&1 != 0
		doc.Scenes[i].ShowFooter = i&2 != 0
	}
	send := func(method, path string, value any) *httptest.ResponseRecorder {
		var body []byte
		if value != nil {
			body, _ = json.Marshal(value)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if value != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	w := send("PUT", "/api/workspace", doc)
	if w.Code != 200 {
		t.Fatalf("save %d %s", w.Code, w.Body)
	}
	w = send("GET", "/api/workspace", nil)
	var saved paperdesk.Workspace
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &saved) != nil {
		t.Fatal("couldn't read saved workspace")
	}
	for i := 0; i < 4; i++ {
		if saved.Scenes[i].ShowHeader != (i&1 != 0) || saved.Scenes[i].ShowFooter != (i&2 != 0) {
			t.Fatal("toggle not persisted")
		}
	}
	scene := saved.Scenes[0]
	seen := map[string]bool{}
	for mode := 0; mode < 4; mode++ {
		scene.ShowHeader = mode&1 != 0
		scene.ShowFooter = mode&2 != 0
		w = send("POST", "/api/render-content", map[string]any{"scene": scene, "photoIndex": 0})
		text := w.Body.String()
		if w.Code != 200 || strings.Contains(strings.ToLower(text), "paperdesk") || !strings.Contains(text, "NO FORECAST") || seen[text] {
			t.Fatalf("render %d: %d", mode, w.Code)
		}
		seen[text] = true
	}
	w = send("GET", "/", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "id=\"show-header\"") || !strings.Contains(w.Body.String(), "id=\"show-footer\"") || !strings.Contains(w.Body.String(), "PaperDesk") {
		t.Fatal("editor controls/branding missing")
	}
}

func TestSeasonalEditorEntryPoint(t *testing.T) {
	store, e := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	h := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/", nil))
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), "new-seasonal") || strings.Contains(rr.Body.String(), "new-landscape") {
		t.Fatal(rr.Code)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/seasonal?mode=winter", nil))
	var st paperdesk.SeasonalSelection
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &st) != nil || st.Season != "winter" || st.Selected == nil || st.Fallback || !strings.Contains(st.Selected.Rights, "CC0") {
		t.Fatal(rr.Code, rr.Body)
	}
	s := paperdesk.SeasonalArtScene()
	s.SeasonalMode = "winter"
	expected, e := paperdesk.RenderSeasonalArt(s, st.SeasonalState, nil)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(map[string]any{"scene": s, "photoIndex": 0})
	req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rr.Body.Bytes(), expected) {
		t.Fatal("state/output mismatch", rr.Code)
	}
	doc := store.Get()
	doc.Scenes = append(doc.Scenes, s)
	doc.Rotation.PageIDs = append(doc.Rotation.PageIDs, s.ID)
	if _, e = store.Save(doc); e != nil {
		t.Fatal(e)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/seasonal?mode=invalid", nil))
	if rr.Code != 422 {
		t.Fatal("invalid season accepted", rr.Code)
	}
}

func TestNaturalHistoryEditorEntryPoint(t *testing.T) {
	store, e := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	h := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/api/museum?work=ursa-major&collection=natural&context=true", nil))
	var selection paperdesk.MuseumSelection
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &selection) != nil || len(selection.Catalog) != 22 || selection.Selected == nil || selection.Selected.ID != "blaeu-globe" || selection.Selected.Institution != "The Met / Open Access" || selection.Fallback {
		t.Fatal(rr.Code, rr.Body)
	}
	s := paperdesk.DefaultConfig().Scenes[4]
	s.MuseumCollection = "natural"
	s.MuseumWork = selection.Selected.ID
	s.MuseumContext = true
	data, _ := json.Marshal(map[string]any{"scene": s, "photoIndex": 0})
	req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/png" {
		t.Fatal(rr.Code)
	}
	actual, e := paperdesk.RenderMuseum(s, time.Now())
	if e != nil || !bytes.Equal(actual, rr.Body.Bytes()) {
		t.Fatal("native renderer mismatch", e)
	}
	doc := store.Get()
	doc.Scenes[4] = s
	if _, e = store.Save(doc); e != nil {
		t.Fatal(e)
	}
}

func TestGalleryDesignerEntryPoint(t *testing.T) {
	store, e := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	h := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, route := range []struct{ path, want string }{{"/", "id=\"week-open\""}, {"/", "id=\"art-frame-enabled\""}, {"/gallery-design.mjs", "weekMinutes"}} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", route.path, nil))
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), route.want) {
			t.Fatal(route, rr.Code)
		}
	}
	doc := store.Get()
	raw, _ := json.Marshal(paperdesk.WeekPreviewRequest{Rotation: doc.Rotation, StartDate: "2026-12-07", Zone: "UTC", AnchorPage: doc.Rotation.PageIDs[0], Minutes: []int{480, 720, 1200}})
	req := httptest.NewRequest("POST", "/api/week-preview", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	var plan paperdesk.WeekPlan
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &plan) != nil || len(plan.Days) != 7 || len(plan.Days[0].Slots) != 3 {
		t.Fatal(rr.Code, rr.Body)
	}
	sc := paperdesk.DefaultConfig().Scenes[4]
	sc.MuseumWork = "red-fuji"
	sc.MuseumCaption = false
	sc.MuseumContext = false
	sc.ArtFrame = paperdesk.DefaultArtFrame()
	sc.ArtFrame.Mat = 20
	raw, _ = json.Marshal(map[string]any{"scene": sc, "photoIndex": 0})
	req = httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/png" {
		t.Fatal(rr.Code, rr.Header())
	}
}

func TestFullscreenStudioEntryPoint(t *testing.T) {
	store, e := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	h := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, check := range []struct{ path, fragment, kind string }{
		{"/", `aria-controls="panel-appearance"`, "text/html"},
		{"/", `aria-controls="panel-content"`, "text/html"},
		{"/", `aria-controls="panel-schedule"`, "text/html"},
		{"/", `<dialog id="focus-preview"`, "text/html"},
		{"/studio.css", `aspect-ratio:5 / 3`, "text/css"},
		{"/studio-navigation.mjs", `export function tabForKey`, "javascript"},
		{"/theme-cycle.mjs", `export function cycleDefault`, "javascript"},
		{"/", `id="theme-cycle-enabled"`, "text/html"},
	} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", check.path, nil))
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), check.fragment) || !strings.Contains(rr.Header().Get("Content-Type"), check.kind) {
			t.Fatal(check, rr.Code, rr.Header())
		}
	}
	// The layout change must not alter the native frame or workspace version.
	s := paperdesk.SeasonalArtScene()
	s.SeasonalMode = "winter"
	raw, _ := json.Marshal(map[string]any{"scene": s, "photoIndex": 0})
	req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || rr.Header().Get("Content-Type") != "image/png" || !bytes.HasPrefix(rr.Body.Bytes(), []byte{137, 80, 78, 71}) {
		t.Fatal(rr.Code, rr.Header())
	}
	doc := store.Get()
	doc.Scenes = append(doc.Scenes, s)
	doc.Rotation.PageIDs = append(doc.Rotation.PageIDs, s.ID)
	raw, _ = json.Marshal(doc)
	req = httptest.NewRequest("PUT", "/api/workspace", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || store.Get().Version != paperdesk.WorkspaceVersion || store.Get().Scenes[len(doc.Scenes)-1].ID != s.ID {
		t.Fatal(rr.Code)
	}
}

func TestLocalSetupDiagnostics(t *testing.T) {
	dir := t.TempDir()
	workspace := filepath.Join(dir, "private-workspace.json")
	_, _, err := openLocalSetup("", dir)
	if err == nil || !strings.Contains(err.Error(), "-workspace") {
		t.Fatal("missing workspace not diagnosed")
	}
	_, _, err = openLocalSetup(workspace, "")
	if err == nil || !strings.Contains(err.Error(), "-data") {
		t.Fatal("missing data not diagnosed")
	}
	if store, content, err := openLocalSetup(workspace, dir); err != nil || store == nil || content == nil {
		t.Fatal("fresh setup failed", err)
	}
	secret := "SYNTHETIC-PRIVATE-INPUT"
	invalid := []byte(secret)
	if err := os.WriteFile(workspace, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err = openLocalSetup(workspace, dir)
	if err == nil || !strings.Contains(err.Error(), "back it up") || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), dir) {
		t.Fatal("workspace diagnostic not safe")
	}
	if b, err := os.ReadFile(workspace); err != nil || !bytes.Equal(b, invalid) {
		t.Fatal("invalid workspace modified")
	}
	if err := os.Remove(workspace); err != nil {
		t.Fatal(err)
	}
	profile := filepath.Join(dir, "office-location.json")
	if err := os.WriteFile(profile, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err = openLocalSetup(workspace, dir)
	if err == nil || !strings.Contains(err.Error(), "back up") || strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), dir) {
		t.Fatal("profile diagnostic not safe")
	}
	if b, err := os.ReadFile(profile); err != nil || !bytes.Equal(b, invalid) {
		t.Fatal("invalid profile modified")
	}
}

func TestModernSceneDefaultsRenderThroughHost(t *testing.T) {
	raw, err := os.ReadFile("frontend/tests/scene-defaults.json")
	if err != nil {
		t.Fatal(err)
	}
	var scenes []paperdesk.Scene
	if err = json.Unmarshal(raw, &scenes); err != nil || len(scenes) != 9 {
		t.Fatalf("scene fixture: %v", err)
	}
	store, err := paperdesk.OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	handler := paperdesk.NewContentHandler(webFiles, store, paperdesk.NewLocalContent(t.TempDir()))
	for _, scene := range scenes {
		t.Run(scene.Kind, func(t *testing.T) {
			if e := paperdesk.ValidateScene(scene); e != nil {
				t.Fatal(e)
			}
			payload, e := json.Marshal(map[string]any{"scene": scene, "photoIndex": 0})
			if e != nil {
				t.Fatal(e)
			}
			req := httptest.NewRequest("POST", "/api/render-content", bytes.NewReader(payload))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != 200 {
				t.Fatalf("native render status %d", w.Code)
			}
			if w.Header().Get("Content-Type") == "image/png" {
				frame, e := paperdesk.PackFramePNG(w.Body.Bytes())
				if e != nil || paperdesk.ValidateFrame(frame) != nil {
					t.Fatal("native PNG invalid", e)
				}
			} else if !strings.Contains(w.Header().Get("Content-Type"), "image/svg+xml") || !strings.Contains(w.Body.String(), `width="800"`) || !strings.Contains(w.Body.String(), `height="480"`) {
				t.Fatal("native SVG contract missing")
			}
		})
	}
	if store.Get().Revision != 0 {
		t.Fatal("render mutated saved workspace")
	}
}

// The owner-approved application icon is also available from the classic root
// without altering its controls or renderer.
func TestClassicIconAssets(t *testing.T) {
	h := paperdesk.NewHandler(webFiles)
	page := httptest.NewRecorder()
	h.ServeHTTP(page, httptest.NewRequest("GET", "/", nil))
	// Header serves the exact rectangular transparent source, not a
	// cropped/recolored derivative. Favicons remain square platform assets.
	logo := httptest.NewRecorder()
	h.ServeHTTP(logo, httptest.NewRequest("GET", "/paperdesk-brand.png", nil))
	cfg, err := png.DecodeConfig(bytes.NewReader(logo.Body.Bytes()))
	if logo.Code != 200 || logo.Header().Get("Content-Type") != "image/png" || err != nil || cfg.Width != 2048 || cfg.Height != 1152 ||
		fmt.Sprintf("%x", sha256.Sum256(logo.Body.Bytes())) != "4c58a363885954296d527c9131bef96478a7b22b5b4dfd990a3fe2c2d45f2ca2" ||
		!strings.Contains(page.Body.String(), `src="/paperdesk-brand.png"`) {
		t.Fatal("classic approved header asset invalid", err)
	}
	for _, asset := range []struct{ path, media string }{{"/paperdesk.png", "image/png"}, {"/favicon.ico", "image/x-icon"}} {
		if page.Code != 200 || !strings.Contains(page.Body.String(), `href="`+asset.path+`"`) {
			t.Fatal("classic favicon declaration missing", asset.path)
		}
		for _, method := range []string{"GET", "HEAD"} {
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest(method, asset.path, nil))
			if r.Code != 200 || r.Header().Get("Content-Type") != asset.media || r.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("classic icon unavailable", asset.path, r.Code)
			}
			if method == "GET" && asset.media == "image/png" {
				cfg, err := png.DecodeConfig(bytes.NewReader(r.Body.Bytes()))
				if err != nil || cfg.Width != 192 || cfg.Height != 192 {
					t.Fatal("owner-approved classic icon invalid", err)
				}
			}
		}
	}
}
