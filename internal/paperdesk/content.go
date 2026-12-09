package paperdesk

import (
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"time"
)

type LocalContent struct {
	Photos   *PhotoLibrary
	Calendar *CalendarStore
	Weather  *WeatherStore
	Office   *OfficeStore
	Sky      *SkyStore
	now      func() time.Time
}

func NewLocalContent(root string) *LocalContent {
	office := NewOfficeStore(root)
	sky := NewSkyStore(root)
	office.onChange = sky.LocationChanged
	return &LocalContent{NewPhotoLibrary(filepath.Join(root, "photos")), NewCalendarStore(filepath.Join(root, "calendar.json")), NewWeatherStore(filepath.Join(root, "weather.json")), office, sky, time.Now}
}
func (c *LocalContent) Render(scene Scene, photoIndex int) ([]byte, string, error) {
	if err := ValidateScene(scene); err != nil {
		return nil, "", err
	}
	if len(scene.PhotoIDs) > 0 {
		if photoIndex < 0 || photoIndex >= len(scene.PhotoIDs) {
			return nil, "", errors.New("photo index out of range")
		}
		if scene.ArtFrame != nil || scene.ShowHeader || scene.ShowFooter {
			png, e := mattedPhoto(c.Photos, scene, photoIndex, nil)
			return png, "image/png", e
		}
		png, err := c.Photos.Render(scene.PhotoIDs[photoIndex], scene.PhotoFit, scene.PhotoDither)
		return png, "image/png", err
	}
	if photoIndex != 0 {
		return nil, "", errors.New("photo index requires selected photos")
	}
	if scene.Kind == "seasonal" {
		b, e := RenderSeasonalArt(scene, c.seasonalState(c.now(), scene.SeasonalMode), nil)
		return b, "image/png", e
	}
	if scene.Kind == "custom" {
		d := CustomData{Now: c.now()}
		for _, w := range scene.Composition {
			if w.Kind == "weather" && d.Forecast == nil {
				d.Forecast, d.Weather, _ = c.WeatherState(d.Now)
			}
			if w.Kind == "calendar" && d.Agenda == nil {
				if a, e := c.Calendar.Agenda("", d.Now); e == nil {
					d.Agenda = &a
				}
			}
		}
		svg, e := RenderCustom(scene, d)
		return []byte(svg), "image/svg+xml; charset=utf-8", e
	}
	if scene.Kind == "museum" {
		png, e := c.renderMuseum(scene, nil)
		return png, "image/png", e
	}
	if scene.Kind == "astronomy" && scene.SkyView == "tonight" {
		p, e := c.Office.Profile()
		if e != nil {
			return nil, "", e
		}
		q, snap, st := c.Sky.State(p, c.now())
		svg, e := RenderTonightSky(scene, q, snap, st)
		return []byte(svg), "image/svg+xml; charset=utf-8", e
	}
	if scene.Kind == "astronomy" {
		city := ""
		if scene.SkyLatitude == nil && scene.SkyLongitude == nil && scene.SkyZone == "" {
			p, e := c.Office.Profile()
			if e != nil {
				return nil, "", e
			}
			if p.Configured {
				scene.SkyLatitude = &p.Latitude
				scene.SkyLongitude = &p.Longitude
				scene.SkyZone = p.Zone
				city = p.City
			}
		}
		svg, e := renderAstronomy(scene, c.now(), city)
		return []byte(svg), "image/svg+xml; charset=utf-8", e
	}
	if scene.Kind == "generative" {
		svg, e := RenderGenerative(scene, c.now())
		return []byte(svg), "image/svg+xml; charset=utf-8", e
	}
	if scene.Kind == "weather" {
		now := c.now()
		w, status, e := c.WeatherState(now)
		if e != nil {
			return nil, "", e
		}
		svg, e := renderWeather(scene, w, now, status)
		return []byte(svg), "image/svg+xml; charset=utf-8", e
	}
	var view *AgendaView
	if scene.UseCalendar {
		agenda, err := c.Calendar.Agenda(scene.CalendarDate, c.now())
		if err != nil {
			return nil, "", err
		}
		view = &agenda
	}
	svg, err := RenderSVGWithAgenda(scene, view)
	return []byte(svg), "image/svg+xml; charset=utf-8", err
}
func (c *LocalContent) WeatherState(now time.Time) (*WeatherSnapshot, WeatherStatus, error) {
	if _, e := c.Office.Profile(); e != nil {
		return nil, WeatherStatus{}, e
	}
	if w, status, active := c.Office.State(now); active {
		return w, status, nil
	}
	w, e := c.Weather.Snapshot()
	status := WeatherStatus{Empty: true, Provider: "manual"}
	if w != nil {
		status = w.Status(now)
		status.Provider = "manual"
	}
	return w, status, e
}
func (c *LocalContent) routes(mux *http.ServeMux, store *WorkspaceStore) {
	c.adaptiveRoute(mux)
	c.museumRoute(mux)
	c.seasonalRoute(mux)
	c.themeCycleRoute(mux)
	c.weekPreviewRoute(mux)
	mux.HandleFunc("GET /api/content", func(w http.ResponseWriter, _ *http.Request) {
		photos, e := c.Photos.List()
		if e != nil {
			writeError(w, 500, e.Error())
			return
		}
		calendar, e := c.Calendar.Status(c.now())
		if e != nil {
			writeError(w, 500, e.Error())
			return
		}
		_, weather, e := c.WeatherState(c.now())
		if e != nil {
			writeError(w, 500, "forecast unavailable")
			return
		}
		profile, e := c.Office.Profile()
		if e != nil {
			writeError(w, 500, "office profile unavailable")
			return
		}
		settings, e := c.Sky.Settings()
		if e != nil {
			writeError(w, 500, "sky settings unavailable")
			return
		}
		_, _, skyStatus := c.Sky.State(profile, c.now())
		writeJSON(w, 200, struct {
			Photos      []PhotoInfo     `json:"photos"`
			Calendar    CalendarStatus  `json:"calendar"`
			Weather     WeatherStatus   `json:"weather"`
			Office      OfficeProfile   `json:"office"`
			SkySettings SkySettingsView `json:"skySettings"`
			SkyStatus   SkyStatus       `json:"skyStatus"`
		}{photos, calendar, weather, profile, settings.View(), skyStatus})
	})
	mux.HandleFunc("GET /api/sky/settings", func(w http.ResponseWriter, _ *http.Request) {
		settings, e := c.Sky.Settings()
		if e != nil {
			writeError(w, 500, "sky settings unavailable")
			return
		}
		writeJSON(w, 200, settings.View())
	})
	mux.HandleFunc("PUT /api/sky/settings", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Version      int    `json:"version"`
			Enabled      bool   `json:"enabled"`
			Observation  string `json:"observation"`
			Date         string `json:"date"`
			Contact      string `json:"contact"`
			ClearContact bool   `json:"clearContact"`
		}
		if e := decodeJSON(w, r, &req); e != nil {
			writeError(w, 400, "invalid sky settings")
			return
		}
		old, _ := c.Sky.Settings()
		contact := req.Contact
		if contact == "" && !req.ClearContact {
			contact = old.Contact
		}
		settings := SkySettings{req.Version, req.Enabled, req.Observation, req.Date, contact}
		if e := ValidateSkySettings(settings); e != nil {
			writeError(w, 422, e.Error())
			return
		}
		view, e := c.Sky.Set(settings)
		if e != nil {
			writeError(w, 500, "sky settings could not be saved")
			return
		}
		writeJSON(w, 200, view)
	})
	mux.HandleFunc("GET /api/sky/status", func(w http.ResponseWriter, _ *http.Request) {
		profile, e := c.Office.Profile()
		if e != nil {
			writeError(w, 500, "office profile unavailable")
			return
		}
		_, _, st := c.Sky.State(profile, c.now())
		writeJSON(w, 200, st)
	})
	mux.HandleFunc("GET /api/weather/status", func(w http.ResponseWriter, _ *http.Request) {
		_, status, e := c.WeatherState(c.now())
		if e != nil {
			writeError(w, 500, "forecast unavailable")
			return
		}
		writeJSON(w, 200, status)
	})
	mux.HandleFunc("GET /api/office", func(w http.ResponseWriter, _ *http.Request) {
		p, e := c.Office.Profile()
		if e != nil {
			writeError(w, 500, "office profile unavailable")
			return
		}
		writeJSON(w, 200, p)
	})
	mux.HandleFunc("PUT /api/office", func(w http.ResponseWriter, r *http.Request) {
		var p OfficeProfile
		if e := decodeJSON(w, r, &p); e != nil {
			writeError(w, 400, "invalid office profile JSON")
			return
		}
		if e := ValidateOfficeProfile(p); e != nil {
			writeError(w, 422, e.Error())
			return
		}
		saved, e := c.Office.Set(p)
		if e != nil {
			writeError(w, 500, "office profile could not be saved")
			return
		}
		writeJSON(w, 200, saved)
	})
	mux.HandleFunc("POST /api/weather", func(w http.ResponseWriter, r *http.Request) {
		if _, _, active := c.Office.State(c.now()); active {
			writeError(w, 409, "select manual forecast mode in the office location settings first")
			return
		}
		data, e := readUpload(w, r, MaxWeatherBytes)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		status, e := c.Weather.Import(data, c.now())
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		status.Provider = "manual"
		writeJSON(w, 200, status)
	})
	mux.HandleFunc("GET /api/photos/{id}/thumbnail", func(w http.ResponseWriter, r *http.Request) {
		data, e := c.Photos.Thumbnail(r.PathValue("id"))
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /api/photos", func(w http.ResponseWriter, r *http.Request) {
		data, e := readUpload(w, r, MaxPhotoBytes)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		info, e := c.Photos.Import(data)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, info)
	})
	mux.HandleFunc("GET /api/calendar/status", func(w http.ResponseWriter, _ *http.Request) {
		status, e := c.Calendar.Status(c.now())
		if e != nil {
			writeError(w, 500, "calendar status unavailable")
			return
		}
		writeJSON(w, 200, status)
	})
	mux.HandleFunc("POST /api/calendar", func(w http.ResponseWriter, r *http.Request) {
		if c.Calendar.SubscriptionEnabled() {
			writeError(w, http.StatusConflict, ErrLocalSubscriptionActive.Error())
			return
		}
		data, e := readUpload(w, r, MaxICSBytes)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		status, e := c.Calendar.Import(data, r.URL.Query().Get("zone"), c.now())
		if errors.Is(e, ErrLocalSubscriptionActive) {
			writeError(w, http.StatusConflict, e.Error())
			return
		}
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, status)
	})
	mux.HandleFunc("GET /api/agenda", func(w http.ResponseWriter, r *http.Request) {
		view, e := c.Calendar.Agenda(r.URL.Query().Get("date"), c.now())
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, view)
	})
	mux.HandleFunc("POST /api/render-content", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Scene      Scene  `json:"scene"`
			PhotoIndex int    `json:"photoIndex"`
			Theme      *Theme `json:"theme,omitempty"`
		}
		if e := decodeJSON(w, r, &req); e != nil {
			writeError(w, 400, e.Error())
			return
		}
		theme, e := themeForRequest(req.Scene, req.Theme, store, c)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		data, kind, e := c.RenderWithTheme(req.Scene, req.PhotoIndex, theme)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		w.Header().Set("Content-Type", kind)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(200)
		_, _ = w.Write(data)
	})
}
func readUpload(w http.ResponseWriter, r *http.Request, max int) ([]byte, error) {
	switch r.Header.Get("Content-Type") {
	case "application/octet-stream", "image/jpeg", "image/png", "text/calendar":
	default:
		return nil, errors.New("upload a raw local file as application/octet-stream")
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(max))
	return io.ReadAll(r.Body)
}
