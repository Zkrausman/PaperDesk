package paperdesk

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const skyCacheAge = 7 * 24 * time.Hour
const skyMinimumGap = time.Minute
const maxSkyCache = 64 << 10

type SkySettings struct {
	Version     int    `json:"version"`
	Enabled     bool   `json:"enabled"`
	Observation string `json:"observation"`
	Date        string `json:"date,omitempty"`
	Contact     string `json:"contact,omitempty"`
}
type SkySettingsView struct {
	Version      int    `json:"version"`
	Enabled      bool   `json:"enabled"`
	Observation  string `json:"observation"`
	Date         string `json:"date,omitempty"`
	ContactSaved bool   `json:"contactSaved"`
}

func DefaultSkySettings() SkySettings { return SkySettings{Version: 1, Observation: "21:00"} }
func (s SkySettings) View() SkySettingsView {
	return SkySettingsView{s.Version, s.Enabled, s.Observation, s.Date, s.Contact != ""}
}
func validJPLContact(s string) bool {
	if len(s) < 3 || len(s) > 254 || strings.ContainsAny(s, "\r\n\t ()<>") {
		return false
	}
	a, e := mail.ParseAddress(s)
	return e == nil && a.Address == s && strings.Contains(s, "@")
}
func ValidateSkySettings(s SkySettings) error {
	if s.Version != 1 {
		return errors.New("unsupported sky settings version")
	}
	parsed, e := time.Parse("15:04", s.Observation)
	if e != nil || parsed.Format("15:04") != s.Observation {
		return errors.New("observation time must be HH:MM")
	}
	if s.Date != "" {
		d, e := time.Parse("2006-01-02", s.Date)
		if e != nil || d.Year() < 1970 || d.Year() > 2100 {
			return errors.New("sky date must be YYYY-MM-DD in 1970–2100")
		}
	}
	if s.Contact != "" && !validJPLContact(s.Contact) {
		return errors.New("enter a valid contact email authorized for JPL")
	}
	if s.Enabled && !validJPLContact(s.Contact) {
		return errors.New("enable official data only with an authorized JPL contact email")
	}
	return nil
}
func resolveSkyQuery(p OfficeProfile, s SkySettings, now time.Time) (SkyQuery, error) {
	if !p.Configured {
		return SkyQuery{}, errors.New("location-not-set")
	}
	if ValidateOfficeProfile(p) != nil || ValidateSkySettings(s) != nil {
		return SkyQuery{}, errors.New("invalid-sky-settings")
	}
	loc, e := calendarZone(p.Zone)
	if e != nil {
		return SkyQuery{}, errors.New("invalid-sky-settings")
	}
	date := s.Date
	if date == "" {
		date = now.In(loc).Format("2006-01-02")
	}
	day, e := time.Parse("2006-01-02", date)
	if e != nil {
		return SkyQuery{}, errors.New("invalid-observation-time")
	}
	clock, e := time.Parse("15:04", s.Observation)
	if e != nil {
		return SkyQuery{}, errors.New("invalid-observation-time")
	}
	at := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, loc)
	display := date + " " + s.Observation
	if at.Format("2006-01-02 15:04") != display {
		return SkyQuery{}, errors.New("invalid-observation-time")
	}
	// Do not guess which occurrence the owner intended during a repeated DST
	// hour (or unusual offset transition). Reject ambiguous wall times.
	for delta := -180; delta <= 180; delta++ {
		if delta != 0 && at.Add(time.Duration(delta)*time.Minute).Format("2006-01-02 15:04") == display {
			return SkyQuery{}, errors.New("ambiguous-observation-time")
		}
	}
	p = normalizedOffice(p)
	return SkyQuery{City: p.City, Zone: p.Zone, Date: date, LocalTime: s.Observation, Lat: p.Latitude, Lon: p.Longitude, At: at.UTC()}, nil
}
func skyKey(q SkyQuery) string {
	b, _ := json.Marshal(q)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

type SkySnapshot struct {
	Key          string    `json:"key"`
	At           time.Time `json:"at"`
	Daily        *SkyDaily `json:"daily,omitempty"`
	Bodies       []SkyBody `json:"bodies,omitempty"`
	USNOVerified time.Time `json:"usnoVerified,omitempty"`
	JPLVerified  time.Time `json:"jplVerified,omitempty"`
}
type SkyStatus struct {
	Configured   bool       `json:"configured"`
	Enabled      bool       `json:"enabled"`
	City         string     `json:"city,omitempty"`
	Zone         string     `json:"zone,omitempty"`
	Date         string     `json:"date,omitempty"`
	Observation  string     `json:"observation"`
	At           *time.Time `json:"at,omitempty"`
	Problem      string     `json:"problem,omitempty"`
	Revision     string     `json:"revision,omitempty"`
	USNO         string     `json:"usno"`
	JPL          string     `json:"jpl"`
	USNOProblem  string     `json:"usnoProblem,omitempty"`
	JPLProblem   string     `json:"jplProblem,omitempty"`
	USNOVerified *time.Time `json:"usnoVerified,omitempty"`
	JPLVerified  *time.Time `json:"jplVerified,omitempty"`
	Checking     bool       `json:"checking,omitempty"`
}
type skyFetchFunc func(context.Context, SkyQuery, string, bool, bool) skyProviderResult
type SkyStore struct {
	mu                             sync.Mutex
	path, cachePath                string
	settings                       SkySettings
	loadErr                        error
	cache                          *SkySnapshot
	activeKey                      string
	usnoNext, jplNext, lastAttempt time.Time
	usnoProblem, jplProblem        string
	usnoFails, jplFails            int
	generation                     uint64
	inFlight                       bool
	cancel                         context.CancelFunc
	wake                           chan struct{}
	fetch                          skyFetchFunc
}

func NewSkyStore(root string) *SkyStore {
	s := &SkyStore{path: filepath.Join(root, "sky-settings.json"), cachePath: filepath.Join(root, "sky-ephemeris.json"), settings: DefaultSkySettings(), wake: make(chan struct{}, 1), fetch: NewSkyFetcher().Fetch}
	b, e := readBounded(s.path, MaxOfficeBytes)
	if e == nil {
		if json.Unmarshal(b, &s.settings) != nil || ValidateSkySettings(s.settings) != nil {
			s.loadErr = errors.New("private sky settings invalid")
			s.settings = DefaultSkySettings()
		}
	} else if !errors.Is(e, os.ErrNotExist) {
		s.loadErr = errors.New("private sky settings unavailable")
	}
	b, e = readBounded(s.cachePath, maxSkyCache)
	if e == nil {
		var c SkySnapshot
		if json.Unmarshal(b, &c) == nil && validSkySnapshot(&c) {
			s.cache = &c
		}
	}
	return s
}
func validSkySnapshot(c *SkySnapshot) bool {
	if c == nil || len(c.Key) != 64 || c.At.IsZero() {
		return false
	}
	if c.Daily != nil && (!validSkyDaily(c.Daily) || c.USNOVerified.IsZero()) {
		return false
	}
	if len(c.Bodies) > 0 && (!validSkyBodies(c.Bodies) || c.JPLVerified.IsZero()) {
		return false
	}
	return c.Daily != nil || len(c.Bodies) > 0
}
func (s *SkyStore) Settings() (SkySettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, s.loadErr
}
func (s *SkyStore) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *SkyStore) invalidateLocked() {
	s.generation++
	s.activeKey = ""
	s.usnoNext = time.Time{}
	s.jplNext = time.Time{}
	s.usnoProblem = ""
	s.jplProblem = ""
	s.usnoFails = 0
	s.jplFails = 0
	if s.cancel != nil {
		s.cancel()
	}
	s.signal()
}
func (s *SkyStore) LocationChanged() { s.mu.Lock(); defer s.mu.Unlock(); s.invalidateLocked() }
func (s *SkyStore) Set(settings SkySettings) (SkySettingsView, error) {
	if e := ValidateSkySettings(settings); e != nil {
		return SkySettingsView{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr == nil && s.settings == settings {
		return settings.View(), nil
	}
	b, e := json.Marshal(settings)
	if e != nil || atomicData(s.path, b) != nil {
		return SkySettingsView{}, errors.New("sky settings could not be saved")
	}
	s.settings = settings
	s.loadErr = nil
	s.invalidateLocked()
	return settings.View(), nil
}
func (s *SkyStore) prepareLocked(key string, now time.Time) {
	if key == s.activeKey {
		return
	}
	s.activeKey = key
	s.usnoNext = time.Time{}
	s.jplNext = time.Time{}
	s.usnoProblem = ""
	s.jplProblem = ""
	s.usnoFails = 0
	s.jplFails = 0
	if s.cache != nil && s.cache.Key == key {
		if !s.cache.USNOVerified.IsZero() && !now.Before(s.cache.USNOVerified) {
			s.usnoNext = s.cache.USNOVerified.Add(skyCacheAge)
		}
		if !s.cache.JPLVerified.IsZero() && !now.Before(s.cache.JPLVerified) {
			s.jplNext = s.cache.JPLVerified.Add(skyCacheAge)
		}
	}
}
func (s *SkyStore) Refresh(ctx context.Context, p OfficeProfile, now time.Time) {
	s.mu.Lock()
	if s.loadErr != nil || !s.settings.Enabled || s.inFlight || ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	q, e := resolveSkyQuery(p, s.settings, now)
	if e != nil {
		s.mu.Unlock()
		return
	}
	key := skyKey(q)
	s.prepareLocked(key, now)
	if now.Before(s.lastAttempt) {
		s.usnoNext = time.Time{}
		s.jplNext = time.Time{}
	}
	if !s.lastAttempt.IsZero() && !now.Before(s.lastAttempt) && now.Sub(s.lastAttempt) < skyMinimumGap {
		s.mu.Unlock()
		return
	}
	needUSNO, needJPL := !now.Before(s.usnoNext), !now.Before(s.jplNext)
	if !needUSNO && !needJPL {
		s.mu.Unlock()
		return
	}
	generation, contact := s.generation, s.settings.Contact
	s.lastAttempt = now.UTC()
	s.inFlight = true
	req, cancel := context.WithTimeout(ctx, skyTotalTimeout)
	s.cancel = cancel
	s.mu.Unlock()
	result := s.fetch(req, q, contact, needUSNO, needJPL)
	cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight = false
	s.cancel = nil
	if generation != s.generation || ctx.Err() != nil {
		s.signal()
		return
	}
	updated := SkySnapshot{Key: key, At: q.At}
	if s.cache != nil && s.cache.Key == key {
		updated = *s.cache
	}
	if needUSNO {
		if result.USNOErr == nil && !validSkyDaily(result.Daily) {
			result.USNOErr = errSkyInvalid
		}
		if result.USNOErr == nil {
			updated.Daily = result.Daily
			updated.USNOVerified = now.UTC()
			s.usnoProblem = ""
			s.usnoFails = 0
			s.usnoNext = now.Add(skyCacheAge)
		} else {
			s.usnoProblem = skyProblem(result.USNOErr)
			s.usnoNext = skyRetry(now, &s.usnoFails)
		}
	}
	if needJPL {
		if result.JPLErr == nil && !validSkyBodies(result.Bodies) {
			result.JPLErr = errSkyInvalid
		}
		if result.JPLErr == nil {
			updated.Bodies = result.Bodies
			updated.JPLVerified = now.UTC()
			s.jplProblem = ""
			s.jplFails = 0
			s.jplNext = now.Add(skyCacheAge)
		} else {
			s.jplProblem = skyProblem(result.JPLErr)
			s.jplNext = skyRetry(now, &s.jplFails)
		}
	}
	successUSNO := needUSNO && result.USNOErr == nil
	successJPL := needJPL && result.JPLErr == nil
	if successUSNO || successJPL {
		b, e := json.Marshal(updated)
		if e != nil || len(b) > maxSkyCache || atomicData(s.cachePath, b) != nil {
			if successUSNO {
				s.usnoProblem = "cache-save-failed"
				s.usnoNext = skyRetry(now, &s.usnoFails)
			}
			if successJPL {
				s.jplProblem = "cache-save-failed"
				s.jplNext = skyRetry(now, &s.jplFails)
			}
			return
		}
		s.cache = &updated
	}
}
func skyRetry(now time.Time, fails *int) time.Time {
	if *fails < 4 {
		*fails++
	}
	delays := []time.Duration{15 * time.Minute, time.Hour, 4 * time.Hour, 6 * time.Hour}
	return now.Add(delays[*fails-1])
}
func (s *SkyStore) Run(ctx context.Context, office *OfficeStore) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	refresh := func() {
		if p, e := office.Profile(); e == nil {
			s.Refresh(ctx, p, time.Now())
		}
	}
	refresh()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		case <-s.wake:
			refresh()
		}
	}
}
func (s *SkyStore) State(p OfficeProfile, now time.Time) (SkyQuery, *SkySnapshot, SkyStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := SkyStatus{Enabled: s.settings.Enabled, Observation: s.settings.Observation, USNO: "unavailable", JPL: "unavailable"}
	if s.loadErr != nil {
		st.Problem = "invalid-sky-settings"
		return SkyQuery{}, nil, st
	}
	q, e := resolveSkyQuery(p, s.settings, now)
	if e != nil {
		st.Problem = e.Error()
		return q, nil, st
	}
	st.Configured = true
	st.City = q.City
	st.Zone = q.Zone
	st.Date = q.Date
	st.Observation = q.LocalTime
	st.At = timePointer(q.At)
	key := skyKey(q)
	st.Revision = key[:16]
	if s.settings.Enabled {
		st.USNO = "pending"
		st.JPL = "pending"
	} else {
		st.USNO = "offline"
		st.JPL = "offline"
	}
	if s.activeKey == key {
		st.USNOProblem = s.usnoProblem
		st.JPLProblem = s.jplProblem
		st.Checking = s.inFlight
	}
	var snapshot *SkySnapshot
	if s.cache != nil && s.cache.Key == key && s.cache.At.Equal(q.At) {
		// Published cache objects are immutable. Copy through JSON-sized bounded
		// value to avoid exposing mutable fields to renderers/callers.
		b, _ := json.Marshal(s.cache)
		var c SkySnapshot
		_ = json.Unmarshal(b, &c)
		snapshot = &c
		if c.Daily != nil {
			st.USNOVerified = timePointer(c.USNOVerified)
			st.USNO = skySourceState(now, c.USNOVerified, st.USNOProblem, s.settings.Enabled)
		}
		if len(c.Bodies) > 0 {
			st.JPLVerified = timePointer(c.JPLVerified)
			st.JPL = skySourceState(now, c.JPLVerified, st.JPLProblem, s.settings.Enabled)
		}
	}
	if st.USNOProblem != "" && st.USNOVerified == nil {
		st.USNO = "unavailable"
	}
	if st.JPLProblem != "" && st.JPLVerified == nil {
		st.JPL = "unavailable"
	}
	return q, snapshot, st
}
func skySourceState(now, verified time.Time, problem string, enabled bool) string {
	if problem != "" || now.Before(verified) || now.Sub(verified) >= skyCacheAge {
		return "stale"
	}
	if !enabled {
		return "cached offline"
	}
	return "verified"
}
