package paperdesk

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"net/http"
	"strings"
	"time"
)

type LandscapeState struct {
	Date          string `json:"date"`
	Season        string `json:"season"`
	Light         string `json:"light"`
	Weather       string `json:"weather"`
	WeatherReason string `json:"weatherReason"`
}

// Only explicit location determines hemisphere and daylight. A weather hint is
// a daily forecast category, not a measured condition or a sky observation.
func ResolveLandscape(now time.Time, p OfficeProfile, w *WeatherSnapshot, status WeatherStatus) LandscapeState {
	st := LandscapeState{Date: now.UTC().Format("2006-01-02"), Season: "unknown", Light: "unknown", Weather: "unknown", WeatherReason: "No fresh identifiable forecast"}
	configured := p.Configured && ValidateOfficeProfile(p) == nil
	loc := time.UTC
	if configured {
		loc, _ = calendarZone(p.Zone)
	} else if w != nil && status.Available && !status.Stale && !status.Synthetic && !w.Synthetic && !w.Status(now).Stale {
		if zone, e := calendarZone(w.Zone); e == nil {
			loc = zone
		}
	}
	st.Date = now.In(loc).Format("2006-01-02")
	if configured {
		m := int(now.In(loc).Month())
		if p.Latitude > -10 && p.Latitude < 10 {
			st.Season = "tropical"
		} else {
			if p.Latitude < 0 {
				m = (m+5)%12 + 1
			}
			switch m {
			case 12, 1, 2:
				st.Season = "winter"
			case 3, 4, 5:
				st.Season = "spring"
			case 6, 7, 8:
				st.Season = "summer"
			default:
				st.Season = "autumn"
			}
		}
		before := solarAbove(now.Add(-45*time.Minute), p.Latitude, p.Longitude)
		after := solarAbove(now.Add(45*time.Minute), p.Latitude, p.Longitude)
		if !before && after {
			st.Light = "dawn"
		} else if before && !after {
			st.Light = "dusk"
		} else if solarAbove(now, p.Latitude, p.Longitude) {
			st.Light = "day"
		} else {
			st.Light = "night"
		}
	}
	// Do not combine unrelated manual weather and solar/season data.
	if configured && w != nil && (p.Zone != w.Zone || p.City != w.Place) {
		st.WeatherReason = "Forecast location differs from saved office location"
		return st
	}
	theme, reason := woodblockWeatherTheme(w, status, p, now)
	if theme == "twilight" {
		theme = "clear"
	}
	if theme != "" {
		st.Weather = theme
		st.WeatherReason = "Fresh daily forecast theme"
	} else {
		st.WeatherReason = strings.Replace(reason, "daily rotation", "neutral weather fallback", 1)
	}
	return st
}
func (c *LocalContent) landscapeState(now time.Time) LandscapeState {
	p, e := c.Office.Profile()
	if e != nil {
		p = OfficeProfile{}
	}
	w, st, e := c.WeatherState(now)
	if e != nil {
		w = nil
		st = WeatherStatus{}
	}
	return ResolveLandscape(now, p, w, st)
}
func (c *LocalContent) landscapeRoute(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/landscape", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, c.landscapeState(c.now())) })
}
func validLandscape(st LandscapeState) bool {
	d, e := time.Parse("2006-01-02", st.Date)
	if e != nil || d.Year() < 1970 || d.Year() > 2100 {
		return false
	}
	contains := func(v string, values ...string) bool {
		for _, x := range values {
			if v == x {
				return true
			}
		}
		return false
	}
	return contains(st.Season, "unknown", "winter", "spring", "summer", "autumn", "tropical") && contains(st.Light, "unknown", "dawn", "day", "dusk", "night") && contains(st.Weather, "unknown", "clear", "wind", "rain", "snow")
}
func LivingLandscapeScene() Scene {
	return Scene{ID: "landscape", Kind: "landscape", Title: "Living Landscapes", Accent: blue, Widgets: []string{"landscape"}}
}

