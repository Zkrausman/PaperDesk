package paperdesk

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
	"unicode/utf8"
)

const MaxICSBytes = 1 << 20
const MaxEvents = 500
const CalendarStaleAfter = 24 * time.Hour

type recurrence struct {
	freq            string
	interval, count int
	until           *time.Time
	days            map[time.Weekday]bool
}
type event struct {
	title      string
	start, end time.Time
	allDay     bool
	rule       *recurrence
	excluded   []time.Time
	duration   *eventDuration
}
type CalendarSnapshot struct {
	Zone       string    `json:"zone"`
	ImportedAt time.Time `json:"importedAt"`
	ICS        string    `json:"ics,omitempty"`
	ICSBytes   []byte    `json:"icsBytes,omitempty"`
}

// JSON strings cannot represent a byte sequence with a UTF-8 fold crossing
// a physical line. Preserve those uncommon originals as base64 (the standard
// encoding/json representation of []byte); ordinary caches retain their
// existing human-readable ICS field and schema.
func newCalendarSnapshot(zone string, now time.Time, data []byte) CalendarSnapshot {
	snap := CalendarSnapshot{Zone: zone, ImportedAt: now.UTC()}
	if utf8.Valid(data) {
		snap.ICS = string(data)
	} else {
		snap.ICSBytes = append([]byte(nil), data...)
	}
	return snap
}
func (s CalendarSnapshot) rawICS() ([]byte, error) {
	if s.ICSBytes != nil {
		if s.ICS != "" || len(s.ICSBytes) == 0 {
			return nil, errors.New("invalid calendar snapshot representation")
		}
		return s.ICSBytes, nil
	}
	return []byte(s.ICS), nil
}

