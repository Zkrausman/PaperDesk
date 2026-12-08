package paperdesk

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const jplEndpoint = "https://ssd.jpl.nasa.gov/api/horizons.api"
const usnoEndpoint = "https://aa.usno.navy.mil/api/rstt/oneday"
const maxSkyResponse = 256 << 10
const skyRequestTimeout = 12 * time.Second
const skyTotalTimeout = 125 * time.Second

var errSkyUnavailable = errors.New("provider-unavailable")
var errSkyRate = errors.New("provider-rate-limited")
var errSkyInvalid = errors.New("invalid-provider-data")
var errSkyVersion = errors.New("unsupported-provider-version")

type skyTarget struct {
	ID   int
	Name string
}

var skyTargets = []skyTarget{{10, "Sun"}, {301, "Moon"}, {199, "Mercury"}, {299, "Venus"}, {499, "Mars"}, {599, "Jupiter"}, {699, "Saturn"}, {799, "Uranus"}, {899, "Neptune"}}

type SkyBody struct {
	ID  int      `json:"id"`
	RA  float64  `json:"ra"`
	Dec float64  `json:"dec"`
	Az  float64  `json:"az"`
	Alt float64  `json:"alt"`
	Mag *float64 `json:"mag,omitempty"`
}
type SkyDaily struct {
	Sunrise    string `json:"sunrise,omitempty"`
	Sunset     string `json:"sunset,omitempty"`
	CivilStart string `json:"civilStart,omitempty"`
	CivilEnd   string `json:"civilEnd,omitempty"`
	Moonrise   string `json:"moonrise,omitempty"`
	Moonset    string `json:"moonset,omitempty"`
	MoonPhase  string `json:"moonPhase,omitempty"`
	MoonIllum  *int   `json:"moonIllum,omitempty"`
	SunNote    string `json:"sunNote,omitempty"`
	MoonNote   string `json:"moonNote,omitempty"`
}
type SkyQuery struct {
	City, Zone, Date, LocalTime string
	Lat, Lon                    float64
	At                          time.Time
}
type skyProviderResult struct {
	Daily           *SkyDaily
	Bodies          []SkyBody
	USNOErr, JPLErr error
}
type SkyFetcher struct{ client *http.Client }

