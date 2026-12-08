package paperdesk

import (
	"errors"
	"net/http"
	"time"
)

type SeasonalState struct {
	Date       string `json:"date"`
	Season     string `json:"season"`
	Hemisphere string `json:"hemisphere"`
	Reason     string `json:"reason"`
}

var seasonalGroups = map[string][]string{
	"winter": {"hira-snow", "zojoji-snow", "kanbara-snow"},
	"spring": {"arashiyama-blossoms", "yoshino-blossoms"},
	"summer": {"wheat-field", "harvesters"},
	"autumn": {"cropsey-autumn", "ishiyama-moon"},
	// Unknown or tropical location does not imply a Northern Hemisphere season.
	"unknown": {"arashiyama-blossoms", "wheat-field", "ishiyama-moon", "hira-snow"},
}

func validSeasonalMode(mode string) bool {
	return mode == "" || mode == "auto" || mode == "winter" || mode == "spring" || mode == "summer" || mode == "autumn"
}
func SeasonalArtScene() Scene {
	return Scene{ID: "seasonal", Kind: "seasonal", Title: "Seasonal Art", Accent: blue, Widgets: []string{"seasonal"}, SeasonalMode: "auto", ArtFrame: DefaultArtFrame()}
}
func ResolveSeasonal(now time.Time, p OfficeProfile, mode string) SeasonalState {
	st := SeasonalState{Date: now.UTC().Format("2006-01-02"), Season: "unknown", Hemisphere: "unknown", Reason: "No saved location; mixed-season rotation (UTC)"}
	if p.Configured && ValidateOfficeProfile(p) == nil {
		loc, _ := calendarZone(p.Zone)
		local := now.In(loc)
		st.Date = local.Format("2006-01-02")
		if p.Latitude > -10 && p.Latitude < 10 {
			st.Hemisphere = "tropical"
			st.Reason = "Tropical latitude; mixed-season rotation"
		} else {
			month := int(local.Month())
			st.Hemisphere = "north"
			if p.Latitude < 0 {
				st.Hemisphere = "south"
				month = (month+5)%12 + 1
			}
			switch month {
			case 12, 1, 2:
				st.Season = "winter"
			case 3, 4, 5:
				st.Season = "spring"
			case 6, 7, 8:
				st.Season = "summer"
			default:
				st.Season = "autumn"
			}
			st.Reason = "Local meteorological season"
		}
	}
	if validSeasonalMode(mode) && mode != "" && mode != "auto" {
		st.Season = mode
		st.Reason = "Season manually selected"
	}
	return st
}
func seasonalCandidates(st SeasonalState) ([]MuseumWork, error) {
	ids, ok := seasonalGroups[st.Season]
	date, e := time.Parse("2006-01-02", st.Date)
	if !ok || e != nil || date.Year() < 1970 || date.Year() > 2100 {
		return nil, errors.New("invalid seasonal art state")
	}
	index := int(date.Unix()/86400) % len(ids)
	group := make([]MuseumWork, 0, len(ids))
	for i := 0; i < len(ids); i++ {
		id := ids[(index+i)%len(ids)]
		work, e := museumWorkFor(id, date)
		if e != nil {
			return nil, e
		}
		group = append(group, work)
	}
	return group, nil
}
func RenderSeasonalArt(s Scene, st SeasonalState, t *Theme) ([]byte, error) {
	if e := ValidateScene(s); e != nil {
		return nil, e
	}
	if s.Kind != "seasonal" {
		return nil, errors.New("seasonal scene required")
	}
	works, e := seasonalCandidates(st)
	if e != nil {
		return nil, e
	}
	if t != nil {
		if e := ValidateTheme(*t); e != nil {
			return nil, e
		}
		n := normalizedTheme(*t)
		t = &n
	}
	// Use the exact existing museum compositor. An implicit frame uses the
	// full available area, while preserving the entire painting or print.
	if s.ArtFrame == nil {
		s.ArtFrame = DefaultArtFrame()
	}
	return renderMuseumResolved(s, works, t)
}

type SeasonalSelection struct {
	SeasonalState
	Selected *MuseumInfo `json:"selected,omitempty"`
	Fallback bool        `json:"fallback"`
}

func (c *LocalContent) seasonalState(now time.Time, mode string) SeasonalState {
	p, e := c.Office.Profile()
	if e != nil {
		p = OfficeProfile{}
	}
	return ResolveSeasonal(now, p, mode)
}
func (c *LocalContent) seasonalRoute(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/seasonal", func(w http.ResponseWriter, r *http.Request) {
		mode := r.URL.Query().Get("mode")
		if !validSeasonalMode(mode) {
			writeError(w, 422, "unknown seasonal mode")
			return
		}
		st := c.seasonalState(c.now(), mode)
		candidates, e := seasonalCandidates(st)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		selection, e := museumSelectionResolved(candidates, st.Reason, r.URL.Query().Get("caption") == "true", false)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, SeasonalSelection{st, selection.Selected, selection.Fallback})
	})
}
