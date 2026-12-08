package paperdesk

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

func validateSky(s Scene) error {
	if s.SkyView != "" && (s.Kind != "astronomy" || s.SkyView != "tonight" && s.SkyView != "approximate") {
		return errors.New("invalid astronomy view")
	}
	active := s.SkyLatitude != nil || s.SkyLongitude != nil || s.SkyZone != ""
	if s.Kind != "astronomy" && (active || s.SkyDate != "") {
		return errors.New("sky settings require an astronomy page")
	}
	if active {
		if s.SkyLatitude == nil || s.SkyLongitude == nil {
			return errors.New("both explicit latitude and longitude are required")
		}
		lat, lon := *s.SkyLatitude, *s.SkyLongitude
		if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 || math.IsNaN(lon) || math.IsInf(lon, 0) || lon < -180 || lon > 180 {
			return errors.New("latitude must be -90 to 90 and longitude -180 to 180")
		}
		if _, e := calendarZone(s.SkyZone); e != nil {
			return errors.New("location requires an explicit IANA timezone")
		}
	}
	if s.SkyDate != "" {
		d, e := time.Parse("2006-01-02", s.SkyDate)
		if e != nil || d.Year() < 1970 || d.Year() > 2100 {
			return errors.New("sky date must be YYYY-MM-DD in 1970–2100")
		}
	}
	return nil
}

const radians = math.Pi / 180

// NOAA GML fractional year, equation of time and declination approximation:
// https://gml.noaa.gov/grad/solcalc/solareqns.PDF. Evaluate in UTC so offset
// transitions do not alter the physical hour angle.
func solarAbove(t time.Time, lat, lon float64) bool {
	u := t.UTC()
	year := float64(time.Date(u.Year(), 12, 31, 0, 0, 0, 0, time.UTC).YearDay())
	hour := float64(u.Hour()) + float64(u.Minute())/60 + float64(u.Second())/3600
	g := 2 * math.Pi / year * (float64(u.YearDay()-1) + (hour-12)/24)
	eq := 229.18 * (.000075 + .001868*math.Cos(g) - .032077*math.Sin(g) - .014615*math.Cos(2*g) - .040849*math.Sin(2*g))
	decl := .006918 - .399912*math.Cos(g) + .070257*math.Sin(g) - .006758*math.Cos(2*g) + .000907*math.Sin(2*g) - .002697*math.Cos(3*g) + .00148*math.Sin(3*g)
	ha := (hour*60+eq+4*lon)/4 - 180
	cosZen := math.Sin(lat*radians)*math.Sin(decl) + math.Cos(lat*radians)*math.Cos(decl)*math.Cos(ha*radians)
	return cosZen >= math.Cos(90.833*radians)
}

type SunDay struct {
	Rise, Set *time.Time
	State     string
}

// Sample the actual local civil-day interval, including 23/25-hour DST
// days. One-minute steps and bisection resolve normal crossings; very brief
// grazing-horizon events may be missed. The model assumes a flat horizon.
func sunDay(day time.Time, lat, lon float64) SunDay {
	// Search from civil noon rather than constructing midnight directly:
	// some zones move their clocks at midnight.
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	date := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	start := civilBoundary(noon, date.Format("2006-01-02"))
	end := civilBoundary(noon.Add(24*time.Hour), date.AddDate(0, 0, 1).Format("2006-01-02"))
	previous := start
	above := solarAbove(start, lat, lon)
	result := SunDay{}
	initial := above
	for t := start.Add(time.Minute); !t.After(end); t = t.Add(time.Minute) {
		next := solarAbove(t, lat, lon)
		if next != above {
			lo, hi := previous, t
			for hi.Sub(lo) > time.Second {
				mid := lo.Add(hi.Sub(lo) / 2)
				if solarAbove(mid, lat, lon) == above {
					lo = mid
				} else {
					hi = mid
				}
			}
			event := hi.In(day.Location())
			if event.Before(end) {
				if next && result.Rise == nil {
					result.Rise = &event
				} else if !next && result.Set == nil {
					result.Set = &event
				}
			}
		}
		previous = t
		above = next
	}
	if result.Rise == nil && result.Set == nil {
		if initial {
			result.State = "SUN ABOVE HORIZON ALL DAY"
		} else {
			result.State = "SUN BELOW HORIZON ALL DAY"
		}
	} else if result.Rise == nil || result.Set == nil {
		result.State = "ONE HORIZON CROSSING"
	} else {
		result.State = "APPROXIMATE LOCAL TIMES"
	}
	return result
}

