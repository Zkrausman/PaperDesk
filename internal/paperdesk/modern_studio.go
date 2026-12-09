package paperdesk

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const modernStudioPrefix = "/studio-next/"
const modernStylePlaceholder = "PAPERDESK_STYLE_NONCE"

// WithModernStudio leaves the original handler and API unchanged. A modern
// bundle is opt-in, embedded by the modernui build tag; missing bundles
// return to the classic editor rather than exposing source files.
func WithModernStudio(classic http.Handler, bundle fs.FS) http.Handler {
	var html []byte
	if bundle != nil {
		html, _ = fs.ReadFile(bundle, "index.html")
	}
	ready := len(html) > 0 && bytes.Count(html, []byte(modernStylePlaceholder)) == 1
	return securityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != strings.TrimSuffix(modernStudioPrefix, "/") && !strings.HasPrefix(r.URL.Path, modernStudioPrefix) {
			classic.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == strings.TrimSuffix(modernStudioPrefix, "/") {
			http.Redirect(w, r, modernStudioPrefix, http.StatusSeeOther)
			return
		}
		if r.URL.Path == modernStudioPrefix {
			if !ready {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			// Emotion creates style elements at runtime. Grant each HTML
			// response a fresh style nonce; do not loosen script or legacy CSP.
			var raw [24]byte
			if _, err := rand.Read(raw[:]); err != nil {
				http.Error(w, "modern studio unavailable", http.StatusInternalServerError)
				return
			}
			nonce := base64.StdEncoding.EncodeToString(raw[:])
			w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'self' 'nonce-"+nonce+"'; script-src 'self'; font-src 'self'; worker-src 'self'; manifest-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			body := bytes.Replace(html, []byte(modernStylePlaceholder), []byte(nonce), 1)
			http.ServeContent(w, r, "index.html", time.Time{}, bytes.NewReader(body))
			return
		}
		name := strings.TrimPrefix(r.URL.Path, modernStudioPrefix)
		// Only generated immutable assets and the explicitly permitted static
		// PWA shell. No directories, project source, or private paths.
		if !ready || !fs.ValidPath(name) || !modernAssetAllowed(name) {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(bundle, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if strings.HasPrefix(name, "assets/") && !strings.HasPrefix(name, "assets/font-licenses/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if media := embeddedAssetMIME(name); media != "" {
			w.Header().Set("Content-Type", media)
		}
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(data))
	}))
}

func modernAssetAllowed(name string) bool {
	if strings.HasPrefix(name, "assets/") {
		return true
	}
	switch name {
	case "manifest.webmanifest", "sw.js", "offline.html", "offline.css", "icons/icon-192.png", "icons/icon-512.png", "icons/maskable-512.png",
		"icons/paperdesk.svg", "icons/favicon.ico", "icons/touch-180.png", "icons/icon-256.png":
		return true
	default:
		return false
	}
}
