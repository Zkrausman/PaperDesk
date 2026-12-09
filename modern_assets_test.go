//go:build modernui

package main

import (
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
	if r := request("/"); r.Code != 200 || r.Body.String() != "classic" {
		t.Fatal("classic editor no longer accessible")
	}
}
