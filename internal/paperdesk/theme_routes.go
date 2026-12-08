package paperdesk

import "net/http"

func themeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/themes", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, ThemePresets()) })
	mux.HandleFunc("POST /api/theme-preview", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Theme  Theme  `json:"theme"`
			Sample string `json:"sample"`
		}
		if e := decodeJSON(w, r, &req); e != nil {
			writeError(w, 400, e.Error())
			return
		}
		data, kind, e := ThemePreview(req.Theme, req.Sample)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /api/theme-import", func(w http.ResponseWriter, r *http.Request) {
		b, e := readUpload(w, r, MaxThemeBytes)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		theme, e := DecodeThemeFile(b)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, theme)
	})
}
