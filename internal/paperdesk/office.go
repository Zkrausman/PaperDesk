package paperdesk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxOfficeBytes = 8 << 10
const nwsInterval = time.Hour
const nwsMinimumGap = time.Minute
const nwsRetryMin = 5 * time.Minute

var postalPattern = regexp.MustCompile(`^[0-9]{5}$`)

type OfficeProfile struct {
	Version         int     `json:"version"`
	Configured      bool    `json:"configured"`
	City            string  `json:"city,omitempty"`
	PostalCode      string  `json:"postalCode,omitempty"`
	Latitude        float64 `json:"latitude"`
	Longitude       float64 `json:"longitude"`
	Zone            string  `json:"zone,omitempty"`
	WeatherProvider string  `json:"weatherProvider"`
}

// Require explicit both coordinates even when either is numerically zero.
// Custom decoding also rejects unknown fields, preserving a narrow local API.
func (p *OfficeProfile) UnmarshalJSON(data []byte) error {
	var wire struct {
		Version         int      `json:"version"`
		Configured      bool     `json:"configured"`
		City            string   `json:"city,omitempty"`
		PostalCode      string   `json:"postalCode,omitempty"`
		Latitude        *float64 `json:"latitude"`
		Longitude       *float64 `json:"longitude"`
		Zone            string   `json:"zone,omitempty"`
		WeatherProvider string   `json:"weatherProvider"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if e := d.Decode(&wire); e != nil {
		return e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("expected one office profile")
	}
	if wire.Configured && (wire.Latitude == nil || wire.Longitude == nil) {
		return errors.New("explicit city coordinates are required")
	}
	next := OfficeProfile{Version: wire.Version, Configured: wire.Configured, City: wire.City, PostalCode: wire.PostalCode, Zone: wire.Zone, WeatherProvider: wire.WeatherProvider}
	if wire.Latitude != nil {
		next.Latitude = *wire.Latitude
	}
	if wire.Longitude != nil {
		next.Longitude = *wire.Longitude
	}
	*p = next
	return nil
}
func DefaultOfficeProfile() OfficeProfile {
	return OfficeProfile{Version: 1, WeatherProvider: "manual"}
}
func ValidateOfficeProfile(p OfficeProfile) error {
	if p.Version != 1 || (p.WeatherProvider != "manual" && p.WeatherProvider != "nws") {
		return errors.New("invalid office profile version or weather provider")
	}
	if !p.Configured {
		if p != DefaultOfficeProfile() {
			return errors.New("unconfigured profile must be empty and use manual weather")
		}
		return nil
	}
	if strings.TrimSpace(p.City) != p.City || p.City == "" || !utf8.ValidString(p.City) || utf8.RuneCountInString(p.City) > 32 {
		return errors.New("enter a city display label of 1–32 characters")
	}
	for _, r := range p.City {
		if unicode.IsControl(r) || r == 0xfffe || r == 0xffff {
			return errors.New("city label must contain no control characters")
		}
	}
	if p.PostalCode != "" && !postalPattern.MatchString(p.PostalCode) {
		return errors.New("ZIP code must be five digits or blank")
	}
	if math.IsInf(p.Latitude, 0) || math.IsNaN(p.Latitude) || p.Latitude < -90 || p.Latitude > 90 || math.IsInf(p.Longitude, 0) || math.IsNaN(p.Longitude) || p.Longitude < -180 || p.Longitude > 180 {
		return errors.New("explicit city latitude and longitude must be within range")
	}
	if _, e := calendarZone(p.Zone); e != nil {
		return errors.New("enter an explicit valid IANA timezone")
	}
	return nil
}
func normalizedOffice(p OfficeProfile) OfficeProfile {
	if p.Configured {
		// City-level precision is sufficient for both forecast and astronomy.
		p.Latitude = math.Round(p.Latitude*100) / 100
		p.Longitude = math.Round(p.Longitude*100) / 100
		if p.Latitude == 0 {
			p.Latitude = 0
		}
		if p.Longitude == 0 {
			p.Longitude = 0
		}
	}
	return p
}
func officeKey(p OfficeProfile) string {
	// Mode is not part of location identity: manual mode can leave an NWS
	// snapshot untouched, but a changed city/zone/coordinates cannot inherit it.
	p.WeatherProvider = "nws"
	encoded, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(encoded))
}

type officeWeatherCache struct {
	ProfileKey string          `json:"profileKey"`
	VerifiedAt time.Time       `json:"verifiedAt"`
	Snapshot   WeatherSnapshot `json:"snapshot"`
}
type officeFetch func(context.Context, OfficeProfile, time.Time) (WeatherSnapshot, error)
type OfficeStore struct {
	onChange                                           func()
	successFromSaved                                   bool
	mu                                                 sync.Mutex
	path, cachePath                                    string
	profile                                            OfficeProfile
	loadErr                                            error
	generation                                         uint64
	cached                                             *WeatherSnapshot
	lastAttempt, lastSuccess, next, lastNetworkAttempt time.Time
	problem                                            string
	retries                                            int
	inFlight                                           bool
	cancel                                             context.CancelFunc
	wake                                               chan struct{}
	fetch                                              officeFetch
}

func NewOfficeStore(root string) *OfficeStore {
	s := &OfficeStore{path: filepath.Join(root, "office-location.json"), cachePath: filepath.Join(root, "weather-nws.json"), profile: DefaultOfficeProfile(), wake: make(chan struct{}, 1), fetch: NewNWSFetcher().Fetch}
	b, e := readBounded(s.path, MaxOfficeBytes)
	if errors.Is(e, os.ErrNotExist) {
		return s
	}
	if e != nil || json.Unmarshal(b, &s.profile) != nil || ValidateOfficeProfile(s.profile) != nil {
		s.loadErr = errors.New("private office profile is invalid or unreadable")
		s.profile = DefaultOfficeProfile()
		return s
	}
	s.profile = normalizedOffice(s.profile)
	s.loadCacheLocked()
	return s
}
func (s *OfficeStore) Profile() (OfficeProfile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile, s.loadErr
}
func (s *OfficeStore) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *OfficeStore) Set(p OfficeProfile) (OfficeProfile, error) {
	if e := ValidateOfficeProfile(p); e != nil {
		return OfficeProfile{}, e
	}
	p = normalizedOffice(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loadErr == nil && p == s.profile {
		return p, nil
	}
	b, e := json.Marshal(p)
	if e != nil || atomicData(s.path, b) != nil {
		return OfficeProfile{}, errors.New("private office profile could not be saved")
	}
	if s.cancel != nil {
		s.cancel()
	}
	s.profile = p
	s.loadErr = nil
	s.generation++
	s.cached = nil
	s.lastAttempt = time.Time{}
	s.lastSuccess = time.Time{}
	s.successFromSaved = false
	s.next = time.Time{}
	s.problem = ""
	s.retries = 0
	s.loadCacheLocked()
	s.signal()
	if s.onChange != nil {
		s.onChange()
	}
	return p, nil
}
func (s *OfficeStore) loadCacheLocked() {
	if s.profile.WeatherProvider != "nws" {
		return
	}
	b, e := readBounded(s.cachePath, MaxWeatherBytes*2)
	if e != nil {
		return
	}
	var cache officeWeatherCache
	if json.Unmarshal(b, &cache) != nil || cache.ProfileKey != officeKey(s.profile) || cache.VerifiedAt.IsZero() {
		return
	}
	encoded, e := json.Marshal(cache.Snapshot)
	if e != nil {
		return
	}
	valid, e := ParseWeather(encoded)
	if e != nil || valid.Synthetic || valid.Place != s.profile.City || valid.Zone != s.profile.Zone || valid.StartDate == "" {
		return
	}
	s.cached = &valid
	s.lastSuccess = cache.VerifiedAt
	s.successFromSaved = true
	s.next = cache.VerifiedAt.Add(nwsInterval)
}
func (s *OfficeStore) activeLocked() bool {
	return s.loadErr == nil && s.profile.Configured && s.profile.WeatherProvider == "nws"
}
func (s *OfficeStore) nextLocked(now time.Time) time.Time {
	next := s.next
	if !s.lastNetworkAttempt.IsZero() && !now.Before(s.lastNetworkAttempt) {
		minimum := s.lastNetworkAttempt.Add(nwsMinimumGap)
		if next.Before(minimum) {
			next = minimum
		}
	}
	return next
}
func (s *OfficeStore) Refresh(ctx context.Context, now time.Time) {
	s.mu.Lock()
	if !s.activeLocked() || s.inFlight || ctx.Err() != nil {
		s.mu.Unlock()
		return
	}
	// Clock rollback invalidates freshness and allows a new bounded check.
	if (!s.lastAttempt.IsZero() && now.Before(s.lastAttempt)) || (!s.lastSuccess.IsZero() && now.Before(s.lastSuccess)) {
		s.next = time.Time{}
	}
	if now.Before(s.nextLocked(now)) {
		s.mu.Unlock()
		return
	}
	p, generation := s.profile, s.generation
	s.inFlight = true
	s.lastAttempt = now.UTC()
	s.lastNetworkAttempt = now.UTC()
	requestCtx, cancel := context.WithTimeout(ctx, nwsRequestTimeout)
	s.cancel = cancel
	s.mu.Unlock()
	w, e := s.fetch(requestCtx, p, now)
	cancel()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inFlight = false
	s.cancel = nil
	if generation != s.generation || !s.activeLocked() {
		s.signal()
		return
	}
	if ctx.Err() != nil {
		return
	}
	if e == nil {
		data, err := json.Marshal(w)
		if err != nil {
			e = errNWSInvalid
		} else {
			verified, err := ParseWeather(data)
			if err != nil || verified.Synthetic || verified.StartDate == "" || verified.Place != p.City || verified.Zone != p.Zone || verified.IssuedAt.After(now.Add(5*time.Minute)) || (s.cached != nil && verified.IssuedAt.Before(s.cached.IssuedAt)) {
				e = errNWSInvalid
			} else {
				w = verified
				// Same verified forecast content does not rewrite the durable cache.
				status := w.Status(now)
				unchanged := s.cached != nil && status.Revision == s.cached.Status(now).Revision
				if !unchanged {
					b, err := json.Marshal(officeWeatherCache{officeKey(p), now.UTC(), w})
					if err != nil || atomicData(s.cachePath, b) != nil {
						s.problem = "nws-cache-save-failed"
						s.failLocked(now)
						return
					}
				}
				s.cached = &w
				s.lastSuccess = now.UTC()
				s.successFromSaved = false
				s.problem = ""
				s.retries = 0
				s.next = now.Add(nwsInterval)
				return
			}
		}
	}
	s.problem = nwsProblem(e)
	s.failLocked(now)
}
func (s *OfficeStore) failLocked(now time.Time) {
	if s.retries < 4 {
		s.retries++
	}
	delay := nwsRetryMin * time.Duration(1<<(s.retries-1))
	if s.retries == 4 {
		delay = nwsInterval
	}
	s.next = now.Add(delay)
}
func (s *OfficeStore) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	s.Refresh(ctx, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Refresh(ctx, time.Now())
		case <-s.wake:
			s.Refresh(ctx, time.Now())
		}
	}
}

// State reports an immutable copy of the matching NWS forecast and status.
// Manual mode is selected separately by LocalContent, not mixed with NWS.
func (s *OfficeStore) State(now time.Time) (*WeatherSnapshot, WeatherStatus, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.activeLocked() {
		return nil, WeatherStatus{}, false
	}
	status := WeatherStatus{Provider: "nws", Empty: true, Stale: true, Place: s.profile.City}
	var snapshot *WeatherSnapshot
	if s.cached != nil {
		copy := *s.cached
		copy.Days = append([]WeatherDay(nil), copy.Days...)
		for i := range copy.Days {
			d := &copy.Days[i]
			if d.HighC != nil {
				v := *d.HighC
				d.HighC = &v
			}
			if d.LowC != nil {
				v := *d.LowC
				d.LowC = &v
			}
			if d.Rain != nil {
				v := *d.Rain
				d.Rain = &v
			}
		}
		snapshot = &copy
		status = copy.Status(now)
		status.Provider = "nws"
	}
	status.Problem = s.problem
	status.LastAttempt = timePointer(s.lastAttempt)
	status.LastSuccessfulRefresh = timePointer(s.lastSuccess)
	status.LastSuccessFromSaved = s.successFromSaved
	status.Checking = s.inFlight
	if !s.inFlight {
		status.NextAttempt = timePointer(s.nextLocked(now))
	}
	if s.problem != "" || s.lastSuccess.IsZero() || now.Before(s.lastSuccess) {
		status.Stale = true
	}
	return snapshot, status, true
}
