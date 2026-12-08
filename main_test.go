package main

import (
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
	for _, route := range []struct{ path, fragment string }{{"/", "id=\"save-workspace\""}, {"/", "id=\"weather-import\""}, {"/", "id=\"office-save\""}, {"/", "id=\"sky-settings-save\""}, {"/", "id=\"theme-studio\""}, {"/api/themes", "\"id\":\"midnight\""}, {"/theme-studio.mjs", "contrastRatio"}, {"/sky-status.mjs", "skyFrameKey"}, {"/api/sky/settings", "\"contactSaved\":false"}, {"/api/office", "\"weatherProvider\":\"manual\""}, {"/", "id=\"sky-apply\""}, {"/", "id=\"museum-caption\""}, {"/daily-frame.mjs", "dailyFrameKey"}, {"/weather-status.mjs", "weatherFrameKey"}, {"/app.js", "/api/workspace"}, {"/virtual-device.mjs", "VirtualDevice"}, {"/", "id=\"virtual-offer\""}, {"/rotation.mjs", "pageAtElapsed"}, {"/quantize.mjs", "quantizeRGBA"}, {"/api/workspace", "\"version\":5"}, {"/api/content", "\"available\":false"}} {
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