// Find the first second of the civil date. The nearby noon anchors
// the search through standard DST transitions and skipped midnights.
func civilBoundary(noon time.Time, date string) time.Time {
	loc := noon.Location()
	lo := noon.Add(-36 * time.Hour).Truncate(time.Second)
	hi := noon.Add(36 * time.Hour).Truncate(time.Second)
	for hi.Sub(lo) > time.Second {
		mid := lo.Add((hi.Sub(lo) / 2).Truncate(time.Second))
		if mid.In(loc).Format("2006-01-02") < date {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

type MoonDay struct {
	Fraction, Illumination float64
	Phase                  string
}

// Mean synodic month, referenced to a known new moon. This is an
// illustrative mean-cycle estimate, not a precision lunar ephemeris.
func moonAt(t time.Time) MoonDay {
	const period = 29.530588853
	epoch := time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)
	phase := math.Mod(t.Sub(epoch).Hours()/24/period, 1)
	if phase < 0 {
		phase++
	}
	name := "Waning crescent"
	switch {
	case phase < .03 || phase > .97:
		name = "New moon"
	case phase < .22:
		name = "Waxing crescent"
	case phase < .28:
		name = "First quarter"
	case phase < .47:
		name = "Waxing gibbous"
	case phase < .53:
		name = "Full moon"
	case phase < .72:
		name = "Waning gibbous"
	case phase < .78:
		name = "Last quarter"
	}
	return MoonDay{phase, (1 - math.Cos(2*math.Pi*phase)) / 2, name}
}
func skyDay(s Scene, now time.Time) (time.Time, error) {
	loc := time.UTC
	if s.SkyZone != "" {
		var e error
		loc, e = calendarZone(s.SkyZone)
		if e != nil {
			return time.Time{}, e
		}
	}
	if s.SkyDate != "" {
		d, e := time.Parse("2006-01-02", s.SkyDate)
		if e != nil {
			return time.Time{}, e
		}
		d = time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc)
		if d.Format("2006-01-02") != s.SkyDate {
			return time.Time{}, errors.New("civil date unavailable in timezone")
		}
		return d, nil
	}
	return now.In(loc), nil
}
func RenderAstronomy(s Scene, now time.Time) (string, error) { return renderAstronomy(s, now, "") }
func renderAstronomy(s Scene, now time.Time, city string) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "astronomy" {
		return "", errors.New("astronomy page required")
	}
	day, e := skyDay(s, now)
	if e != nil {
		return "", e
	}
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, day.Location())
	moon := moonAt(noon)
	zone := s.SkyZone
	if zone == "" {
		zone = "UTC (no location)"
	}
	times := SunDay{State: "LOCATION NOT SET"}
	if s.SkyLatitude != nil {
		times = sunDay(day, *s.SkyLatitude, *s.SkyLongitude)
	}
	var b strings.Builder
	officeStart(&b, s, "Illustrative sky with approximate lunar phase and estimated local sunrise or sunset. Not an actual sky map.")
	if s.ShowHeader {
		rect(&b, 0, 0, 800, 9, s.Accent)
		label(&b, 32, 39, s.Accent, "start", "ASTRONOMY")
	}
	label(&b, 768, 39, black, "end", day.Format("02 Jan 2006")+"  ·  "+zone)

	officeText(&b, 32, 94, titleFontSize(s.Title), black, "start", "Georgia,serif", s.Title)
	line(&b, 32, 112, 768, 112, 2, black)
	if s.themeActive {
		b.WriteString(`<g data-art="true">`)
	}
	rect(&b, 32, 131, 400, 282, blue)
	// Stylized abstract scene. Star positions and disk orientation are not
	// coordinates or actual apparent orientation from the selected observer.
	circle(&b, 230, 243, 77, black)
	if moon.Illumination > 0.002 {
		// The illuminated crescent/gibbous silhouette follows the projected
		// hemisphere. An ellipse models the terminator, horizontal flip is schematic.
		rx := 77 * math.Abs(math.Cos(2*math.Pi*moon.Fraction))
		sweep := 1
		if moon.Fraction > .5 {
			sweep = 0
		}
		other := 1 - sweep
		if moon.Illumination > .5 {
			other = sweep
		}
		fmt.Fprintf(&b, `<path d="M230 166 A77 77 0 0 %d 230 320 A%.2f 77 0 0 %d 230 166Z" fill="%s"/>`, sweep, rx, other, yellow)
	}
	for i := 0; i < 24; i++ {
		x := 47 + (i*73)%370
		y := 147 + (i*43)%135
		if (x-230)*(x-230)+(y-243)*(y-243) > 85*85 {
			circle(&b, x, y, 1+i%2, white)
		}
	}
	b.WriteString(`<path d="M32 363L110 302L157 353L205 316L278 372L344 322L432 367V413H32Z" fill="#588469"/><path d="M32 390Q140 353 235 391T432 383V413H32Z" fill="#20201E"/>`)
	label(&b, 48, 399, white, "start", "STYLIZED SKY  ·  NOT A STAR MAP")
	if s.themeActive {
		b.WriteString("</g>")
	}
	label(&b, 458, 153, s.Accent, "start", "LUNAR PHASE  /  ESTIMATE")
	officeText(&b, 458, 191, 28, black, "start", "Georgia,serif", moon.Phase)
	officeText(&b, 458, 225, 17, black, "start", "Arial,sans-serif", fmt.Sprintf("About %d%% illuminated", int(math.Round(100*moon.Illumination))))
	line(&b, 458, 245, 768, 245, 1, black)
	format := func(t *time.Time) string {
		if t == nil {
			return "—"
		}
		round := t.Round(time.Minute)
		if round.Day() != day.Day() {
			round = *t
		}
		return round.Format("15:04")
	}
	label(&b, 458, 271, black, "start", "SUNRISE")
	officeText(&b, 458, 306, 27, red, "start", "Georgia,serif", format(times.Rise))
	label(&b, 620, 271, black, "start", "SUNSET")
	officeText(&b, 620, 306, 27, blue, "start", "Georgia,serif", format(times.Set))
	label(&b, 458, 334, black, "start", times.State)
	if city != "" {
		officeText(&b, 458, 361, 13, black, "start", "Arial,sans-serif", city)
	}
	if s.SkyLatitude == nil {
		officeText(&b, 458, 365, 13, black, "start", "Arial,sans-serif", "Set location + zone in the editor.")
	}
	if s.ShowFooter {
		line(&b, 32, 432, 768, 432, 2, black)
	}
	label(&b, 34, 454, black, "start", "MEAN LUNAR CYCLE  /  FLAT-HORIZON SOLAR ESTIMATES")
	label(&b, 768, 454, black, "end", "NOT FOR NAVIGATION")
	b.WriteString("</svg>")
	return b.String(), nil
}
