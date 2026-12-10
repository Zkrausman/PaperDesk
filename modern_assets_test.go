//go:build modernui

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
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
	if !strings.Contains(page.Header().Get("Content-Security-Policy"), "nonce-") || !strings.Contains(page.Header().Get("Content-Security-Policy"), "font-src 'self'") {
		t.Fatal("missing Emotion style nonce")
	}
	assetPattern := regexp.MustCompile(`(?:src|href)="(/studio-next/assets/[^"]+)"`)
	assets := assetPattern.FindAllStringSubmatch(page.Body.String(), -1)
	foundJS, foundCSS := false, false
	fontPattern := regexp.MustCompile(`/studio-next/assets/[A-Za-z0-9._-]+\.woff2`)
	fontURLs := map[string]bool{}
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
			for _, fontURL := range fontPattern.FindAllString(r.Body.String(), -1) {
				fontURLs[fontURL] = true
			}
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
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if manifest.Code != 200 || json.Unmarshal(manifest.Body.Bytes(), &m) != nil || m.Scope != "/studio-next/" || m.StartURL != "/studio-next/" || m.Display != "standalone" || len(m.Icons) != 2 {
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
	// The actual production CSS must reference the three approved font binaries,
	// not remote fonts. The worker precaches these plus the matching notices.
	fontHashes := map[string]string{
		"inter":          "3100e775e8616cd2611beecfa23a4263d7037586789b43f035236a2e6fbd4c62",
		"space-grotesk":  "0640890476fc1198ab4de571fb658de443c4d85b66466ec09534a8737ab1ce9d",
		"jetbrains-mono": "18be452724bfdc236c074ca94a249a7f41a86752c7d04ab258ce9ed5651f6a7e",
	}
	if len(fontURLs) != len(fontHashes) {
		t.Fatalf("expected three embedded font URLs, got %d", len(fontURLs))
	}
	for name, hash := range fontHashes {
		found := false
		for url := range fontURLs {
			if !strings.HasPrefix(url, "/studio-next/assets/"+name+"-") {
				continue
			}
			r := request(url)
			if r.Code != 200 || r.Header().Get("Content-Type") != "font/woff2" || fmt.Sprintf("%x", sha256.Sum256(r.Body.Bytes())) != hash || !strings.Contains(worker.Body.String(), url) {
				t.Fatalf("font delivery/hash/cache mismatch: %s", name)
			}
			found = true
		}
		if !found {
			t.Fatalf("missing font %s", name)
		}
		noticeURL := "/studio-next/assets/font-licenses/" + name + ".txt"
		n := request(noticeURL)
		if n.Code != 200 || n.Header().Get("Content-Type") != "text/plain; charset=utf-8" || !strings.Contains(n.Body.String(), "SIL Open Font License, Version 1.1") || !strings.Contains(worker.Body.String(), noticeURL) {
			t.Fatalf("font notice unavailable: %s", name)
		}
	}
	// Exact owner-approved rectangular brand image is served and precached.
	logo := request("/studio-next/icons/brand.png")
	cfg, err := png.DecodeConfig(bytes.NewReader(logo.Body.Bytes()))
	if logo.Code != 200 || logo.Header().Get("Content-Type") != "image/png" || err != nil || cfg.Width != 2048 || cfg.Height != 1152 ||
		fmt.Sprintf("%x", sha256.Sum256(logo.Body.Bytes())) != "4c58a363885954296d527c9131bef96478a7b22b5b4dfd990a3fe2c2d45f2ca2" ||
		!strings.Contains(worker.Body.String(), "/studio-next/icons/brand.png") {
		t.Fatal("approved modern brand asset invalid", err)
	}
	// Actual production favicon declarations and the static-only precache.
	for _, tc := range []struct {
		path, media string
		size        int
	}{
		{"/studio-next/icons/icon-192.png", "image/png", 192},
		{"/studio-next/icons/favicon.ico", "image/x-icon", 0},
		{"/studio-next/icons/touch-180.png", "image/png", 180},
		{"/studio-next/icons/icon-256.png", "image/png", 256},
	} {
		r := request(tc.path)
		if r.Code != 200 || r.Header().Get("Content-Type") != tc.media || !strings.Contains(worker.Body.String(), tc.path) {
			t.Fatalf("icon delivery/cache mismatch: %s", tc.path)
		}
		if tc.size > 0 {
			cfg, e := png.DecodeConfig(bytes.NewReader(r.Body.Bytes()))
			if e != nil || cfg.Width != tc.size || cfg.Height != tc.size {
				t.Fatalf("wrong icon size %s", tc.path)
			}
		}
		if tc.size != 256 && !strings.Contains(page.Body.String(), tc.path) {
			t.Fatalf("icon link missing: %s", tc.path)
		}
		if tc.media == "image/x-icon" {
			data := r.Body.Bytes()
			if len(data) < 6 || binary.LittleEndian.Uint16(data[2:4]) != 1 || binary.LittleEndian.Uint16(data[4:6]) != 6 {
				t.Fatal("multi-resolution ICO invalid")
			}
		}
	}
	for _, icon := range m.Icons {
		r := request(icon.Src)
		cfg, e := png.DecodeConfig(bytes.NewReader(r.Body.Bytes()))
		if e != nil || r.Code != 200 || cfg.Width != cfg.Height || (cfg.Width != 192 && cfg.Width != 512) || icon.Purpose != "any" || !strings.Contains(worker.Body.String(), icon.Src) {
			t.Fatal("production icon invalid", e)
		}
	}
	for _, old := range []string{"/studio-next/icons/paperdesk.svg", "/studio-next/icons/maskable-512.png"} {
		if request(old).Code != 404 || strings.Contains(worker.Body.String(), old) || strings.Contains(page.Body.String(), old) {
			t.Fatal("retired icon still served, linked or cached", old)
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
