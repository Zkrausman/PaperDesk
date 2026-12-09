//go:build modernui

package main

import (
	"bytes"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"paperdesk/internal/paperdesk"
)

// Requires the actual Vite production output, not a fixture or dev server.
func TestModernEmbeddedBundle(t *testing.T) {
	classic := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("classic")) })
	h := paperdesk.WithModernStudio(classic, modernAssetFS())
	request := func(url string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", url, nil))
		return r
	}
	page := request("/studio-next/")
	if page.Code != 200 || !strings.Contains(page.Body.String(), "Next Studio") || strings.Contains(page.Body.String(), "PAPERDESK_STYLE_NONCE") {
		t.Fatal("production shell unavailable", page.Code)
	}
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "nonce-") {
		t.Fatal("missing Emotion style nonce")
	}
	assetPattern := regexp.MustCompile(`(?:src|href)="(/studio-next/assets/[^"]+)"`)
	assets := assetPattern.FindAllStringSubmatch(page.Body.String(), -1)
	foundJS, foundCSS := false, false
	for _, asset := range assets {
		r := request(asset[1])
		if r.Code != 200 || r.Body.Len() == 0 {
			t.Fatalf("asset %s unavailable: %d", asset[1], r.Code)
		}
		if strings.HasSuffix(asset[1], ".js") {
			foundJS = strings.Contains(r.Header().Get("Content-Type"), "javascript")
		}
		if strings.HasSuffix(asset[1], ".css") {
			foundCSS = strings.Contains(r.Header().Get("Content-Type"), "text/css")
		}
	}
	if !foundJS || !foundCSS {
		t.Fatal("production JS/CSS assets absent")
	}
	manifest := request("/studio-next/manifest.webmanifest")
	var m struct {
		Scope    string `json:"scope"`
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
		} `json:"icons"`
	}
	if manifest.Code != 200 || json.Unmarshal(manifest.Body.Bytes(), &m) != nil || m.Scope != "/studio-next/" || m.StartURL != "/studio-next/" || m.Display != "standalone" || len(m.Icons) != 3 {
		t.Fatal("production manifest invalid")
	}
	if !strings.Contains(page.Body.String(), "/studio-next/manifest.webmanifest") {
		t.Fatal("manifest link missing")
	}
	worker := request("/studio-next/sw.js")
	if worker.Code != 200 || strings.Contains(worker.Body.String(), "__PAPERDESK_VERSION__") || strings.Contains(worker.Body.String(), "__PAPERDESK_ASSETS__") || worker.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal("production worker invalid")
	}
	for _, asset := range assets {
		if !strings.Contains(worker.Body.String(), asset[1]) {
			t.Fatalf("worker missing static asset %s", asset[1])
		}
	}
	for _, icon := range m.Icons {
		r := request(icon.Src)
		cfg, e := png.DecodeConfig(bytes.NewReader(r.Body.Bytes()))
		if e != nil || r.Code != 200 || cfg.Width != cfg.Height || (cfg.Width != 192 && cfg.Width != 512) {
			t.Fatal("production icon invalid", e)
		}
	}
	offline := request("/studio-next/offline.html")
	if offline.Code != 200 || !strings.Contains(offline.Body.String(), "No edits are queued") {
		t.Fatal("static offline shell missing")
	}
	if r := request("/"); r.Code != 200 || r.Body.String() != "classic" {
		t.Fatal("classic editor no longer accessible")
	}
}