type CalendarStatus struct {
	Available              bool       `json:"available"`
	Zone                   string     `json:"zone,omitempty"`
	ImportedAt             time.Time  `json:"importedAt,omitempty"`
	Stale                  bool       `json:"stale"`
	Events                 int        `json:"events"`
	Source                 string     `json:"source"`
	Revision               uint64     `json:"revision,omitempty"`
	LastSuccessfulRefresh  *time.Time `json:"lastSuccessfulRefresh,omitempty"`
	LastAttempt            *time.Time `json:"lastAttempt,omitempty"`
	LastSuccessFromSaved   bool       `json:"lastSuccessFromSaved,omitempty"`
	RefreshProblem         string     `json:"refreshProblem,omitempty"`
	RefreshIntervalSeconds int        `json:"refreshIntervalSeconds,omitempty"`
}
type AgendaItem struct {
	Title  string    `json:"title"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	AllDay bool      `json:"allDay"`
}
type AgendaView struct {
	Date   string       `json:"date"`
	Zone   string       `json:"zone"`
	Stale  bool         `json:"stale"`
	Items  []AgendaItem `json:"items"`
	Source string       `json:"source,omitempty"`
}
type CalendarStore struct {
	path         string
	mu           sync.Mutex
	subscription *localCalendarSubscription
}

func NewCalendarStore(path string) *CalendarStore { return &CalendarStore{path: path} }
func calendarZone(zone string) (*time.Location, error) {
	if zone == "" || zone == "Local" || strings.HasPrefix(zone, "/") {
		return nil, errors.New("choose an explicit IANA timezone, such as America/New_York or UTC")
	}
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return nil, fmt.Errorf("unsupported IANA timezone %q", zone)
	}
	return loc, nil
}
func (s *CalendarStore) Import(data []byte, zone string, now time.Time) (CalendarStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription != nil {
		return CalendarStatus{}, ErrLocalSubscriptionActive
	}
	events, err := ParseICS(data, zone)
	if err != nil {
		return CalendarStatus{}, err
	}
	snap := newCalendarSnapshot(zone, now, data)
	encoded, err := json.Marshal(snap)
	if err != nil {
		return CalendarStatus{}, err
	}
	if err = atomicData(s.path, encoded); err != nil {
		return CalendarStatus{}, err
	}
	return statusFor(snap, len(events), now), nil
}
func statusFor(s CalendarSnapshot, n int, now time.Time) CalendarStatus {
	return CalendarStatus{Available: true, Zone: s.Zone, ImportedAt: s.ImportedAt, Stale: now.Before(s.ImportedAt) || now.Sub(s.ImportedAt) >= CalendarStaleAfter, Events: n, Source: "manual", LastSuccessfulRefresh: timePointer(s.ImportedAt)}
}
func (s *CalendarStore) readLocked() (CalendarSnapshot, []event, error) {
	data, err := readBounded(s.path, MaxICSBytes*6+1024)
	if err != nil {
		return CalendarSnapshot{}, nil, err
	}
	var snap CalendarSnapshot
	if err = json.Unmarshal(data, &snap); err != nil {
		return snap, nil, err
	}
	if snap.ImportedAt.IsZero() {
		return snap, nil, errors.New("snapshot missing import time")
	}
	raw, e := snap.rawICS()
	if e != nil {
		return snap, nil, e
	}
	// Existing manual snapshots may predate duplicate-UID validation on import.
	events, err := parseICS(raw, snap.Zone, false)
	return snap, events, err
}
func (s *CalendarStore) Status(now time.Time) (CalendarStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription != nil {
		return s.subscription.status(now), nil
	}
	snap, events, err := s.readLocked()
	if errors.Is(err, os.ErrNotExist) {
		return CalendarStatus{Source: "manual"}, nil
	}
	if err != nil {
		return CalendarStatus{}, err
	}
	return statusFor(snap, len(events), now), nil
}
func (s *CalendarStore) Agenda(date string, now time.Time) (AgendaView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var snap CalendarSnapshot
	var events []event
	var status CalendarStatus
	var err error
	if sub := s.subscription; sub != nil {
		if sub.snapshot == nil {
			return AgendaView{}, ErrNoVerifiedCalendar
		}
		snap = *sub.snapshot
		events = sub.events
		status = sub.status(now)
	} else {
		snap, events, err = s.readLocked()
		if err != nil {
			return AgendaView{}, err
		}
		status = statusFor(snap, len(events), now)
	}
	loc, err := calendarZone(snap.Zone)
	if err != nil {
		return AgendaView{}, err
	}
	if date == "" {
		date = now.In(loc).Format("2006-01-02")
	}
	civilDate, err := time.Parse("2006-01-02", date)
	if err != nil || civilDate.Year() < 1970 || civilDate.Year() > 2100 {
		return AgendaView{}, errors.New("agenda date must be YYYY-MM-DD in 1970–2100")
	}
	items, err := agendaItemsForDate(events, civilDate, loc)
	if err != nil {
		return AgendaView{}, err
	}
	return AgendaView{Date: date, Zone: snap.Zone, Stale: status.Stale, Items: items, Source: status.Source}, nil
}

type property struct {
	name, value string
	params      map[string]string
}

func parseProperty(line string) (property, error) {
	idx := -1
	quoted := false
	for i, r := range line {
		if r == '"' {
			quoted = !quoted
		}
		if r == ':' && !quoted {
			idx = i
			break
		}
	}
	if idx < 1 {
		return property{}, errors.New("invalid calendar property")
	}
	parts := []string{}
	begin := 0
	quoted = false
	for i, r := range line[:idx] {
		if r == '"' {
			quoted = !quoted
		}
		if r == ';' && !quoted {
			parts = append(parts, line[begin:i])
			begin = i + 1
		}
	}
	parts = append(parts, line[begin:idx])
	p := property{strings.ToUpper(parts[0]), line[idx+1:], map[string]string{}}
	for _, part := range parts[1:] {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			return p, errors.New("invalid property parameter")
		}
		key = strings.ToUpper(key)
		if _, exists := p.params[key]; exists {
			return p, errors.New("duplicate property parameter")
		}
		p.params[key] = strings.Trim(val, `"`)
	}
	return p, nil
}
func unfoldICS(data []byte) ([]string, error) {
	if len(data) == 0 || len(data) > MaxICSBytes {
		return nil, errors.New("ICS must be UTF-8 and at most 1 MiB")
	}
	raw := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	lines := []string{}
	for _, line := range raw {
		if strings.ContainsRune(line, '\r') {
			return nil, errors.New("invalid ICS line endings")
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(lines) == 0 {
				return nil, errors.New("orphan folded line")
			}
			lines[len(lines)-1] += line[1:]
		} else if line != "" {
			lines = append(lines, line)
		}
		if len(lines) > 0 && len(lines[len(lines)-1]) > 8192 {
			return nil, errors.New("ICS property exceeds 8 KiB")
		}
	}
	// Folding can split a multi-byte UTF-8 sequence. Validate the restored
	// property rather than each physical line or the original byte stream.
	for _, line := range lines {
		if !utf8.ValidString(line) {
			return nil, errors.New("ICS must be UTF-8 after unfolding")
		}
	}
	return lines, nil
}
func ParseICS(data []byte, zone string) ([]event, error) {
	return parseICSMode(data, zone, false, true)
}
func validComponentToken(p property) bool {
	if len(p.params) != 0 || p.value == "" {
		return false
	}
	for _, r := range p.value {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
func parseICS(data []byte, zone string, strictSnapshot bool) ([]event, error) {
	return parseICSMode(data, zone, strictSnapshot, strictSnapshot)
}

func parseICSMode(data []byte, zone string, strictSnapshot, validateUIDs bool) ([]event, error) {
	loc, err := calendarZone(zone)
	if err != nil {
		return nil, err
	}
	lines, err := unfoldICS(data)
	if err != nil {
		return nil, err
	}
	if len(lines) < 2 || strings.ToUpper(lines[0]) != "BEGIN:VCALENDAR" || strings.ToUpper(lines[len(lines)-1]) != "END:VCALENDAR" {
		return nil, errors.New("expected one VCALENDAR")
	}
	var stack []string
	var props []property
	out := []event{}
	eventCount := 0
	versionSeen := false
	uids := map[string]bool{}
	for _, line := range lines[1 : len(lines)-1] {
		p, e := parseProperty(line)
		if e != nil {
			return nil, e
		}
		switch p.name {
		case "BEGIN":
			if !validComponentToken(p) {
				return nil, errors.New("invalid ICS component name or parameters")
			}
			component := strings.ToUpper(p.value)
			if component == "VCALENDAR" {
				return nil, errors.New("nested calendar is not supported")
			}
			if len(stack) >= 8 {
				return nil, errors.New("calendar components nested too deeply")
			}
			if component == "VEVENT" {
				if len(stack) != 0 {
					return nil, errors.New("nested VEVENT")
				}
				props = nil
			}
			stack = append(stack, component)
		case "END":
			if !validComponentToken(p) {
				return nil, errors.New("invalid ICS component name or parameters")
			}
			if len(stack) == 0 || stack[len(stack)-1] != strings.ToUpper(p.value) {
				return nil, errors.New("mismatched ICS component")
			}
			if stack[len(stack)-1] == "VEVENT" {
				eventCount++
				if eventCount > MaxEvents {
					return nil, errors.New("calendar exceeds 500 VEVENTs")
				}
				if validateUIDs {
					uid := ""
					uidPresent := false
					for _, prop := range props {
						if prop.name == "UID" {
							if uidPresent || strings.TrimSpace(prop.value) == "" {
								return nil, errors.New("invalid repeated event UID")
							}
							uidPresent = true
							uid = prop.value
						}
					}
					if uidPresent {
						if uids[uid] {
							return nil, errors.New("duplicate event UID")
						}
						uids[uid] = true
					}
				}
				ev, skip, e := parseEvent(props, loc)
				if e != nil {
					return nil, fmt.Errorf("event %d: %w", eventCount, e)
				}
				if !skip {
					out = append(out, ev)
				}
			}
			stack = stack[:len(stack)-1]
		default:
			if strictSnapshot && len(stack) == 0 && p.name == "VERSION" {
				if versionSeen || p.value != "2.0" {
					return nil, errors.New("expected one VERSION:2.0")
				}
				versionSeen = true
			}
			if len(stack) == 0 && p.name == "METHOD" && !strings.EqualFold(p.value, "PUBLISH") {
				return nil, errors.New("only calendar snapshots (no METHOD or PUBLISH) are supported")
			}
			if len(stack) == 1 && stack[0] == "VEVENT" {
				props = append(props, p)
			}
		}
	}
	if len(stack) != 0 {
		return nil, errors.New("unclosed calendar component")
	}
	if strictSnapshot && !versionSeen {
		return nil, errors.New("calendar snapshot requires VERSION:2.0")
	}
	return out, nil
}
func parseDate(p property, defaultLoc *time.Location) (time.Time, bool, error) {
	valueKind := strings.ToUpper(p.params["VALUE"])
	if valueKind != "" && valueKind != "DATE" && valueKind != "DATE-TIME" {
		return time.Time{}, false, errors.New("unsupported date value type")
	}
	v := p.value
	allDay := valueKind == "DATE" || valueKind == "" && len(v) == 8
	loc := defaultLoc
	if allDay {
		if p.params["TZID"] != "" || len(v) != 8 {
			return time.Time{}, false, errors.New("invalid all-day date")
		}
		loc = time.UTC
		d, e := time.ParseInLocation("20060102", v, loc)
		if e != nil || d.Year() < 1970 || d.Year() > 2100 {
			return time.Time{}, false, errors.New("invalid or out-of-range all-day date")
		}
		return d, true, nil
	}
	if strings.HasSuffix(v, "Z") {
		if p.params["TZID"] != "" {
			return time.Time{}, false, errors.New("UTC date cannot supply TZID")
		}
		loc = time.UTC
		v = strings.TrimSuffix(v, "Z")
	} else if tz := p.params["TZID"]; tz != "" {
		var e error
		loc, e = calendarZone(tz)
		if e != nil {
			return time.Time{}, false, e
		}
	}
	nominal, e := time.Parse("20060102T150405", v)
	if e != nil || nominal.Year() < 1970 || nominal.Year() > 2100 || nominal.Format("20060102T150405") != v {
		return time.Time{}, false, errors.New("invalid or out-of-range time")
	}
	t, ok := calendarWallTime(nominal, loc)
	if !ok {
		return time.Time{}, false, errors.New("invalid or nonexistent DST time")
	}
	return t, false, nil
}

// calendarWallTime interprets UTC-shaped civil fields in an explicit zone.
// Gaps do not exist. For a fold, examine the neighboring zone offsets and
// choose the earliest instant representing the same complete wall time.
func calendarWallTime(nominal time.Time, loc *time.Location) (time.Time, bool) {
	nominal = nominal.UTC()
	y, m, d := nominal.Date()
	h, min, sec := nominal.Clock()
	guess := time.Date(y, m, d, h, min, sec, 0, loc)
	sameWall := func(t time.Time) bool {
		at := t.In(loc)
		ay, am, ad := at.Date()
		ah, amin, as := at.Clock()
		return ay == y && am == m && ad == d && ah == h && amin == min && as == sec
	}
	if !sameWall(guess) {
		return time.Time{}, false
	}
	best := guess
	start, end := guess.ZoneBounds()
	for _, boundary := range []time.Time{start, end} {
		if boundary.IsZero() {
			continue
		}
		adjacent := boundary
		if boundary.Equal(start) {
			adjacent = boundary.Add(-time.Second)
		}
		_, offset := adjacent.In(loc).Zone()
		candidate := nominal.Add(-time.Duration(offset) * time.Second).In(loc)
		if sameWall(candidate) && candidate.Before(best) {
			best = candidate
		}
	}
	return best, true
}

func parseEvent(props []property, loc *time.Location) (event, bool, error) {
	m := map[string]property{}
	var exclusions []property
	for _, p := range props {
		switch p.name {
		case "RECURRENCE-ID", "RDATE", "EXRULE":
			return event{}, false, fmt.Errorf("unsupported %s", p.name)
		case "EXDATE":
			exclusions = append(exclusions, p)
		case "DTSTART", "DTEND", "DURATION", "RRULE", "SUMMARY", "STATUS":
			if _, ok := m[p.name]; ok {
				return event{}, false, fmt.Errorf("duplicate %s", p.name)
			}
			m[p.name] = p
		}
	}
	if strings.EqualFold(m["STATUS"].value, "CANCELLED") {
		return event{}, true, nil
	}
	start, all, e := parseDate(m["DTSTART"], loc)
	if e != nil {
		return event{}, false, fmt.Errorf("DTSTART: %w", e)
	}
	end := start
	if all {
		end = start.AddDate(0, 0, 1)
	}
	if v, ok := m["DTEND"]; ok {
		var endAll bool
		end, endAll, e = parseDate(v, loc)
		if e != nil || endAll != all || !end.After(start) {
			return event{}, false, errors.New("invalid/mismatched DTEND")
		}
	}
	var duration *eventDuration
	if v, ok := m["DURATION"]; ok {
		if _, hasEnd := m["DTEND"]; hasEnd {
			return event{}, false, errors.New("DTEND and DURATION cannot be combined")
		}
		duration, e = parseDuration(v.value, all)
		if e != nil {
			return event{}, false, e
		}
		end = duration.end(start)
	}
	if end.Sub(start) > 367*24*time.Hour {
		return event{}, false, errors.New("event duration exceeds one year")
	}
	title := strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`).Replace(m["SUMMARY"].value)
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled event"
	}
	if utf8.RuneCountInString(title) > 256 {
		return event{}, false, errors.New("summary exceeds 256 characters")
	}
	for _, r := range title {
		if r < 32 || r == 0xfffe || r == 0xffff {
			return event{}, false, errors.New("invalid summary control character")
		}
	}
	ev := event{title: title, start: start, end: end, allDay: all, duration: duration}
	if raw, ok := m["RRULE"]; ok {
		ev.rule, e = parseRule(raw.value, start, all, m["DTSTART"].params["TZID"] == "" && !strings.HasSuffix(m["DTSTART"].value, "Z"))
		if e != nil {
			return event{}, false, e
		}
	}
	for _, p := range exclusions {
		for _, value := range strings.Split(p.value, ",") {
			p.value = value
			x, a, e := parseDate(p, loc)
			if e != nil || a != all {
				return ev, false, errors.New("invalid EXDATE")
			}
			if len(ev.excluded) >= 1000 {
				return ev, false, errors.New("too many EXDATEs")
			}
			ev.excluded = append(ev.excluded, x)
		}
	}
	return ev, false, nil
}
func parseRule(value string, start time.Time, all, floating bool) (*recurrence, error) {
	r := &recurrence{interval: 1}
	seen := map[string]bool{}
	for _, part := range strings.Split(value, ";") {
		k, v, ok := strings.Cut(part, "=")
		k = strings.ToUpper(k)
		v = strings.ToUpper(v)
		if !ok || seen[k] {
			return nil, errors.New("invalid or duplicate RRULE field")
		}
		seen[k] = true
		switch k {
		case "FREQ":
			if v != "DAILY" && v != "WEEKLY" {
				return nil, fmt.Errorf("unsupported recurrence frequency %s", v)
			}
			r.freq = v
		case "INTERVAL", "COUNT":
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || n > 10000 {
				return nil, fmt.Errorf("invalid RRULE %s", k)
			}
			if k == "INTERVAL" {
				r.interval = n
			} else {
				r.count = n
			}
		case "UNTIL":
			p := property{value: v, params: map[string]string{}}
			if all {
				p.params["VALUE"] = "DATE"
			} else if !floating && !strings.HasSuffix(v, "Z") {
				return nil, errors.New("zoned recurrence UNTIL must be UTC")
			}
			if floating && !all && strings.HasSuffix(v, "Z") {
				return nil, errors.New("floating recurrence UNTIL must be local")
			}
			t, a, e := parseDate(p, start.Location())
			if e != nil || a != all || t.Before(start) {
				return nil, errors.New("invalid RRULE UNTIL")
			}
			r.until = &t
		case "BYDAY":
			r.days = map[time.Weekday]bool{}
			names := map[string]time.Weekday{"MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday, "TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday, "SU": time.Sunday}
			for _, d := range strings.Split(v, ",") {
				day, ok := names[d]
				if !ok {
					return nil, errors.New("unsupported BYDAY value")
				}
				r.days[day] = true
			}
		case "WKST":
			if v != "MO" {
				return nil, errors.New("only Monday WKST supported")
			}
		default:
			return nil, fmt.Errorf("unsupported RRULE field %s", k)
		}
	}
	if r.freq == "" || r.count > 0 && r.until != nil || len(r.days) > 0 && r.freq != "WEEKLY" || len(r.days) > 0 && !r.days[start.Weekday()] {
		return nil, errors.New("unsupported or inconsistent RRULE")
	}
	return r, nil
}
func civil(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
func agendaItems(events []event, day time.Time) ([]AgendaItem, error) {
	return agendaItemsForDate(events, civil(day), day.Location())
}
func agendaItemsForDate(events []event, date time.Time, loc *time.Location) ([]AgendaItem, error) {
	out := []AgendaItem{}
	date = civil(date)
	nextDate := date.AddDate(0, 0, 1)
	noon := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc) }
	day := civilBoundary(noon(date), date.Format("2006-01-02"))
	endDay := civilBoundary(noon(nextDate), nextDate.Format("2006-01-02"))
	if day.In(loc).Format("2006-01-02") != date.Format("2006-01-02") || !endDay.After(day) {
		return nil, errors.New("agenda civil date is unavailable in selected timezone")
	}
	steps := 0
	for _, ev := range events {
		// Expand over civil dates in the original event zone, not by AddDate
		// normalization of a zoned timestamp: a whole skipped date must vanish.
		limitDate := civil(endDay.In(ev.start.Location())).AddDate(0, 0, 1)
		if ev.allDay {
			limitDate = nextDate
		}
		firstDate := civil(ev.start)

		size := ev.end.Sub(ev.start)
		excludedTimes := make(map[int64]bool, len(ev.excluded))
		for _, x := range ev.excluded {
			excludedTimes[x.Unix()] = true
		}
		number := 0
		for offset := 0; ; offset++ {
			if ev.rule == nil && offset > 0 {
				break
			}
			steps++
			if steps > 250000 {
				return nil, errors.New("calendar recurrence expansion exceeds 250,000 steps; reduce old recurring series")
			}
			candidateDate := firstDate.AddDate(0, 0, offset)
			if candidateDate.After(limitDate) {
				break
			}
			start := candidateDate
			if !ev.allDay {
				nominal := candidateDate.Add(time.Duration(ev.start.Hour())*time.Hour + time.Duration(ev.start.Minute())*time.Minute + time.Duration(ev.start.Second())*time.Second)
				var exists bool
				start, exists = calendarWallTime(nominal, ev.start.Location())
				if !exists {
					continue
				}
			}
			if r := ev.rule; r != nil {
				if r.freq == "DAILY" && offset%r.interval != 0 {
					continue
				}
				if r.freq == "WEEKLY" {
					if len(r.days) == 0 {
						if offset%(7*r.interval) != 0 {
							continue
						}
					} else {
						week := (offset + (int(ev.start.Weekday())+6)%7) / 7
						if week%r.interval != 0 || !r.days[start.Weekday()] {
							continue
						}
					}
				}

				if r.until != nil && start.After(*r.until) {
					break
				}
				number++
				if r.count > 0 && number > r.count {
					break
				}
			}
			if excludedTimes[start.Unix()] {
				continue
			}
			finish := start.Add(size)
			if ev.duration != nil {
				finish = ev.duration.end(start)
			}
			if ev.allDay {
				d0, d1 := date, nextDate
				if start.Before(d1) && finish.After(d0) {
					out = append(out, AgendaItem{ev.title, start, finish, true})
				}
			} else if start.Before(endDay) && (finish.After(day) || finish.Equal(start) && !start.Before(day)) {
				out = append(out, AgendaItem{ev.title, start.In(day.Location()), finish.In(day.Location()), false})
			}
			if len(out) > 1000 {
				return nil, errors.New("too many events on selected day")
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].AllDay != out[j].AllDay {
			return out[i].AllDay
		}
		return out[i].Start.Before(out[j].Start)
	})
	return out, nil
}

type eventDuration struct {
	days  int
	clock time.Duration
}

func (d *eventDuration) end(start time.Time) time.Time {
	return start.AddDate(0, 0, d.days).Add(d.clock)
}

var durationPattern = regexp.MustCompile(`^P(?:(\d+)W|(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?)$`)

func parseDuration(value string, all bool) (*eventDuration, error) {
	m := durationPattern.FindStringSubmatch(value)
	if m == nil || strings.HasSuffix(value, "T") {
		return nil, errors.New("invalid positive DURATION")
	}
	n := make([]int, 5)
	for i, v := range m[1:] {
		if v != "" {
			x, e := strconv.Atoi(v)
			if e != nil || x > 366*24*3600 {
				return nil, errors.New("DURATION exceeds limit")
			}
			n[i] = x
		}
	}
	days := n[0]*7 + n[1]
	sec := int64(n[2])*3600 + int64(n[3])*60 + int64(n[4])
	if days < 0 || int64(days)*86400+sec > 366*86400 || days == 0 && sec == 0 || all && strings.Contains(value, "T") {
		return nil, errors.New("invalid or out-of-range DURATION")
	}
	return &eventDuration{days, time.Duration(sec) * time.Second}, nil
}
