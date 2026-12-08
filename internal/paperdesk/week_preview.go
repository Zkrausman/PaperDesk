package paperdesk

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

type WeekPreviewRequest struct {
	Rotation   RotationModel `json:"rotation"`
	StartDate  string        `json:"startDate"`
	Zone       string        `json:"zone"`
	AnchorPage string        `json:"anchorPage"`
	Minutes    []int         `json:"minutes"`
}
type WeekSlot struct {
	Time        string `json:"time"`
	PageID      string `json:"pageId,omitempty"`
	CandidateID string `json:"candidateId,omitempty"`
	Reason      string `json:"reason"`
	Repeated    bool   `json:"repeated,omitempty"`
}
type WeekDay struct {
	Date  string     `json:"date"`
	Slots []WeekSlot `json:"slots"`
}
type WeekPlan struct {
	StartDate    string    `json:"startDate"`
	Zone         string    `json:"zone"`
	ZoneFallback bool      `json:"zoneFallback"`
	Adaptive     bool      `json:"adaptive"`
	Days         []WeekDay `json:"days"`
}

// Pick the earliest matching minute at a DST fold; refuse a nonexistent
// civil minute rather than silently normalizing to a different hour.
func weekCivilMinute(day time.Time, minutes int, loc *time.Location) (time.Time, bool, bool) {
	h, m := minutes/60, minutes%60
	guess := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc)
	var earliest time.Time
	matches := 0
	for delta := -180; delta <= 180; delta++ {
		at := guess.Add(time.Duration(delta) * time.Minute)
		local := at.In(loc)
		if local.Year() == day.Year() && local.Month() == day.Month() && local.Day() == day.Day() && local.Hour() == h && local.Minute() == m && local.Second() == 0 {
			if earliest.IsZero() || at.Before(earliest) {
				earliest = at
			}
			matches++
		}
	}
	return earliest, matches > 0, matches > 1
}
func BuildWeekPlan(req WeekPreviewRequest, p OfficeProfile) (WeekPlan, error) {
	var out WeekPlan
	date, e := time.Parse("2006-01-02", req.StartDate)
	if e != nil || date.Year() < 1970 || date.AddDate(0, 0, 6).Year() > 2100 {
		return out, errors.New("week preview requires seven valid dates within 1970–2100")
	}
	if len(req.Rotation.PageIDs) < 1 || len(req.Rotation.PageIDs) > 8 || len(req.Minutes) < 1 || len(req.Minutes) > 3 {
		return out, errors.New("week preview needs 1–8 pages and 1–3 sample times")
	}
	var scenes []Scene
	anchorIndex := -1
	seen := map[string]bool{}
	for i, id := range req.Rotation.PageIDs {
		if !validAdaptivePageID(id) || seen[id] {
			return out, errors.New("invalid or duplicate preview page")
		}
		seen[id] = true
		scenes = append(scenes, Scene{ID: id})
		if id == req.AnchorPage {
			anchorIndex = i
		}
	}
	if anchorIndex < 0 {
		return out, errors.New("anchor page is not in rotation")
	}
	if e := ValidateRotation(req.Rotation, scenes); e != nil {
		return out, e
	}
	if req.Rotation.IntervalMinutes < 5 {
		return out, errors.New("invalid rotation cadence")
	}
	for i, m := range req.Minutes {
		if m < 0 || m > 1439 || i > 0 && m <= req.Minutes[i-1] {
			return out, errors.New("sample times must be unique and chronological")
		}
	}
	zone := req.Zone
	if req.Rotation.Adaptive != nil {
		zone = req.Rotation.Adaptive.Zone
	}
	if zone == "office" {
		if p.Configured && ValidateOfficeProfile(p) == nil {
			zone = p.Zone
		} else {
			zone = "UTC"
			out.ZoneFallback = true
		}
	}
	if len(zone) > 80 {
		return out, errors.New("invalid preview zone")
	}
	loc, e := calendarZone(zone)
	if e != nil {
		return out, e
	}
	out.StartDate = req.StartDate
	out.Zone = zone
	out.Adaptive = req.Rotation.Adaptive != nil
	noon := time.Date(date.Year(), date.Month(), date.Day(), 12, 0, 0, 0, loc)
	anchor := civilBoundary(noon, date.Format("2006-01-02"))
	if anchor.In(loc).Format("2006-01-02") != req.StartDate {
		return out, errors.New("week start civil date unavailable")
	}
	type timedSlot struct {
		day, index int
		at         time.Time
	}
	var times []timedSlot
	for i := 0; i < 7; i++ {
		d := date.AddDate(0, 0, i)
		row := WeekDay{Date: d.Format("2006-01-02")}
		for j, minutes := range req.Minutes {
			slot := WeekSlot{Time: fmt.Sprintf("%02d:%02d", minutes/60, minutes%60), Reason: "civil minute unavailable"}
			at, exists, repeated := weekCivilMinute(d, minutes, loc)
			slot.Repeated = repeated
			if exists && !at.Before(anchor) {
				times = append(times, timedSlot{i, j, at})
			}
			row.Slots = append(row.Slots, slot)
		}
		out.Days = append(out.Days, row)
	}
	sort.SliceStable(times, func(i, j int) bool { return times[i].at.Before(times[j].at) })
	gap := time.Duration(req.Rotation.IntervalMinutes) * time.Minute
	current, lastChange, nextCheck := req.AnchorPage, anchor, anchor
	var selectAt func(time.Time) AdaptiveDecision
	if req.Rotation.Adaptive != nil {
		selectAt, e = prepareAdaptiveSelector(*req.Rotation.Adaptive, req.Rotation.PageIDs, p)
		if e != nil {
			return WeekPlan{}, e
		}
	}
	for _, entry := range times {
		slot := &out.Days[entry.day].Slots[entry.index]
		if selectAt == nil {
			index := (anchorIndex + int(entry.at.Sub(anchor)/gap)) % len(req.Rotation.PageIDs)
			slot.PageID = req.Rotation.PageIDs[index]
			slot.CandidateID = slot.PageID
			slot.Reason = "interval rotation"
		} else {
			// The editor checks at one-minute intervals and holds each selected
			// page for at least the configured monotonic interval. No catch-up.
			for !nextCheck.After(entry.at) {
				if nextCheck.Sub(lastChange) >= gap {
					candidate := selectAt(nextCheck)
					if candidate.PageID != current {
						current = candidate.PageID
						lastChange = nextCheck
					}
				}
				nextCheck = nextCheck.Add(time.Minute)
			}
			decision := selectAt(entry.at)
			slot.PageID = current
			slot.CandidateID = decision.PageID
			slot.Reason = decision.Reason
			if current != decision.PageID {
				slot.Reason = "holding page for cadence"
			}
		}
	}
	return out, nil
}
func (c *LocalContent) weekPreviewRoute(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/week-preview", func(w http.ResponseWriter, r *http.Request) {
		var req WeekPreviewRequest
		if e := decodeJSON(w, r, &req); e != nil {
			writeError(w, 400, e.Error())
			return
		}
		p, e := c.Office.Profile()
		if e != nil {
			p = OfficeProfile{}
		}
		plan, e := BuildWeekPlan(req, p)
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, plan)
	})
}