func NewSkyFetcher() *SkyFetcher {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	return &SkyFetcher{client: &http.Client{Transport: tr, Timeout: skyRequestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (n *SkyFetcher) get(ctx context.Context, endpoint string, params url.Values, agent string, dst any) error {
	if endpoint != usnoEndpoint && endpoint != jplEndpoint {
		return errSkyInvalid
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if e != nil {
		return errSkyInvalid
	}
	req.Header.Set("User-Agent", agent)
	req.Header.Set("Accept", "application/json")
	r, e := n.client.Do(req)
	if e != nil {
		return errSkyUnavailable
	}
	defer r.Body.Close()
	if r.StatusCode == 429 {
		return errSkyRate
	}
	if r.StatusCode != 200 {
		return errSkyUnavailable
	}
	if r.ContentLength > maxSkyResponse {
		return errSkyInvalid
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, maxSkyResponse+1))
	if e != nil {
		return errSkyUnavailable
	}
	if len(b) > maxSkyResponse {
		return errSkyInvalid
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if d.Decode(dst) != nil {
		return errSkyInvalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errSkyInvalid
	}
	return nil
}
func (n *SkyFetcher) Fetch(ctx context.Context, q SkyQuery, contact string, needUSNO, needJPL bool) skyProviderResult {
	var result skyProviderResult
	ctx, cancel := context.WithTimeout(ctx, skyTotalTimeout)
	defer cancel()
	if needUSNO {
		result.Daily, result.USNOErr = n.daily(ctx, q)
	}
	if needJPL {
		if !validJPLContact(contact) {
			result.JPLErr = errSkyInvalid
			return result
		}
		// JPL fair-use policy: strictly sequential, one exact time per target,
		// no further requests in this group after failure or rate limiting.
		for _, target := range skyTargets {
			body, e := n.body(ctx, q, contact, target)
			if e != nil {
				result.JPLErr = e
				result.Bodies = nil
				break
			}
			result.Bodies = append(result.Bodies, body)
		}
	}
	return result
}
func quoteJPL(s string) string { return "'" + s + "'" }
func (n *SkyFetcher) body(ctx context.Context, q SkyQuery, contact string, target skyTarget) (SkyBody, error) {
	p := url.Values{"format": {"json"}, "COMMAND": {quoteJPL(strconv.Itoa(target.ID))}, "OBJ_DATA": {"'NO'"}, "MAKE_EPHEM": {"'YES'"}, "EPHEM_TYPE": {"'OBSERVER'"}, "CENTER": {"'coord@399'"}, "COORD_TYPE": {"'GEODETIC'"}, "SITE_COORD": {quoteJPL(fmt.Sprintf("%.2f,%.2f,0", q.Lon, q.Lat))}, "TLIST": {quoteJPL(q.At.UTC().Format("2006-01-02 15:04:05"))}, "TIME_TYPE": {"'UT'"}, "QUANTITIES": {"'1,4,9'"}, "CSV_FORMAT": {"'YES'"}, "ANG_FORMAT": {"'DEG'"}, "APPARENT": {"'AIRLESS'"}, "TIME_DIGITS": {"'FRACSEC'"}, "ELEV_CUT": {"'-90'"}}
	var data struct {
		Signature struct{ Source, Version string } `json:"signature"`
		Result    string                           `json:"result"`
		Error     string                           `json:"error"`
	}
	e := n.get(ctx, jplEndpoint, p, "PaperDesk/0.12 (contact: "+contact+")", &data)
	if e != nil {
		return SkyBody{}, e
	}
	if data.Signature.Source != "NASA/JPL Horizons API" || data.Error != "" {
		return SkyBody{}, errSkyInvalid
	}
	// Documented 1.3 and independently inspected live 1.2 both use this
	// observer CSV layout; every header, target, site and timestamp is verified.
	if data.Signature.Version != "1.2" && data.Signature.Version != "1.3" {
		return SkyBody{}, errSkyVersion
	}
	return parseJPLRow(data.Result, q, target)
}
func parseJPLRow(text string, q SkyQuery, target skyTarget) (SkyBody, error) {
	validTarget, validCenter, validSite, validColumns := false, false, false, false
	inTable, closed := false, false
	var rows []string
	for _, line := range strings.Split(text, "\n") {
		l := strings.TrimSpace(line)
		if strings.HasPrefix(l, "Target body name:") {
			validTarget = strings.Contains(l, fmt.Sprintf("%s (%d)", target.Name, target.ID))
		}
		if strings.HasPrefix(l, "Center body name:") {
			validCenter = strings.Contains(l, "Earth (399)")
		}
		if strings.HasPrefix(l, "Center geodetic") {
			_, tail, ok := strings.Cut(l, ":")
			if ok {
				var lon, lat, alt float64
				_, e := fmt.Sscanf(strings.ReplaceAll(strings.Split(tail, "{")[0], ",", " "), "%f %f %f", &lon, &lat, &alt)
				validSite = e == nil && math.Abs(math.Mod(lon-q.Lon+540, 360)-180) < .005 && math.Abs(lat-q.Lat) < .005 && math.Abs(alt) < .001
			}
		}
		if strings.Contains(l, "Date__(UT)") && strings.Contains(l, "R.A._(ICRF)") && strings.Contains(l, "DEC_(ICRF)") && strings.Contains(l, "Azi_(a-app)") && strings.Contains(l, "Elev_(a-app)") && strings.Contains(l, "APmag") {
			validColumns = true
		}
		if l == "$$SOE" {
			if inTable || closed {
				return SkyBody{}, errSkyInvalid
			}
			inTable = true
			continue
		}
		if l == "$$EOE" {
			if !inTable {
				return SkyBody{}, errSkyInvalid
			}
			inTable = false
			closed = true
			continue
		}
		if inTable && l != "" {
			rows = append(rows, l)
		}
	}
	if !validTarget || !validCenter || !validSite || !validColumns || !closed || len(rows) != 1 {
		return SkyBody{}, errSkyInvalid
	}
	record, e := csv.NewReader(strings.NewReader(rows[0])).Read()
	if e != nil || len(record) != 10 || strings.TrimSpace(record[9]) != "" {
		return SkyBody{}, errSkyInvalid
	}
	stamp := strings.TrimSpace(record[0])
	var t time.Time
	for _, layout := range []string{"2006-Jan-02 15:04:05.000", "2006-Jan-02 15:04:05", "2006-Jan-02 15:04"} {
		t, e = time.Parse(layout, stamp)
		if e == nil {
			break
		}
	}
	if e != nil || math.Abs(t.Sub(q.At.UTC()).Seconds()) > 1 {
		return SkyBody{}, errSkyInvalid
	}
	v := [4]float64{}
	for i := range v {
		v[i], e = strconv.ParseFloat(strings.TrimSpace(record[i+3]), 64)
		if e != nil || !finite(v[i]) {
			return SkyBody{}, errSkyInvalid
		}
	}
	b := SkyBody{ID: target.ID, RA: v[0], Dec: v[1], Az: v[2], Alt: v[3]}
	mag := strings.TrimSpace(record[7])
	if mag != "n.a." && mag != "" {
		m, e := strconv.ParseFloat(mag, 64)
		if e != nil || !finite(m) {
			return SkyBody{}, errSkyInvalid
		}
		b.Mag = &m
	}
	if !validSkyBody(b) {
		return SkyBody{}, errSkyInvalid
	}
	return b, nil
}
func validSkyBody(b SkyBody) bool {
	return finite(b.RA) && b.RA >= 0 && b.RA <= 360 && finite(b.Dec) && math.Abs(b.Dec) <= 90 && finite(b.Az) && b.Az >= 0 && b.Az <= 360 && finite(b.Alt) && math.Abs(b.Alt) <= 90 && (b.Mag == nil || finite(*b.Mag) && *b.Mag >= -40 && *b.Mag <= 40)
}
func validSkyBodies(bodies []SkyBody) bool {
	if len(bodies) != len(skyTargets) {
		return false
	}
	for i, b := range bodies {
		if b.ID != skyTargets[i].ID || !validSkyBody(b) {
			return false
		}
	}
	return true
}

type usnoPhen struct {
	Phen string  `json:"phen"`
	Time *string `json:"time"`
}
type usnoDay struct {
	API      string          `json:"apiversion"`
	Error    json.RawMessage `json:"error"`
	Geometry struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		Data struct {
			Day   int        `json:"day"`
			Month int        `json:"month"`
			Year  int        `json:"year"`
			TZ    float64    `json:"tz"`
			Phase string     `json:"curphase"`
			Illum string     `json:"fracillum"`
			Sun   []usnoPhen `json:"sundata"`
			Moon  []usnoPhen `json:"moondata"`
		} `json:"data"`
	} `json:"properties"`
}

func (n *SkyFetcher) daily(ctx context.Context, q SkyQuery) (*SkyDaily, error) {
	loc, e := calendarZone(q.Zone)
	if e != nil {
		return nil, errSkyInvalid
	}
	_, offset := q.At.In(loc).Zone()
	p := url.Values{"date": {q.Date}, "coords": {fmt.Sprintf("%.2f,%.2f", q.Lat, q.Lon)}, "tz": {strconv.FormatFloat(float64(offset)/3600, 'f', -1, 64)}}
	var raw usnoDay
	if e = n.get(ctx, usnoEndpoint, p, "PaperDesk/0.12", &raw); e != nil {
		return nil, e
	}
	return raw.snapshot(q, loc, offset)
}
func (u usnoDay) snapshot(q SkyQuery, loc *time.Location, offset int) (*SkyDaily, error) {
	if u.API != "4.0.1" {
		return nil, errSkyVersion
	}
	if len(u.Error) > 0 && string(u.Error) != "null" && string(u.Error) != "false" {
		return nil, errSkyInvalid
	}
	d := u.Properties.Data
	date, e := time.Parse("2006-01-02", q.Date)
	if e != nil || d.Day != date.Day() || d.Month != int(date.Month()) || d.Year != date.Year() || math.Abs(d.TZ-float64(offset)/3600) > .001 || len(u.Geometry.Coordinates) < 2 || math.Abs(u.Geometry.Coordinates[0]-q.Lon) > .005 || math.Abs(u.Geometry.Coordinates[1]-q.Lat) > .005 || len(d.Sun) == 0 || len(d.Sun) > 12 || len(d.Moon) == 0 || len(d.Moon) > 12 {
		return nil, errSkyInvalid
	}
	out := &SkyDaily{}
	allowedPhase := map[string]bool{"New Moon": true, "Waxing Crescent": true, "First Quarter": true, "Waxing Gibbous": true, "Full Moon": true, "Waning Gibbous": true, "Third Quarter": true, "Last Quarter": true, "Waning Crescent": true}
	if d.Phase != "" {
		if !allowedPhase[d.Phase] {
			return nil, errSkyInvalid
		}
		out.MoonPhase = d.Phase
	}
	if d.Illum != "" {
		if !strings.HasSuffix(d.Illum, "%") {
			return nil, errSkyInvalid
		}
		v, e := strconv.Atoi(strings.TrimSuffix(d.Illum, "%"))
		if e != nil || v < 0 || v > 100 {
			return nil, errSkyInvalid
		}
		out.MoonIllum = &v
	}
	convert := func(s *string) (string, error) {
		if s == nil || *s == "" {
			return "", nil
		}
		t, e := time.Parse("15:04", *s)
		if e != nil {
			return "", errSkyInvalid
		}
		fixed := time.Date(date.Year(), date.Month(), date.Day(), t.Hour(), t.Minute(), 0, 0, time.FixedZone("USNO", offset)).In(loc)
		if fixed.Format("2006-01-02") != q.Date {
			return "", nil
		}
		return fixed.Format("15:04"), nil
	}
	parse := func(phen []usnoPhen, sun bool) error {
		seen := map[string]bool{}
		for _, p := range phen {
			if seen[p.Phen] {
				return errSkyInvalid
			}
			seen[p.Phen] = true
			t, e := convert(p.Time)
			if e != nil {
				return e
			}
			switch p.Phen {
			case "Rise":
				if sun {
					out.Sunrise = t
				} else {
					out.Moonrise = t
				}
			case "Set":
				if sun {
					out.Sunset = t
				} else {
					out.Moonset = t
				}
			case "Begin Civil Twilight":
				if sun {
					out.CivilStart = t
				}
			case "End Civil Twilight":
				if sun {
					out.CivilEnd = t
				}
			default:
				// Polar notes are explicit provider descriptors, not inferred times.
				lower := strings.ToLower(p.Phen)
				var note string
				if strings.Contains(lower, "above") {
					note = "Above horizon/limit"
				}
				if strings.Contains(lower, "below") {
					note = "Below horizon/limit"
				}
				if note != "" {
					if sun {
						out.SunNote = note
					} else {
						out.MoonNote = note
					}
				}
			}
		}
		return nil
	}
	if parse(d.Sun, true) != nil || parse(d.Moon, false) != nil || !validSkyDaily(out) {
		return nil, errSkyInvalid
	}
	return out, nil
}
func validSkyDaily(d *SkyDaily) bool {
	if d == nil {
		return false
	}
	for _, s := range []string{d.Sunrise, d.Sunset, d.CivilStart, d.CivilEnd, d.Moonrise, d.Moonset} {
		if s != "" {
			if _, e := time.Parse("15:04", s); e != nil {
				return false
			}
		}
	}
	return d.MoonIllum == nil || *d.MoonIllum >= 0 && *d.MoonIllum <= 100
}
func skyProblem(e error) string {
	for _, known := range []error{errSkyUnavailable, errSkyRate, errSkyInvalid, errSkyVersion} {
		if errors.Is(e, known) {
			return known.Error()
		}
	}
	if e == nil {
		return ""
	}
	return errSkyUnavailable.Error()
}
