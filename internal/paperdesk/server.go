package paperdesk

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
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
	mux.Handle("/", http.FileServer(http.FS(web)))
	return securityHeaders(mux)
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
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := DefaultConfig()
	found := false
	for _, scene := range append(cfg.Scenes, LegacyConfig().Scenes...) {
		if req.SceneID == scene.ID {
			found = true
			break
		}
	}
	if req.Scene != nil {
		found = req.Scene.ID == req.SceneID
		if found {
			theme, e := themeForRequest(*req.Scene, req.Theme, store, content)
			if e != nil {
				writeError(w, 422, e.Error())
				return
			}
			if content != nil {
				_, _, err := content.RenderWithTheme(*req.Scene, req.PhotoIndex, theme)
				found = err == nil
			} else {
				if req.Scene.Kind == "seasonal" {
					_, err := RenderSeasonalArt(*req.Scene, ResolveSeasonal(time.Now(), OfficeProfile{}, req.Scene.SeasonalMode), theme)
					found = err == nil
				} else if req.Scene.Kind == "museum" {
					_, err := renderMuseum(*req.Scene, time.Now(), theme)
					found = err == nil
				} else {
					scene := *req.Scene
					scene.themeActive = theme != nil
					scene.ArtFrame = themedArtFrame(scene.ArtFrame, theme)
					svg, err := RenderSVG(scene)
					if err == nil && theme != nil {
						_, err = themeSVG([]byte(svg), scene, *theme)
					}
					found = err == nil
				}
			}
		}
	}
	if !found {
		writeError(w, http.StatusUnprocessableEntity, "invalid page for setup simulation")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Steps                  []string `json:"steps"`
		PhysicalFlashAttempted bool     `json:"physicalFlashAttempted"`
	}{
		Steps: []string{
			"Local E1002 profile selected: 800 × 480, six-color palette.",
			"Scene validated; the local renderer supports a downloadable preview frame.",
			"Frame contract: export an exact 800 × 480 PNG, then pack it with the local pack-frame command. Device policy uses full refreshes only.",
			"Physical flashing skipped: no device or USB connection is present in this simulator.",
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
