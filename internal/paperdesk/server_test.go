package paperdesk

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func testHandler() http.Handler {
	web := fstest.MapFS{
		"web/index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>PaperDesk test</title>")},
	}
	return NewHandler(fs.FS(web))
}

func postJSON(handler http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, req)
	return result
}

func TestRenderAPIProducesExactSizeSafeSVG(t *testing.T) {
	handler := testHandler()
	scene := LegacyConfig().Scenes[0]
	encoded, err := json.Marshal(scene)
	if err != nil {
		t.Fatal(err)
	}
	response := postJSON(handler, "/api/render", encoded)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/svg+xml") {
		t.Fatalf("Content-Type = %q", got)
	}
	var svg struct {
		XMLName xml.Name `xml:"svg"`
		Width   string   `xml:"width,attr"`
		Height  string   `xml:"height,attr"`
	}
	if err := xml.Unmarshal(response.Body.Bytes(), &svg); err != nil {
		t.Fatalf("render is not valid XML: %v", err)
	}
	if svg.Width != "800" || svg.Height != "480" {
		t.Fatalf("frame dimensions = %sx%s", svg.Width, svg.Height)
	}
	if strings.Contains(response.Body.String(), "%!") {
		t.Fatal("frame contains a formatting error")
	}
	if !strings.Contains(response.Body.String(), "CALENDAR · SAMPLE") || !strings.Contains(response.Body.String(), "TODAY'S AGENDA") {
		t.Fatal("agenda frame omitted its synthetic calendar or agenda")
	}
}

func TestEverySampleFrameUsesOnlyTheSixPaletteInks(t *testing.T) {
	allowed := make(map[string]bool)
	for _, ink := range Palette() {
		allowed[strings.ToUpper(ink.Hex)] = true
	}
	colorLiteral := regexp.MustCompile(`(?i)#[0-9a-f]{6}`)
	for _, scene := range append(LegacyConfig().Scenes, DefaultConfig().Scenes...) {
		t.Run(scene.ID, func(t *testing.T) {
			if scene.Kind == "museum" {
				t.Skip("museum is tested through the PNG renderer")
			}
			svg, err := RenderSVG(scene)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(svg, "%!") {
				t.Fatal("frame contains a formatting error")
			}
			again, err := RenderSVG(scene)
			if err != nil || again != svg {
				t.Fatal("same scene did not render deterministically")
			}
			var root struct {
				Width  string `xml:"width,attr"`
				Height string `xml:"height,attr"`
			}
			if err := xml.Unmarshal([]byte(svg), &root); err != nil {
				t.Fatalf("invalid SVG: %v", err)
			}
			if root.Width != "800" || root.Height != "480" {
				t.Fatalf("dimensions = %sx%s", root.Width, root.Height)
			}
			for _, hex := range colorLiteral.FindAllString(svg, -1) {
				if !allowed[strings.ToUpper(hex)] {
					t.Errorf("frame uses non-palette ink %s", hex)
				}
			}
		})
	}
}

func TestConfigRouteReportsLocalPreviewOnly(t *testing.T) {
	handler := testHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/config", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	var cfg Config
	if err := json.Unmarshal(response.Body.Bytes(), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Device.Width != 800 || cfg.Device.Height != 480 || cfg.Device.PartialRefreshSupported || cfg.Device.PhysicalDeviceConnected {
		t.Fatalf("device preview profile = %#v", cfg.Device)
	}
	if cfg.Rotation.IntervalMinutes != 60 || cfg.Rotation.PhysicalUpdatesEnabled || strings.Contains(cfg.Rotation.Advancement, "clock timer") {
		t.Fatalf("rotation model = %#v", cfg.Rotation)
	}
}

func TestRenderAPIRejectsBadAndOversizedInput(t *testing.T) {
	handler := testHandler()
	for _, body := range [][]byte{
		[]byte(`{"id":"agenda","kind":"agenda","title":"x","accent":"#D85045","widgets":["agenda"],"extra":"no"}`),
		[]byte(`{"id":"agenda"`),
		bytes.Repeat([]byte(" "), maxJSONBody+1),
	} {
		response := postJSON(handler, "/api/render", body)
		if response.Code != http.StatusBadRequest {
			t.Errorf("bad input status = %d, want 400; body=%s", response.Code, response.Body.String())
		}
	}
	badScene := LegacyConfig().Scenes[0]
	badScene.Accent = "#ABCDEF"
	encoded, _ := json.Marshal(badScene)
	response := postJSON(handler, "/api/render", encoded)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid scene status = %d, want 422", response.Code)
	}
}

func TestRenderAPIRequiresJSONAndEscapesPageTitle(t *testing.T) {
	handler := testHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/render", strings.NewReader("{}"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("missing content type status = %d", response.Code)
	}

	scene := LegacyConfig().Scenes[0]
	scene.Title = `<svg onload="alert(1)">`
	encoded, _ := json.Marshal(scene)
	response = postJSON(handler, "/api/render", encoded)
	if response.Code != http.StatusOK {
		t.Fatalf("escaped title status = %d", response.Code)
	}
	if strings.Contains(response.Body.String(), `<svg onload=`) || !strings.Contains(response.Body.String(), `&lt;svg onload=`) {
		t.Fatal("page title was not escaped in SVG text")
	}
}

