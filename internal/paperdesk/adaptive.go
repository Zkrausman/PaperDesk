package paperdesk

import (
	"errors"
	"net/http"
	"time"
)

// Schedules are opt-in and ordered. Days is a Sunday-first 7-bit mask.
// Overnight windows are attributed to the day on which the window starts.
type AdaptiveSchedule struct {
	Zone     string      `json:"zone"`
	Fallback string      `json:"fallback"`
	Rules    []SceneRule `json:"rules"`
}
type SceneRule struct {
	PageID string `json:"pageId"`
	Mode   string `json:"mode"`
	Days   int    `json:"days"`
	Start  int    `json:"start"`
	End    int    `json:"end"`
}
type AdaptiveDecision struct {
	PageID   string `json:"pageId"`
	Reason   string `json:"reason"`
	Rule     int    `json:"rule"`
	Daylight string `json:"daylight"`
}

func validateAdaptive(a *AdaptiveSchedule, ids []string) error {
	if a == nil {
		return nil
	}
	if len(a.Zone) > 80 {
		return errors.New("adaptive timezone too long")
	}
	if a.Zone != "office" {
		if _, e := calendarZone(a.Zone); e != nil {
			return errors.New("adaptive schedule needs office or explicit IANA timezone")
		}
	}
	known := map[string]bool{}
	for _, id := range ids {
		known[id] = true
	}
	if !known[a.Fallback] || len(a.Rules) < 1 || len(a.Rules) > 8 {
		return errors.New("adaptive schedule needs a fallback page and 1–8 rules")
	}
	for _, r := range a.Rules {
		if !known[r.PageID] || r.Days < 1 || r.Days > 127 {
			return errors.New("adaptive rule needs known page and at least one weekday")
		}
		switch r.Mode {
		case "time":
			if r.Start < 0 || r.Start > 1439 || r.End < 0 || r.End > 1439 || r.Start == r.End {
				return errors.New("time rule needs distinct valid start and end minutes")
			}
		case "daylight", "dark":
			if r.Start != 0 || r.End != 0 {
				return errors.New("daylight rule does not take fixed times")
			}
		default:
			return errors.New("unknown adaptive rule mode")
		}
	}
	return nil
}
func SelectAdaptive(a AdaptiveSchedule, ids []string, p OfficeProfile, now time.Time) (AdaptiveDecision, error) {
	selectAt, e := prepareAdaptiveSelector(a, ids, p)
	if e != nil {
		return AdaptiveDecision{}, e
	}
	return selectAt(now), nil
}
func prepareAdaptiveSelector(a AdaptiveSchedule, ids []string, p OfficeProfile) (func(time.Time) AdaptiveDecision, error) {
	if e := validateAdaptive(&a, ids); e != nil {
		return nil, e
	}
	result := AdaptiveDecision{PageID: a.Fallback, Reason: "fallback", Rule: -1, Daylight: "unknown"}
	officeOK := p.Configured && ValidateOfficeProfile(p) == nil
	zone := a.Zone
	if zone == "office" {
		if !officeOK {
			result.Reason = "office-location-required"
			return func(time.Time) AdaptiveDecision { return result }, nil
		}
		zone = p.Zone
	}
	loc, e := calendarZone(zone)
	if e != nil {
		result.Reason = "timezone-unavailable"
		return func(time.Time) AdaptiveDecision { return result }, nil
	}
	return func(now time.Time) AdaptiveDecision { return selectAdaptiveAt(a, p, loc, officeOK, now) }, nil
}
func selectAdaptiveAt(a AdaptiveSchedule, p OfficeProfile, loc *time.Location, officeOK bool, now time.Time) AdaptiveDecision {
	result := AdaptiveDecision{PageID: a.Fallback, Reason: "fallback", Rule: -1, Daylight: "unknown"}
	t := now.In(loc)
	minute := t.Hour()*60 + t.Minute()
	if officeOK {
		if solarAbove(now, p.Latitude, p.Longitude) {
			result.Daylight = "daylight"
		} else {
			result.Daylight = "dark"
		}
	}
	for i, r := range a.Rules {
		weekday := int(t.Weekday())
		matches := false
		switch r.Mode {
		case "time":
			if r.Start < r.End {
				matches = minute >= r.Start && minute < r.End
			} else {
				matches = minute >= r.Start || minute < r.End
				if minute < r.End {
					weekday = (weekday + 6) % 7
				}
			}
		case "daylight", "dark":
			matches = result.Daylight == r.Mode
		}
		if matches && r.Days&(1<<weekday) != 0 {
			return AdaptiveDecision{PageID: r.PageID, Reason: r.Mode, Rule: i, Daylight: result.Daylight}
		}
	}
	if !officeOK {
		for _, r := range a.Rules {
			if r.Mode == "daylight" || r.Mode == "dark" {
				result.Reason = "fallback-no-daylight-location"
				break
			}
		}
	}
	return result
}
func validAdaptivePageID(id string) bool {
	if len(id) < 1 || len(id) > 48 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}
func (c *LocalContent) adaptiveRoute(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/adaptive-preview", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Schedule AdaptiveSchedule `json:"schedule"`
			PageIDs  []string         `json:"pageIds"`
			At       *time.Time       `json:"at,omitempty"`
		}
		if e := decodeJSON(w, r, &req); e != nil {
			writeError(w, 400, e.Error())
			return
		}
		if len(req.PageIDs) < 1 || len(req.PageIDs) > 8 {
			writeError(w, 422, "invalid page list")
			return
		}
		seen := map[string]bool{}
		for _, id := range req.PageIDs {
			if !validAdaptivePageID(id) || seen[id] {
				writeError(w, 422, "invalid or duplicate page ID")
				return
			}
			seen[id] = true
		}
		now := c.now()
		if req.At != nil {
			now = *req.At
			if now.Year() < 1970 || now.Year() > 2100 {
				writeError(w, 422, "preview instant outside 1970–2100")
				return
			}
		}
		p, e := c.Office.Profile()
		if e != nil {
			p = OfficeProfile{}
		}
		selected, e := SelectAdaptive(req.Schedule, req.PageIDs, p, now)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, selected)
	})
}
