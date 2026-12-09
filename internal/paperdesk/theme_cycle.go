package paperdesk

import (
	"net/http"
	"time"
)

// A nil or disabled schedule preserves the previous workspace default and explicit page
// themes always override the schedule. The choice is only a host preview;
// it does not modify the physical device refresh gate.
type ThemeSchedule struct {
	Enabled    bool   `json:"enabled"`
	DayTheme   string `json:"dayTheme"`
	NightTheme string `json:"nightTheme"`
}
type ThemeCycleState struct {
	Phase   string     `json:"phase"`
	Date    string     `json:"date"`
	Zone    string     `json:"zone"`
	Reason  string     `json:"reason"`
	Sunrise *time.Time `json:"sunrise,omitempty"`
	Sunset  *time.Time `json:"sunset,omitempty"`
}

func themePhase(p OfficeProfile, now time.Time) (string, *time.Location, bool) {
	if !p.Configured || ValidateOfficeProfile(p) != nil {
		return "day", time.UTC, false
	}
	loc, e := calendarZone(p.Zone)
	if e != nil {
		return "day", time.UTC, false
	}
	if solarAbove(now, p.Latitude, p.Longitude) {
		return "day", loc, true
	}
	return "night", loc, true
}
func ResolveThemeCycle(p OfficeProfile, now time.Time) ThemeCycleState {
	phase, loc, ok := themePhase(p, now)
	st := ThemeCycleState{Phase: phase, Date: now.In(loc).Format("2006-01-02"), Zone: loc.String(), Reason: "Location unavailable; day palette fallback"}
	if !ok {
		return st
	}
	crossing := sunDay(now.In(loc), p.Latitude, p.Longitude)
	st.Sunrise = crossing.Rise
	st.Sunset = crossing.Set
	switch crossing.State {
	case "SUN ABOVE HORIZON ALL DAY":
		st.Reason = "Sun above horizon all day; keep day palette"
	case "SUN BELOW HORIZON ALL DAY":
		st.Reason = "Sun below horizon all day; keep night palette"
	case "ONE HORIZON CROSSING":
		st.Reason = "One horizon crossing; use modeled solar elevation"
	default:
		st.Reason = "Local modeled sunrise and sunset"
	}
	return st
}
func ResolveThemeAt(w Workspace, s Scene, p OfficeProfile, now time.Time) (*Theme, error) {
	if s.ThemeID == "" && w.ThemeSchedule != nil && w.ThemeSchedule.Enabled {
		phase, _, _ := themePhase(p, now)
		w.ThemeDefault = w.ThemeSchedule.DayTheme
		if phase == "night" {
			w.ThemeDefault = w.ThemeSchedule.NightTheme
		}
	}
	return ResolveTheme(w, s)
}
func (c *LocalContent) themeCycleRoute(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/theme-cycle", func(w http.ResponseWriter, r *http.Request) {
		p, e := c.Office.Profile()
		if e != nil {
			p = OfficeProfile{}
		}
		writeJSON(w, 200, ResolveThemeCycle(p, c.now()))
	})
}
