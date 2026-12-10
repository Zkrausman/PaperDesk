package paperdesk

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestModernStudioOptionalRouteAndNonce(t *testing.T) {
	classic := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("classic")) })
	request := func(handler http.Handler, method, url string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest(method, url, nil))
		return r
	}
	legacy := WithModernStudio(classic, nil)
	if r := request(legacy, "GET", "/studio-next/"); r.Code != 303 || r.Header().Get("Location") != "/" {
		t.Fatal("missing bundle did not return to classic", r.Code)
	}
	assets := fstest.MapFS{
		"manifest.webmanifest":           {Data: []byte(`{"scope":"/studio-next/"}`)},
		"sw.js":                          {Data: []byte("const staticShell = true;")},
		"offline.html":                   {Data: []byte("<html>Offline</html>")},
		"icons/paperdesk.svg":            {Data: []byte("obsolete icon")},
		"icons/maskable-512.png":         {Data: []byte("obsolete icon")},
		"icons/icon-512.png":             {Data: []byte("png fixture")},
		"icons/favicon.ico":              {Data: []byte("ico fixture")},
		"icons/touch-180.png":            {Data: []byte("png fixture")},
		"icons/icon-256.png":             {Data: []byte("png fixture")},
		"icons/brand.png":                {Data: []byte("png logo fixture")},
		"icons/icon-192.png":             {Data: []byte("fixture")},
		"icons/private.png":              {Data: []byte("not allowed")},
		"index.html":                     {Data: []byte(`<meta name="paperdesk-style-nonce" content="PAPERDESK_STYLE_NONCE"><script type="module" src="/studio-next/assets/index.js"></script>`)},
		"assets/index.js":                {Data: []byte("export const demo = true;")},
		"assets/inter-fixture.woff2":     {Data: []byte("wOF2 fixture")},
		"assets/font-licenses/inter.txt": {Data: []byte("SIL Open Font License")},
		"private.txt":                    {Data: []byte("not an asset")},
	}
	modern := WithModernStudio(classic, assets)
	noncePattern := regexp.MustCompile(`nonce-([A-Za-z0-9+/=]+)`)
	firstNonce := ""
	for i := 0; i < 2; i++ {
		r := request(modern, "GET", "/studio-next/")
		csp := r.Header().Get("Content-Security-Policy")
		matched := noncePattern.FindStringSubmatch(csp)
		if r.Code != 200 || len(matched) != 2 || !strings.Contains(r.Body.String(), matched[1]) || strings.Contains(r.Body.String(), modernStylePlaceholder) || strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "font-src 'self'") || r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("bad modern shell: %d %s", r.Code, csp)
		}
		if i == 0 {
			firstNonce = matched[1]
		} else if matched[1] == firstNonce {
			t.Fatal("nonce reused")
		}
	}
	if r := request(modern, "GET", "/studio-next/assets/index.js"); r.Code != 200 || !strings.Contains(r.Body.String(), "export const") || !strings.Contains(r.Header().Get("Content-Type"), "javascript") {
		t.Fatal("bundle asset unavailable", r.Code)
	}
	for _, tc := range []struct{ url, media string }{
		{"/studio-next/manifest.webmanifest", "application/manifest+json; charset=utf-8"},
		{"/studio-next/sw.js", "text/javascript; charset=utf-8"},
		{"/studio-next/offline.html", "text/html; charset=utf-8"},
		{"/studio-next/icons/icon-192.png", "image/png"},
		{"/studio-next/icons/brand.png", "image/png"},
		{"/studio-next/icons/icon-512.png", "image/png"},
		{"/studio-next/icons/favicon.ico", "image/x-icon"},
		{"/studio-next/icons/touch-180.png", "image/png"},
		{"/studio-next/icons/icon-256.png", "image/png"},
	} {
		r := request(modern, "GET", tc.url)
		if r.Code != 200 || r.Header().Get("Content-Type") != tc.media || r.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("PWA asset %s: %d %s", tc.url, r.Code, r.Header().Get("Content-Type"))
		}
	}
	for _, tc := range []struct{ url, media, cache string }{
		{"/studio-next/assets/inter-fixture.woff2", "font/woff2", "public, max-age=31536000, immutable"},
		{"/studio-next/assets/font-licenses/inter.txt", "text/plain; charset=utf-8", "no-cache"},
	} {
		for _, method := range []string{"GET", "HEAD"} {
			r := request(modern, method, tc.url)
			if r.Code != 200 || r.Header().Get("Content-Type") != tc.media || r.Header().Get("Cache-Control") != tc.cache || r.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatalf("local font/notice %s %s: %d %s", method, tc.url, r.Code, r.Header().Get("Content-Type"))
			}
		}
	}
	for _, old := range []string{"/studio-next/icons/private.png", "/studio-next/icons/paperdesk.svg", "/studio-next/icons/maskable-512.png"} {
		if r := request(modern, "GET", old); r.Code != 404 {
			t.Fatal("unlisted or retired icon served", old)
		}
	}
	if r := request(modern, "GET", "/studio-next/private.txt"); r.Code != 404 {
		t.Fatal("nonasset served")
	}
	if r := request(modern, "POST", "/studio-next/"); r.Code != 405 {
		t.Fatal("unexpected mutation route")
	}
	if r := request(modern, "GET", "/api/workspace"); r.Code != 200 || r.Body.String() != "classic" || strings.Contains(r.Header().Get("Content-Security-Policy"), "nonce-") {
		t.Fatal("classic path changed")
	}
}
