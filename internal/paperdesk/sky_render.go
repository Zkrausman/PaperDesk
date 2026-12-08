package paperdesk

import (
	"fmt"
	"math"
	"strings"
)

type plottedStar struct {
	Star   SkyStar
	X, Y   float64
	Alt    float64
	Region string
}
type skyGuide struct {
	Name string
	HIP  []int
}

var skyGuides = []skyGuide{
	{"Big Dipper", []int{67301, 65378, 62956, 59774, 58001, 53910, 54061, 59774}},
	{"Orion guide", []int{27989, 25336, 25930, 26311, 26727, 27366, 24436, 25930}},
	{"Orion belt", []int{25930, 26311, 26727}},
	{"Cassiopeia W", []int{746, 3179, 4427, 6686, 8886}},
	{"Southern Cross", []int{60718, 61084}},
	{"Southern Cross", []int{59747, 62434}},
}

func skyBodyByID(s *SkySnapshot, id int) *SkyBody {
	if s == nil {
		return nil
	}
	for i := range s.Bodies {
		if s.Bodies[i].ID == id {
			return &s.Bodies[i]
		}
	}
	return nil
}
func skyVisibility(b, sun *SkyBody) string {
	if b == nil {
		return "—"
	}
	if b.Alt < 0 {
		return "Below"
	}
	if b.Alt < 8 {
		return "Low"
	}
	if sun == nil {
		return "Unknown"
	}
	if sun.Alt >= -6 {
		return "Day/twi"
	}
	if sun.Alt >= -12 {
		return "Twilight"
	}
	if b.ID == 899 {
		return "Optics"
	}
	if b.ID == 799 {
		return "Aid advised"
	}

	if b.Mag == nil {
		return "Unknown"
	}
	if *b.Mag > 5 {
		return "Aid advised"
	}
	return "Possible"
}
func skyLight(sun *SkyBody) string {
	if sun == nil {
		return "Solar altitude unknown"
	}
	if sun.Alt >= 0 {
		return "Daylight"
	}
	if sun.Alt >= -6 {
		return "Civil twilight"
	}
	if sun.Alt >= -12 {
		return "Nautical twilight"
	}
	if sun.Alt >= -18 {
		return "Astronomical twilight"
	}
	return "Astronomical darkness"
}
func skyStateLabel(s string) string {
	switch s {
	case "verified":
		return "VERIFIED"
	case "stale":
		return "STALE"
	case "cached offline":
		return "CACHED / OFFLINE"
	case "offline":
		return "OFFLINE"
	case "pending":
		return "PENDING"
	default:
		return "UNAVAILABLE"
	}
}
func skyDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
func renderSkyChart(b *strings.Builder, s Scene, q SkyQuery, snap *SkySnapshot, cat skyCatalog) {
	const cx, cy, R = 205., 273., 153.
	if s.themeActive {
		b.WriteString(`<g data-art="true">`)
	}
	circle(b, int(cx), int(cy), int(R), black)
	// Zenith-distance 30° and 60° rings, cardinal directions north up,
	// east left as when looking upwards: not a terrestrial map.
	for _, r := range []int{51, 102} {
		fmt.Fprintf(b, `<circle cx="205" cy="273" r="%d" fill="none" stroke="%s" stroke-width="1" stroke-dasharray="2 5"/>`, r, blue)
	}
	label(b, 205, 132, white, "middle", "N")
	if !s.themeActive {
		label(b, 44, 277, black, "end", "E")
		label(b, 366, 277, black, "start", "W")
		label(b, 205, 441, black, "middle", "S")
	}
	jd := julianDate(q.At)
	lst := sidereal(jd, q.Lon)
	// B1875-defined boundary segments are precessed and projected, sampled
	// along their constant-RA or constant-declination arcs; no invented lines.
	var edges strings.Builder
	for _, edge := range cat.Edges {
		span := math.Max(math.Abs(edge.RA2-edge.RA1), math.Abs(edge.Dec2-edge.Dec1))
		n := max(1, int(math.Ceil(span/2.5)))
		visible := false
		for i := 0; i <= n; i++ {
			u := float64(i) / float64(n)
			a, d := precess(edge.RA1+u*(edge.RA2-edge.RA1), edge.Dec1+u*(edge.Dec2-edge.Dec1), b1875, jd)
			p := equatorialHorizontal(a, d, q.Lat, lst)
			x, y, ok := projectSky(p, cx, cy, R)
			if !ok {
				visible = false
				continue
			}
			if !visible {
				fmt.Fprintf(&edges, "M%d %d", int(math.Round(x)), int(math.Round(y)))
			} else {
				fmt.Fprintf(&edges, "L%d %d", int(math.Round(x)), int(math.Round(y)))
			}
			visible = true
		}
	}
	fmt.Fprintf(b, `<path d="%s" fill="none" stroke="%s" stroke-width="1" stroke-dasharray="2 3"/>`, edges.String(), blue)
	points := map[int]plottedStar{}
	var ordered []plottedStar
	for _, star := range cat.Stars {
		h := starHorizontal(star, q.At, q.Lat, q.Lon)
		x, y, ok := projectSky(h, cx, cy, R)
		if !ok {
			continue
		}
		a, d := starICRF(star, jd)
		v := plottedStar{star, x, y, h.Alt, cat.constellationICRF(a, d)}
		points[star.HIP] = v
		ordered = append(ordered, v)
	}
	// Guide lines connect actual catalog stars; these culturally familiar
	// representative patterns are not the IAU constellation definitions.
	for _, guide := range skyGuides {
		for i := 1; i < len(guide.HIP); i++ {
			a, ok1 := points[guide.HIP[i-1]]
			z, ok2 := points[guide.HIP[i]]
			if ok1 && ok2 {
				fmt.Fprintf(b, `<path d="M%.1f %.1fL%.1f %.1f" fill="none" stroke="%s" stroke-width="1.4"/>`, a.X, a.Y, z.X, z.Y, yellow)
			}
		}
	}
	for _, p := range ordered {
		r := 1.
		if p.Star.Mag <= 1.0 {
			r = 3
		} else if p.Star.Mag <= 2.2 {
			r = 2
		}
		fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="%s"/>`, p.X, p.Y, r, white)
	}
	// Label several genuine IAU regions based on computed star membership.
	// Place only unobstructed short labels near visible bright members.
	type labelPos struct{ x, y float64 }
	var used []labelPos
	regions := map[string]bool{}
	place := func(x, y float64, text, ink string) bool {
		if math.Hypot(x-cx, y-cy) > R-14 {
			return false
		}
		for _, p := range used {
			if math.Abs(p.x-x) < 48 && math.Abs(p.y-y) < 14 {
				return false
			}
		}
		used = append(used, labelPos{x, y})
		officeText(b, int(x), int(y), 10, ink, "middle", "Arial,sans-serif", text)
		return true
	}
	for _, target := range skyTargets {
		body := skyBodyByID(snap, target.ID)
		if body == nil {
			continue
		}
		x, y, ok := projectSky(Horizontal{body.Az, body.Alt}, cx, cy, R)
		if !ok {
			continue
		}
		ink := red
		if target.ID == 10 || target.ID == 301 {
			ink = yellow
		}
		fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="5" fill="%s" stroke="%s" stroke-width="1.5"/>`, x, y, black, ink)
		txt := target.Name
		if len(txt) > 3 {
			txt = txt[:3]
		}
		place(x, y+14, txt, ink)
	}
	named := 0
	for _, p := range ordered {
		if named >= 5 || p.Alt < 15 || p.Star.Name == "" || len(p.Star.Name) > 12 || p.Star.Mag > 1.7 {
			continue
		}
		if place(p.X, p.Y+13, p.Star.Name, white) {
			named++
		}
	}
	for _, p := range ordered {
		if len(regions) >= 7 || p.Alt < 12 || regions[p.Region] || p.Region == "" {
			continue
		}
		if place(p.X, p.Y-7, p.Region, white) {
			regions[p.Region] = true
		}
	}

	if s.themeActive {
		b.WriteString("</g>")
		b.WriteString(`<circle cx="205" cy="273" r="153" fill="none" stroke="#20201E" stroke-width="1.5"/>`)
		label(b, 44, 277, black, "end", "E")
		label(b, 366, 277, black, "start", "W")
		label(b, 205, 441, black, "middle", "S")
	}
}
func RenderTonightSky(s Scene, q SkyQuery, snap *SkySnapshot, st SkyStatus) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "astronomy" {
		return "", fmt.Errorf("astronomy scene required")
	}
	if snap != nil && (!validSkySnapshot(snap) || snap.Key != skyKey(q) || !snap.At.Equal(q.At)) {
		return "", fmt.Errorf("sky snapshot does not match observation")
	}
	var b strings.Builder
	officeStart(&b, s, "Location and observation-time sky chart. Bright stars from HYG, IAU boundaries from Roman 1987, solar-system ephemerides from NASA JPL Horizons and daily sun/moon data from USNO. Geometric horizon, not guaranteed visibility.")
	if s.ShowHeader {
		rect(&b, 0, 0, 800, 9, s.Accent)
		label(&b, 32, 36, s.Accent, "start", "TONIGHT'S SKY")
	}
	dateLabel := "LOCATION NOT SET"
	if st.Configured {
		dateLabel = q.Date + "  ·  " + q.LocalTime + "  ·  " + q.Zone
	}
	label(&b, 768, 36, black, "end", dateLabel)
	officeText(&b, 32, 83, titleFontSize(s.Title), black, "start", "Georgia,serif", s.Title)
	if !st.Configured {
		officeText(&b, 32, 105, 14, black, "start", "Arial,sans-serif", "Select a shared office location and observation time.")
	}
	if st.Configured {
		officeText(&b, 32, 105, 14, black, "start", "Arial,sans-serif", q.City+" · geometric sky at selected local time")
	}
	line(&b, 32, 113, 768, 113, 1, black)
	if st.Configured {
		cat, e := catalog()
		if e != nil {
			return "", e
		}
		renderSkyChart(&b, s, q, snap, cat)
	} else {
		if s.themeActive {
			b.WriteString(`<g data-art="true">`)
		}
		circle(&b, 205, 273, 153, black)
		officeText(&b, 205, 270, 19, white, "middle", "Georgia,serif", "Location / time needed")
		officeText(&b, 205, 296, 12, white, "middle", "Arial,sans-serif", "No star positions invented")
		if s.themeActive {
			b.WriteString("</g>")
			b.WriteString(`<circle cx="205" cy="273" r="153" fill="none" stroke="#20201E" stroke-width="1.5"/>`)
		}
	}
	line(&b, 395, 124, 395, 443, 1, black)
	daily := &SkyDaily{}
	if snap != nil && snap.Daily != nil {
		daily = snap.Daily
	}
	label(&b, 410, 133, s.Accent, "start", "USNO DAY DATA  ·  "+skyStateLabel(st.USNO))
	sunLine := "Sunrise " + skyDash(daily.Sunrise) + "  /  Sunset " + skyDash(daily.Sunset)
	if daily.SunNote != "" && daily.Sunrise == "" && daily.Sunset == "" {
		sunLine = "Sun: " + daily.SunNote
	}
	label(&b, 410, 149, black, "start", sunLine)
	label(&b, 410, 164, black, "start", "Civil twilight "+skyDash(daily.CivilStart)+"  /  "+skyDash(daily.CivilEnd))
	moonLine := "Moonrise " + skyDash(daily.Moonrise) + "  /  Moonset " + skyDash(daily.Moonset)
	if daily.MoonNote != "" && daily.Moonrise == "" && daily.Moonset == "" {
		moonLine = "Moon: " + daily.MoonNote
	}
	label(&b, 410, 179, black, "start", moonLine)
	moon := "—"
	if daily.MoonIllum != nil {
		moon = fmt.Sprintf("%d%%", *daily.MoonIllum)
	}
	label(&b, 410, 194, black, "start", "Moon (local noon): "+moon+"  "+daily.MoonPhase)
	sun := skyBodyByID(snap, 10)
	label(&b, 410, 209, black, "start", skyLight(sun)+" · clouds unknown")
	line(&b, 410, 217, 768, 217, 1, black)
	label(&b, 410, 233, s.Accent, "start", "JPL  ·  "+skyStateLabel(st.JPL))
	label(&b, 528, 250, black, "end", "ALT")
	label(&b, 599, 250, black, "end", "AZ")
	label(&b, 768, 250, black, "end", "VIEW*")
	for i, target := range skyTargets[2:] {
		y := 270 + i*22
		body := skyBodyByID(snap, target.ID)
		officeText(&b, 410, y, 13, black, "start", "Arial,sans-serif", target.Name)
		altitude, azimuth := "—", "—"
		if body != nil {
			altitude = fmt.Sprintf("%+.0f°", body.Alt)
			azimuth = fmt.Sprintf("%03d°", int(math.Round(wraps(body.Az)))%360)
		}
		label(&b, 528, y, black, "end", altitude)
		label(&b, 599, y, black, "end", azimuth)
		label(&b, 768, y, black, "end", skyVisibility(body, sun))
	}
	label(&b, 410, 428, black, "start", "*Possible ≠ visible. Terrain, glare, clouds")
	label(&b, 410, 442, black, "start", "and light pollution may obscure objects.")
	if s.ShowFooter {
		line(&b, 32, 451, 768, 451, 1, black)
	}
	label(&b, 32, 468, black, "start", "HYG / ROMAN-IAU · DASHED BOUNDARIES · GOLD GUIDES")
	label(&b, 768, 468, black, "end", "USNO / NASA JPL  ·  STAR DATA CC BY-SA")
	b.WriteString("</svg>")
	return b.String(), nil
}
