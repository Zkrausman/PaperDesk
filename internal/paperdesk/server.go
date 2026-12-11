package paperdesk

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

const maxJSONBody = 64 << 10

func NewHandler(embedded fs.FS, stores ...*WorkspaceStore) http.Handler {
	return newHandler(embedded, nil, stores...)
}
func NewContentHandler(embedded fs.FS, store *WorkspaceStore, content *LocalContent) http.Handler {
	return newHandler(embedded, content, store)
}
func newHandler(embedded fs.FS, content *LocalContent, stores ...*WorkspaceStore) http.Handler {
	mux := http.NewServeMux()
	var store *WorkspaceStore
	if len(stores) > 0 {
		store = stores[0]
	}
	mux.HandleFunc("GET /api/config", handleConfig)
	mux.HandleFunc("POST /api/render", func(w http.ResponseWriter, r *http.Request) { handleRender(w, r, store, content) })
	themeRoutes(mux)
	mux.HandleFunc("POST /api/setup-simulation", func(w http.ResponseWriter, r *http.Request) { handleSetupSimulation(w, r, content, store) })
	if content != nil {
		content.routes(mux, store)
	}
	if store != nil {
		workspaceRestoreRoutes(mux, store)
		mux.HandleFunc("GET /api/workspace", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, store.Get()) })
		mux.HandleFunc("PUT /api/workspace", func(w http.ResponseWriter, r *http.Request) {
			var doc Workspace
			if err := decodeJSON(w, r, &doc); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			if err := ValidateWorkspace(doc); err != nil {
				writeError(w, http.StatusUnprocessableEntity, err.Error())
				return
			}
			saved, err := store.Save(doc)
			if errors.Is(err, ErrRevisionConflict) {
				writeError(w, http.StatusConflict, err.Error())
				return
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, "workspace could not be saved: "+err.Error())
				return
			}
			writeJSON(w, http.StatusOK, saved)
		})
	}
	web, err := fs.Sub(embedded, "web")
	if err != nil {
		panic(err)
	}
	static := http.FileServer(http.FS(web))
	mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Go's MIME database can depend on the Windows registry. Explicitly
		// identify the shipped modules so nosniff does not block the editor.
		name := strings.TrimPrefix(r.URL.Path, "/")
		if media := embeddedAssetMIME(name); media != "" && fs.ValidPath(name) {
			if info, err := fs.Stat(web, name); err == nil && !info.IsDir() {
				w.Header().Set("Content-Type", media)
			}
		}
		static.ServeHTTP(w, r)
	}))
	return securityHeaders(mux)
}

func embeddedAssetMIME(name string) string {
	switch path.Ext(name) {
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".png":
		return "image/png"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return ""
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'self'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func handleConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, DefaultConfig())
}

func handleRender(w http.ResponseWriter, r *http.Request, store *WorkspaceStore, content *LocalContent) {
	var scene Scene
	if err := decodeJSON(w, r, &scene); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	theme, e := themeForRequest(scene, nil, store, content)
	if e != nil {
		writeError(w, 422, e.Error())
		return
	}
	if scene.Kind == "museum" || scene.Kind == "seasonal" {
		var png []byte
		var err error
		if content != nil {
			png, _, err = content.RenderWithTheme(scene, 0, theme)
		} else if scene.Kind == "seasonal" {
			png, err = RenderSeasonalArt(scene, ResolveSeasonal(time.Now(), OfficeProfile{}, scene.SeasonalMode), theme)
		} else {
			png, err = renderMuseum(scene, time.Now(), theme)
		}
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(png)
		return
	}
	if theme != nil {
		scene.themeActive = true
		scene.ArtFrame = themedArtFrame(scene.ArtFrame, theme)
	}
	svg, err := RenderSVG(scene)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	data := []byte(svg)
	if theme != nil {
		data, err = themeSVG(data, scene, *theme)
		if err != nil {
			writeError(w, 422, err.Error())
			return
		}
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func handleSetupSimulation(w http.ResponseWriter, r *http.Request, content *LocalContent, store *WorkspaceStore) {
	var req struct {
		SceneID    string `json:"sceneId"`
		Scene      *Scene `json:"scene,omitempty"`
		PhotoIndex int    `json:"photoIndex,omitempty"`
		Theme      *Theme `json:"theme,omitempty"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid setup request; select a page and retry")
		return
	}
	scene := req.Scene
	if scene == nil {
		candidates := append(DefaultConfig().Scenes, LegacyConfig().Scenes...)
		if store != nil {
			candidates = store.Get().Scenes
		}
		for _, candidate := range candidates {
			if candidate.ID == req.SceneID {
				scene = &candidate
				break
			}
		}
	}
	if scene == nil || scene.ID != req.SceneID {
		writeError(w, http.StatusUnprocessableEntity, "select an existing page for setup simulation")
		return
	}
	theme, err := themeForRequest(*scene, req.Theme, store, content)
	if err == nil {
		if content != nil {
			_, _, err = content.RenderWithTheme(*scene, req.PhotoIndex, theme)
		} else if req.PhotoIndex != 0 || len(scene.PhotoIDs) != 0 {
			err = errors.New("local photo content is unavailable")
		} else if scene.Kind == "seasonal" {
			_, err = RenderSeasonalArt(*scene, ResolveSeasonal(time.Now(), OfficeProfile{}, scene.SeasonalMode), theme)
		} else if scene.Kind == "museum" {
			_, err = renderMuseum(*scene, time.Now(), theme)
		} else {
			rendered := *scene
			rendered.themeActive = theme != nil
			rendered.ArtFrame = themedArtFrame(rendered.ArtFrame, theme)
			var svg string
			svg, err = RenderSVG(rendered)
			if err == nil && theme != nil {
				_, err = themeSVG([]byte(svg), rendered, *theme)
			}
		}
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "page could not render for setup simulation; review page settings and local imports")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Steps                  []string `json:"steps"`
		PhysicalFlashAttempted bool     `json:"physicalFlashAttempted"`
	}{
		Steps: []string{
			"Local E1002 profile selected: 800 × 480, six-color palette.",
			"Scene validated; the local renderer supports a downloadable preview frame.",
			"Next: download the exact 800 × 480 PNG and pack it with pack-frame. The saved browser rotation is not part of the read-only feed; provide packed frames or a playlist separately. Then run device-feed -check with the chosen frame, address and private token file (required for LAN). Keep credentials outside the editor.",
			"Physical checks skipped: no live feed or USB connection was tested, and no firmware was flashed. Offline input validation cannot confirm LAN reachability or panel behavior.",
		},
		PhysicalFlashAttempted: false,
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return errors.New("content type must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("request must contain one JSON value")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}
