package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxWeatherBytes = 32 << 10
const WeatherStaleAfter = 12 * time.Hour

type WeatherDay struct {
	Date  string   `json:"date"`
	HighC *float64 `json:"highC"`
	LowC  *float64 `json:"lowC"`
	Rain  *int     `json:"rainPercent"`
	Theme string   `json:"theme,omitempty"`
}
type WeatherSnapshot struct {
	Version   int          `json:"version"`
	Place     string       `json:"place"`
	Zone      string       `json:"zone"`
	IssuedAt  time.Time    `json:"issuedAt"`
	StartDate string       `json:"startDate,omitempty"`
	Synthetic bool         `json:"synthetic"`
	Days      []WeatherDay `json:"days"`
}
type WeatherStatus struct {
	LastSuccessFromSaved  bool       `json:"lastSuccessFromSaved,omitempty"`
	Checking              bool       `json:"checking,omitempty"`
	Provider              string     `json:"provider,omitempty"`
	Problem               string     `json:"problem,omitempty"`
	LastAttempt           *time.Time `json:"lastAttempt,omitempty"`
	LastSuccessfulRefresh *time.Time `json:"lastSuccessfulRefresh,omitempty"`
	NextAttempt           *time.Time `json:"nextAttempt,omitempty"`
	Revision              string     `json:"revision,omitempty"`
	Available             bool       `json:"available"`
	Stale                 bool       `json:"stale"`
	Empty                 bool       `json:"empty"`
	Synthetic             bool       `json:"synthetic"`
	IssuedAt              *time.Time `json:"issuedAt,omitempty"`
	Place                 string     `json:"place,omitempty"`
	Zone                  string     `json:"zone,omitempty"`
}

func ParseWeather(data []byte) (WeatherSnapshot, error) {
	var w WeatherSnapshot
	if len(data) > MaxWeatherBytes || !utf8.Valid(data) {
		return w, errors.New("forecast must be UTF-8 and at most 32 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return w, errors.New("invalid forecast JSON")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return w, errors.New("expected one forecast object")
	}
	if w.Version != 1 || strings.TrimSpace(w.Place) == "" || utf8.RuneCountInString(w.Place) > 32 || w.IssuedAt.IsZero() || w.IssuedAt.Year() < 1970 || w.IssuedAt.Year() > 2100 {
		return w, errors.New("forecast needs version 1, a place (1–32 characters) and an RFC3339 issue timestamp")
	}
	for _, r := range w.Place {
		if unicode.IsControl(r) {
			return w, errors.New("place must contain no control characters")
		}
	}
	loc, e := calendarZone(w.Zone)
	if e != nil {
		return w, errors.New("forecast requires an explicit IANA timezone")
	}
	if len(w.Days) > 7 {
		return w, errors.New("forecast may contain up to seven days")
	}
	start, e := w.startDay(loc)
	if e != nil {
		return w, e
	}
	for i, day := range w.Days {
		if day.Date != start.AddDate(0, 0, i).Format("2006-01-02") {
			return w, errors.New("forecast dates must be consecutive starting on the issue date in the specified zone")
		}
		for _, v := range []*float64{day.HighC, day.LowC} {
			if v != nil && (*v < -100 || *v > 70) {
				return w, errors.New("temperature outside supported range")
			}
		}
		if day.HighC != nil && day.LowC != nil && *day.HighC < *day.LowC {
			return w, errors.New("high temperature cannot be below low")
		}
		if !weatherThemeKnown(day.Theme) {
			return w, errors.New("forecast theme must be clear, wind, rain, snow or omitted")
		}
		if day.Rain != nil && (*day.Rain < 0 || *day.Rain > 100) {
			return w, errors.New("rain probability must be 0–100 or null")
		}
	}
	return w, nil
}

// Explicit startDate permits provider forecast windows that begin the day
// after issuance. Manual snapshots without it retain the original schema.
func (w WeatherSnapshot) startDay(loc *time.Location) (time.Time, error) {
	issueDate := w.IssuedAt.In(loc).Format("2006-01-02")
	issue, e := time.Parse("2006-01-02", issueDate)
	if e != nil {
		return time.Time{}, e
	}
	if w.StartDate == "" {
		return issue, nil
	}
	start, e := time.Parse("2006-01-02", w.StartDate)
	if e != nil || start.Before(issue) || start.After(issue.AddDate(0, 0, 7)) {
		return time.Time{}, errors.New("forecast start date must be within seven civil days after issuance")
	}
	return start, nil
}
func (w WeatherSnapshot) Status(now time.Time) WeatherStatus {
	loc, _ := calendarZone(w.Zone)
	if loc == nil {
		return WeatherStatus{Empty: true}
	}
	start, e := w.startDay(loc)
	stale := e != nil || now.Before(w.IssuedAt) || now.Sub(w.IssuedAt) >= WeatherStaleAfter || now.In(loc).Format("2006-01-02") != start.Format("2006-01-02")
	empty := true
	for _, day := range w.Days {
		if day.HighC != nil || day.LowC != nil || day.Rain != nil || day.Theme != "" {
			empty = false
			break
		}
	}
	encoded, _ := json.Marshal(w)
	return WeatherStatus{Revision: fmt.Sprintf("%x", sha256.Sum256(encoded)), Available: true, Stale: stale, Empty: empty, Synthetic: w.Synthetic, IssuedAt: timePointer(w.IssuedAt), Place: w.Place, Zone: w.Zone}
}

type WeatherStore struct {
	path string
	mu   sync.Mutex
}

func NewWeatherStore(path string) *WeatherStore { return &WeatherStore{path: path} }
func (s *WeatherStore) Import(data []byte, now time.Time) (WeatherStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, e := ParseWeather(data)
	if e != nil {
		return WeatherStatus{}, e
	}
	if e = atomicData(s.path, data); e != nil {
		return WeatherStatus{}, errors.New("forecast could not be saved")
	}
	return w.Status(now), nil
}
func (s *WeatherStore) Snapshot() (*WeatherSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, e := readBounded(s.path, MaxWeatherBytes)
	if errors.Is(e, os.ErrNotExist) {
		return nil, nil
	}
	if e != nil {
		return nil, fmt.Errorf("stored forecast unavailable")
	}
	w, e := ParseWeather(b)
	if e != nil {
		return nil, errors.New("stored forecast invalid")
	}
	return &w, nil
}
func (s *WeatherStore) Status(now time.Time) (WeatherStatus, error) {
	w, e := s.Snapshot()
	if w == nil {
		return WeatherStatus{Empty: true}, e
	}
	return w.Status(now), e
}