// A fixed seed provides stable art within a date/season/light/forecast key.
// Shapes are original, not a reproduction or a meteorological diagram.
func RenderLivingLandscape(s Scene, st LandscapeState) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "landscape" || !validLandscape(st) {
		return "", errors.New("invalid landscape state")
	}
	hash := sha256.Sum256([]byte("landscape-v1/" + st.Date + "/" + st.Season + "/" + st.Light + "/" + st.Weather + "/" + strings.ToUpper(s.Accent)))
	r := editionRNG{state: binary.BigEndian.Uint64(hash[:8])}
	var b strings.Builder
	officeStart(&b, s, "Original abstract landscape inspired by seasonal, daylight and fresh daily forecast categories. Illustrative, not an observed sky.")
	top, bottom := 0, 480
	if s.ShowHeader {
		top = 31
	}
	if s.ShowFooter {
		bottom = 443
	}
	if s.ArtFrame != nil {
		beginSVGArtFrame(&b, image.Rect(0, top, 800, bottom), s.ArtFrame, "0 0 800 480")
		b.WriteString("<g>")
	} else {
		fmt.Fprintf(&b, `<svg x="0" y="%d" width="800" height="%d" viewBox="0 0 800 480" preserveAspectRatio="xMidYMid meet"><g>`, top, bottom-top)
	}
	sky, far, mid, land, water, light := white, blue, green, black, blue, yellow
	switch st.Season {
	case "winter":
		mid = white
		land = blue
	case "autumn":
		mid = red
		land = black
	case "spring":
		mid = green
		land = blue
	case "tropical":
		mid = yellow
		land = green
	}
	if st.Light == "night" {
		sky = black
		far = blue
		mid = green
		land = black
		light = white
	} else if st.Light == "dawn" || st.Light == "dusk" {
		sky = yellow
		light = red
		far = blue
		mid = green
	}
	if st.Weather == "rain" {
		sky = blue
		far = black
		mid = green
		light = white
	}
	if st.Weather == "snow" {
		sky = white
		far = blue
		mid = white
		land = black
	}
	rect(&b, 0, 0, 800, 480, sky)
	sunX := 520 + r.next(170)
	sunY := 100 + r.next(40)
	if st.Light == "dawn" || st.Light == "dusk" {
		sunY = 190
	}
	if st.Light != "unknown" && st.Weather != "rain" && st.Weather != "snow" {
		circle(&b, sunX, sunY, 57, light)
		if st.Light == "night" {
			circle(&b, sunX+23, sunY-12, 52, sky)
		}
	}
	// Fine sky bands: restricted to the background; exact device inks.
	if st.Light == "night" {
		for i := 0; i < 35; i++ {
			x, y := r.next(800), r.next(190)
			if (x-sunX)*(x-sunX)+(y-sunY)*(y-sunY) > 65*65 {
				circle(&b, x, y, 1+r.next(2), white)
			}
		}
	} else {
		cloud := white
		if sky == white {
			cloud = blue
		}
		if st.Weather == "rain" {
			cloud = black
		}
		for i := 0; i < 12; i++ {
			x := r.next(660)
			y := 34 + r.next(145)
			l := 30 + r.next(100)
			line(&b, x, y, x+l, y, 2, cloud)
		}
	}
	// An asymmetrical mountain range with a second folded ridge.
	fmt.Fprintf(&b, `<path d="M0 267 L%d %d L%d %d L%d %d L%d %d L800 255 V480 H0Z" fill="%s"/>`, 110+r.next(50), 130+r.next(48), 250+r.next(50), 227, 390+r.next(50), 106+r.next(65), 610+r.next(46), 246, far)
	fmt.Fprintf(&b, `<path d="M0 295 Q115 %d 260 290 T520 294 Q677 %d 800 280 V480 H0Z" fill="%s"/>`, 210+r.next(50), 230+r.next(60), mid)
	fmt.Fprintf(&b, `<path d="M0 352 Q154 %d 312 341 T598 351 Q726 310 800 341 V480 H0Z" fill="%s"/>`, 283+r.next(30), land)
	// A sinuous foreground river and chiselled water marks.
	river := "M482 304 Q573 332 400 360 Q230 400 635 480 H800 Q584 400 495 375 Q676 331 482 304Z"
	fmt.Fprintf(&b, `<path d="%s" fill="%s"/><defs><clipPath id="river-ink"><path d="%s"/></clipPath></defs><g clip-path="url(#river-ink)">`, river, water, river)
	for i := 0; i < 38; i++ {
		y := 369 + r.next(105)
		x := 370 + r.next(390)
		l := 8 + r.next(34)
		line(&b, x, y, min(795, x+l), y, 2, white)
	}
	b.WriteString("</g>")
	// Sparse trees anchor the landscape, with seasonal shapes.
	for i := 0; i < 9; i++ {
		x := 22 + i*39 + r.next(18)
		y := 415 + r.next(48)
		h := 45 + r.next(44)
		trunk := black
		if land == black {
			trunk = white
		}
		line(&b, x, y, x-8, y-h, 3, trunk)
		if st.Season == "winter" || st.Weather == "snow" {
			for j := 0; j < 4; j++ {
				yy := y - h + j*13
				line(&b, x-8, yy, x-29-j*3, yy+18, 2, trunk)
				line(&b, x-8, yy, x+13+j*3, yy+18, 2, trunk)
			}
		} else {
			leaf := green
			if st.Season == "autumn" {
				leaf = red
			}
			if land == leaf {
				leaf = yellow
			}
			circle(&b, x-12, y-h+6, 12+r.next(7), leaf)
			circle(&b, x-4, y-h-4, 13+r.next(7), leaf)
			circle(&b, x+7, y-h+9, 11, leaf)
			if st.Season == "autumn" {
				circle(&b, x-9, y-h-5, 4, yellow)
			}
		}
	}
	switch st.Weather {
	case "rain":
		for i := 0; i < 100; i++ {
			x, y := r.next(800), r.next(365)
			line(&b, x, y, max(0, x-13), y+24, 1, white)
		}
	case "snow":
		for i := 0; i < 120; i++ {
			x, y := r.next(800), r.next(480)
			ink := white
			if y < 210 {
				ink = blue
			}
			circle(&b, x, y, 1+r.next(2), ink)
		}
	case "wind":
		for i := 0; i < 20; i++ {
			x, y := r.next(720), 40+r.next(260)
			fmt.Fprintf(&b, `<path d="M%d %d q20 -8 42 0" fill="none" stroke="%s" stroke-width="2"/>`, x, y, white)
		}
	}
	b.WriteString("</g>")
	if s.ArtFrame != nil {
		endSVGArtFrame(&b)
	} else {
		b.WriteString("</svg>")
	}
	if s.ShowHeader {
		label(&b, 24, 20, s.Accent, "start", "LIVING LANDSCAPES")
		label(&b, 776, 20, black, "end", st.Date)
	}
	if s.ShowFooter {
		line(&b, 24, 449, 776, 449, 1, black)
		label(&b, 24, 471, black, "start", strings.ToUpper(st.Season+" · "+st.Light+" · "+st.Weather))
		label(&b, 776, 471, black, "end", "ILLUSTRATIVE")
	}
	b.WriteString("</svg>")
	return b.String(), nil
}