func TestSetupSimulatorNeverClaimsPhysicalFlash(t *testing.T) {
	handler := testHandler()
	response := postJSON(handler, "/api/setup-simulation", []byte(`{"sceneId":"agenda"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Steps                  []string `json:"steps"`
		PhysicalFlashAttempted bool     `json:"physicalFlashAttempted"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.PhysicalFlashAttempted || len(result.Steps) != 4 || !strings.Contains(result.Steps[3], "skipped") {
		t.Fatalf("setup simulation misrepresented flashing: %#v", result)
	}
}

func TestFirstRunSetupSimulatorLabelsWorkspaceScheduleAndFeedBoundary(t *testing.T) {
	store, err := OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"web/index.html": &fstest.MapFile{Data: []byte("test")}}
	handler := NewContentHandler(web, store, NewLocalContent(t.TempDir()))
	get := func(path string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		return response
	}
	workspaceResponse := get("/api/workspace")
	var workspace Workspace
	if workspaceResponse.Code != http.StatusOK || json.Unmarshal(workspaceResponse.Body.Bytes(), &workspace) != nil || workspace.Revision != 0 {
		t.Fatalf("fresh workspace state = %d: %s", workspaceResponse.Code, workspaceResponse.Body.String())
	}
	backupResponse := get("/api/workspace/backup")
	var backup Workspace
	if backupResponse.Code != http.StatusOK || json.Unmarshal(backupResponse.Body.Bytes(), &backup) != nil || backup.Revision != 0 {
		t.Fatalf("fresh workspace baseline = %d: %s", backupResponse.Code, backupResponse.Body.String())
	}
	response := postJSON(handler, "/api/setup-simulation", []byte(`{"sceneId":"weather"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("fresh default scene status = %d; body=%s", response.Code, response.Body.String())
	}
	var result struct {
		Steps                  []string `json:"steps"`
		PhysicalFlashAttempted bool     `json:"physicalFlashAttempted"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(result.Steps, " ")
	if !strings.Contains(joined, "saved browser rotation") || !strings.Contains(joined, "not part of the read-only feed") ||
		!strings.Contains(joined, "no live feed or USB") || result.PhysicalFlashAttempted {
		t.Fatalf("fresh setup reported unclear readiness boundaries: %#v", result)
	}
}

func TestLocalStaticPageAndSecurityHeaders(t *testing.T) {
	handler := testHandler()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "PaperDesk test") {
		t.Fatalf("root response status=%d body=%s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "connect-src 'self'") {
		t.Fatal("local-only connect policy missing")
	}
}

func TestSetupReadinessUsesSavedSceneAndNeverClaimsDeviceCheck(t *testing.T) {
	store, err := OpenWorkspace(filepath.Join(t.TempDir(), "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	w := store.Get()
	w.Scenes[0].ID = "custom-setup-scene"
	w.Rotation.PageIDs[0] = w.Scenes[0].ID
	if _, err := store.Save(w); err != nil {
		t.Fatal(err)
	}
	web := fstest.MapFS{"web/index.html": &fstest.MapFile{Data: []byte("test")}}
	h := NewContentHandler(web, store, NewLocalContent(t.TempDir()))
	response := postJSON(h, "/api/setup-simulation", []byte(`{"sceneId":"custom-setup-scene"}`))
	if response.Code != 200 || !strings.Contains(response.Body.String(), "-check") || !strings.Contains(response.Body.String(), "feed or USB") ||
		!strings.Contains(response.Body.String(), `"physicalFlashAttempted":false`) {
		t.Fatalf("saved scene setup status = %d: %s", response.Code, response.Body.String())
	}
	response = postJSON(h, "/api/setup-simulation", []byte(`{"sceneId":"weather"}`))
	if response.Code != 422 {
		t.Fatalf("deleted scene status = %d", response.Code)
	}
	response = postJSON(h, "/api/setup-simulation", []byte(`{"sceneId":"secret-value","scene":{"id":"different-secret","kind":"bad"}}`))
	if response.Code != 422 || strings.Contains(response.Body.String(), "secret") {
		t.Fatalf("invalid scene diagnostic = %d: %s", response.Code, response.Body.String())
	}
	response = postJSON(h, "/api/setup-simulation", []byte(`{"private-token-example":"secret"}`))
	if response.Code != 400 || strings.Contains(response.Body.String(), "private-token-example") {
		t.Fatalf("setup parser echoed supplied fields: %d: %s", response.Code, response.Body.String())
	}
}

func TestEmbeddedStaticMIMEIndependentOfHost(t *testing.T) {
	web := fstest.MapFS{
		"web/index.html":          &fstest.MapFile{Data: []byte("<html></html>")},
		"web/module.mjs":          &fstest.MapFile{Data: []byte("export const fixture = true;")},
		"web/script.js":           &fstest.MapFile{Data: []byte("const fixture = true;")},
		"web/style.css":           &fstest.MapFile{Data: []byte("body {}")},
		"web/paperdesk-brand.png": &fstest.MapFile{Data: []byte("png logo fixture")},
		"web/paperdesk.png":       &fstest.MapFile{Data: []byte("png fixture")},
		"web/favicon.ico":         &fstest.MapFile{Data: []byte("icon fixture")},
	}
	h := NewHandler(web)
	for _, tc := range []struct{ path, media string }{
		{"/module.mjs", "text/javascript; charset=utf-8"},
		{"/script.js", "text/javascript; charset=utf-8"},
		{"/style.css", "text/css; charset=utf-8"},
		{"/paperdesk.png", "image/png"},
		{"/paperdesk-brand.png", "image/png"},
		{"/favicon.ico", "image/x-icon"},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest(method, tc.path, nil))
			if r.Code != 200 || r.Header().Get("Content-Type") != tc.media || r.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("%s %s: %d %s", method, tc.path, r.Code, r.Header().Get("Content-Type"))
			}
		}
	}
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest("GET", "/missing.mjs", nil))
	if r.Code != 404 || strings.Contains(r.Header().Get("Content-Type"), "javascript") {
		t.Fatal("missing asset misrepresented")
	}
}
