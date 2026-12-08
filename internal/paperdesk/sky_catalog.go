package paperdesk

import (
	"bytes"
	"embed"
	"encoding/csv"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Third-party factual catalogs have their own licenses/provenance in sky_assets.
//
//go:embed sky_assets/*
var skyAssets embed.FS

type SkyStar struct {
	HIP                       int
	Name                      string
	RA, Dec, Mag, PMRA, PMDec float64
}
type boundaryRow struct {
	Lo, Hi, Dec float64
	Code        string
}
type skyEdge struct{ RA1, Dec1, RA2, Dec2 float64 }
type skyCatalog struct {
	Stars      []SkyStar
	Boundaries []boundaryRow
	Names      map[string]string
	Edges      []skyEdge
}

var skyCatalogOnce sync.Once
var loadedSkyCatalog skyCatalog
var skyCatalogError error

func catalog() (skyCatalog, error) {
	skyCatalogOnce.Do(func() { loadedSkyCatalog, skyCatalogError = loadSkyCatalog() })
	return loadedSkyCatalog, skyCatalogError
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func loadSkyCatalog() (skyCatalog, error) {
	var c skyCatalog
	b, e := skyAssets.ReadFile("sky_assets/stars.csv")
	if e != nil {
		return c, e
	}
	rows, e := csv.NewReader(bytes.NewReader(b)).ReadAll()
	if e != nil || len(rows) != 289 {
		return c, fmt.Errorf("invalid pinned bright-star catalog")
	}
	seen := map[int]bool{}
	for _, r := range rows[1:] {
		if len(r) != 7 {
			return c, fmt.Errorf("invalid catalog row")
		}
		hip, e := strconv.Atoi(r[0])
		if e != nil || hip <= 0 || seen[hip] {
			return c, fmt.Errorf("invalid catalog HIP")
		}
		seen[hip] = true
		var v [5]float64
		for i := range v {
			v[i], e = strconv.ParseFloat(r[i+2], 64)
			if e != nil || !finite(v[i]) {
				return c, fmt.Errorf("invalid catalog coordinate")
			}
		}
		if v[0] < 0 || v[0] >= 24 || v[1] < -90 || v[1] > 90 {
			return c, fmt.Errorf("coordinate outside catalog range")
		}
		c.Stars = append(c.Stars, SkyStar{hip, r[1], v[0] * 15, v[1], v[2], v[3], v[4]})
	}
	b, e = skyAssets.ReadFile("sky_assets/constellation-names.dat")
	if e != nil {
		return c, e
	}
	c.Names = map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		p := strings.SplitN(strings.TrimSpace(l), " ", 2)
		if len(p) != 2 {
			return c, fmt.Errorf("invalid IAU abbreviation")
		}
		c.Names[p[0]] = strings.TrimSpace(p[1])
	}
	if len(c.Names) != 88 {
		return c, fmt.Errorf("unexpected IAU count")
	}
	b, e = skyAssets.ReadFile("sky_assets/constellation-roman87.dat")
	if e != nil {
		return c, e
	}
	prior := 90.0
	for _, l := range strings.Split(string(b), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		var r boundaryRow
		if _, e := fmt.Sscan(l, &r.Lo, &r.Hi, &r.Dec, &r.Code); e != nil || r.Lo < 0 || r.Hi > 24 || r.Hi <= r.Lo || r.Dec > prior || r.Dec < -90 || c.Names[r.Code] == "" {
			return c, fmt.Errorf("invalid Roman boundary table")
		}
		r.Lo *= 15
		r.Hi *= 15
		prior = r.Dec
		c.Boundaries = append(c.Boundaries, r)
	}
	if len(c.Boundaries) != 357 {
		return c, fmt.Errorf("unexpected Roman row count %d", len(c.Boundaries))
	}
	c.Edges = c.boundaryEdges()
	return c, nil
}
func wraps(v float64) float64 {
	v = math.Mod(v, 360)
	if v < 0 {
		v += 360
	}
	return v
}
func julianDate(t time.Time) float64 {
	return 2440587.5 + float64(t.Unix())/86400 + float64(t.Nanosecond())/86400e9
}

const j2000 = 2451545.0
const b1875 = 2405889.25855

func precess(ra, dec, fromJD, toJD float64) (float64, float64) {
	// IAU 1976 Lieske angles, mean equator/equinox (degrees). Suitable for
	// display-scale positions in this limited 1970–2100 observation range.
	T := (fromJD - j2000) / 36525
	t := (toJD - fromJD) / 36525
	common := (2306.2181 + 1.39656*T - .000139*T*T) * t
	zeta := (common + (.30188-.000344*T)*t*t + .017998*t*t*t) / 3600 * radians
	z := (common + (1.09468+.000066*T)*t*t + .018203*t*t*t) / 3600 * radians
	theta := ((2004.3109-.85330*T-.000217*T*T)*t + (-.42665-.000217*T)*t*t - .041833*t*t*t) / 3600 * radians
	a, d := ra*radians, dec*radians
	A := math.Cos(d) * math.Sin(a+zeta)
	B := math.Cos(theta)*math.Cos(d)*math.Cos(a+zeta) - math.Sin(theta)*math.Sin(d)
	C := math.Sin(theta)*math.Cos(d)*math.Cos(a+zeta) + math.Cos(theta)*math.Sin(d)
	return wraps((math.Atan2(A, B) + z) / radians), math.Asin(math.Max(-1, math.Min(1, C))) / radians
}
func starICRF(s SkyStar, jd float64) (float64, float64) {
	a, d := s.RA*radians, s.Dec*radians
	years := (jd - j2000) / 365.25
	k := years * radians / 3600000
	x := math.Cos(d)*math.Cos(a) + k*(-s.PMRA*math.Sin(a)-s.PMDec*math.Sin(d)*math.Cos(a))
	y := math.Cos(d)*math.Sin(a) + k*(s.PMRA*math.Cos(a)-s.PMDec*math.Sin(d)*math.Sin(a))
	z := math.Sin(d) + k*s.PMDec*math.Cos(d)
	return wraps(math.Atan2(y, x) / radians), math.Atan2(z, math.Hypot(x, y)) / radians
}
func sidereal(jd, lon float64) float64 {
	d := jd - j2000
	T := d / 36525
	return wraps(280.46061837 + 360.98564736629*d + .000387933*T*T - T*T*T/38710000 + lon)
}

type Horizontal struct{ Az, Alt float64 }

func equatorialHorizontal(ra, dec, latitude, lst float64) Horizontal {
	h := (lst - ra) * radians
	d := dec * radians
	lat := latitude * radians
	east := -math.Cos(d) * math.Sin(h)
	north := math.Sin(d)*math.Cos(lat) - math.Cos(d)*math.Cos(h)*math.Sin(lat)
	up := math.Sin(d)*math.Sin(lat) + math.Cos(d)*math.Cos(h)*math.Cos(lat)
	return Horizontal{wraps(math.Atan2(east, north) / radians), math.Asin(math.Max(-1, math.Min(1, up))) / radians}
}
func starHorizontal(s SkyStar, t time.Time, lat, lon float64) Horizontal {
	jd := julianDate(t)
	a, d := starICRF(s, jd)
	ra, dec := precess(a, d, j2000, jd)
	return equatorialHorizontal(ra, dec, lat, sidereal(jd, lon))
}
func (c skyCatalog) constellationB1875(ra, dec float64) string {
	ra = wraps(ra)
	for _, r := range c.Boundaries {
		if dec >= r.Dec && ra >= r.Lo && ra < r.Hi {
			return r.Code
		}
	}
	return ""
}
func (c skyCatalog) constellationICRF(ra, dec float64) string {
	a, d := precess(ra, dec, j2000, b1875)
	return c.constellationB1875(a, d)
}

// Construct true meridian/parallel segments from the independent Roman
// lookup table: adjacent cells of different IAU region define an edge.
// We use cell midpoints only to determine which side belongs to which region.
func (c skyCatalog) boundaryEdges() []skyEdge {
	ra := []float64{0, 360}
	dec := []float64{-90, 90}
	for _, r := range c.Boundaries {
		ra = append(ra, r.Lo, r.Hi)
		dec = append(dec, r.Dec)
	}
	slices.Sort(ra)
	ra = slices.Compact(ra)
	slices.Sort(dec)
	dec = slices.Compact(dec)
	nr, nd := len(ra)-1, len(dec)-1
	cells := make([]string, nr*nd)
	for y := 0; y < nd; y++ {
		for x := 0; x < nr; x++ {
			cells[y*nr+x] = c.constellationB1875((ra[x]+ra[x+1])/2, (dec[y]+dec[y+1])/2)
		}
	}
	var out []skyEdge
	for y := 1; y < nd; y++ {
		for x := 0; x < nr; {
			if cells[(y-1)*nr+x] == cells[y*nr+x] {
				x++
				continue
			}
			first := x
			for x < nr && cells[(y-1)*nr+x] != cells[y*nr+x] {
				x++
			}
			out = append(out, skyEdge{ra[first], dec[y], ra[x], dec[y]})
		}
	}
	for x := 0; x < nr; x++ {
		prev := (x + nr - 1) % nr
		for y := 0; y < nd; {
			if cells[y*nr+prev] == cells[y*nr+x] {
				y++
				continue
			}
			first := y
			for y < nd && cells[y*nr+prev] != cells[y*nr+x] {
				y++
			}
			out = append(out, skyEdge{ra[x], dec[first], ra[x], dec[y]})
		}
	}
	return out
}

// Azimuthal equidistant overhead chart, east on the left as seen looking up.
func projectSky(p Horizontal, cx, cy, radius float64) (float64, float64, bool) {
	if !finite(p.Alt) || !finite(p.Az) || p.Alt < 0 || p.Alt > 90 {
		return 0, 0, false
	}
	r := (90 - p.Alt) / 90 * radius
	a := p.Az * radians
	return cx - r*math.Sin(a), cy - r*math.Cos(a), true
}
