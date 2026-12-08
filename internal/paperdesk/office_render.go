package paperdesk

import (
	"fmt"
	"html"
	"math"
	"strings"
	"time"
)

func officeStart(b *strings.Builder, s Scene, description string) {
	fmt.Fprintf(b, `<svg xmlns="http://www.w3.org/2000/svg" width="800" height="480" viewBox="0 0 800 480" role="img"><title>%s</title><desc>%s</desc><rect width="800" height="480" fill="%s"/>`, html.EscapeString(s.Title), html.EscapeString(description), white)
}
func officeText(b *strings.Builder, x, y, size int, color, anchor, face, value string) {
	fmt.Fprintf(b, `<text x="%d" y="%d" font-family="%s" font-size="%d" text-anchor="%s" fill="%s">%s</text>`, x, y, face, size, anchor, color, html.EscapeString(value))
}
func rect(b *strings.Builder, x, y, w, h int, ink string) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" fill="%s"/>`, x, y, w, h, ink)
}
func line(b *strings.Builder, x1, y1, x2, y2, width int, ink string) {
	fmt.Fprintf(b, `<path d="M%d %dL%d %d" fill="none" stroke="%s" stroke-width="%d"/>`, x1, y1, x2, y2, ink, width)
}
func circle(b *strings.Builder, x, y, r int, ink string) {
	fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="%d" fill="%s"/>`, x, y, r, ink)
}
func label(b *strings.Builder, x, y int, ink, anchor, txt string) {
	officeText(b, x, y, 12, ink, anchor, "Arial,sans-serif", txt)
}
func displayTemp(v *float64, unit string) string {
	if v == nil {
		return "—"
	}
	n := *v
	if unit == "F" {
		n = n*9/5 + 32
	}
	return fmt.Sprintf("%d°", int(math.Round(n)))
}
func RenderWeather(s Scene, w *WeatherSnapshot, now time.Time) (string, error) {
	status := WeatherStatus{Provider: "manual"}
	if w != nil {
		status = w.Status(now)
		status.Provider = "manual"
	}
	return renderWeather(s, w, now, status)
}
func renderWeather(s Scene, w *WeatherSnapshot, now time.Time, ws WeatherStatus) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "weather" {
		return "", fmt.Errorf("weather scene required")
	}
	var b strings.Builder
	officeStart(&b, s, "Seven-day forecast from an explicitly selected local file. Unknown values are shown as dashes.")
	if s.ShowHeader {
		rect(&b, 0, 0, 800, 9, s.Accent)
		label(&b, 32, 38, s.Accent, "start", "WEATHER")
		label(&b, 768, 38, black, "end", "SEVEN-DAY OUTLOOK")
	}
	officeText(&b, 32, 93, titleFontSize(s.Title), black, "start", "Georgia,serif", s.Title)
	status := "NO FORECAST · Select a local JSON snapshot"
	footer := "No weather location or provider configured"
	var days []WeatherDay
	if ws.Provider == "nws" {
		status = ws.Place + " · NWS FORECAST PENDING"
		if ws.Problem != "" {
			status = ws.Place + " · NWS UNAVAILABLE"
		}
		footer = "Location selected · No verified NWS forecast"
	}
	if w != nil {
		days = w.Days
		status = w.Place + "  ·  LOCAL FORECAST"
		if ws.Provider == "nws" {
			status = w.Place + "  ·  NWS FORECAST"
		}
		if ws.Synthetic {
			status = w.Place + "  ·  SYNTHETIC DEMO"
		}
		if ws.Stale {
			status += "  ·  STALE"
			if ws.Problem != "" {
				status += " · CHECK FAILED"
			}
		}
		if ws.Empty {
			status += "  ·  NO DAILY DATA"
		}
		loc, _ := calendarZone(w.Zone)
		footer = "Issued " + w.IssuedAt.In(loc).Format("02 Jan 2006 15:04 MST") + "  ·  " + w.Zone
	}
	officeText(&b, 34, 125, 15, black, "start", "Arial,sans-serif", status)
	line(&b, 32, 150, 768, 150, 2, black)
	for i := 0; i < 7; i++ {
		x := 34 + i*105
		if i != 0 {
			line(&b, x-3, 165, x-3, 414, 1, black)
		}
		cx := x + 49
		day := WeatherDay{}
		dayLabel, dateLabel := "—", "—"
		if w != nil {
			loc, _ := calendarZone(w.Zone)
			start, _ := w.startDay(loc)
			dayDate := start.AddDate(0, 0, i)
			dayLabel = strings.ToUpper(dayDate.Format("Mon"))
			dateLabel = dayDate.Format("Jan 02")
			if i < len(days) {
				day = days[i]
			}
		}
		officeText(&b, cx, 185, 15, black, "middle", "Arial,sans-serif", dayLabel)
		label(&b, cx, 205, black, "middle", dateLabel)
		if i == 0 {
			rect(&b, x+12, 215, 74, 4, s.Accent)
		}
		officeText(&b, cx, 264, 32, red, "middle", "Georgia,serif", displayTemp(day.HighC, s.WeatherUnit))
		officeText(&b, cx, 309, 27, blue, "middle", "Georgia,serif", displayTemp(day.LowC, s.WeatherUnit))
		label(&b, cx, 333, black, "middle", "HIGH / LOW")
		rain := "—"
		if day.Rain != nil {
			rain = fmt.Sprintf("%d%%", *day.Rain)
			rect(&b, x+15, 355, 68, 6, white)
			line(&b, x+15, 358, x+83, 358, 1, black)
			rect(&b, x+15, 354, (*day.Rain*68+50)/100, 8, s.Accent)
		} else {
			line(&b, x+15, 358, x+83, 358, 1, black)
		}
		officeText(&b, cx, 391, 23, black, "middle", "Georgia,serif", rain)
		rainLabel := "RAIN"
		if ws.Provider == "nws" {
			rainLabel = "PRECIP MAX"
		}
		label(&b, cx, 411, black, "middle", rainLabel)
	}
	if s.ShowFooter {
		line(&b, 32, 432, 768, 432, 2, black)
	}
	label(&b, 34, 454, black, "start", footer)
	label(&b, 768, 454, black, "end", "°"+s.WeatherUnit+"   /   — UNKNOWN")
	b.WriteString("</svg>")
	return b.String(), nil
}

func renderAmbient(s Scene) (string, error) {
	var b strings.Builder
	officeStart(&b, s, "Original procedural landscape, designed for six-ink e-paper.")
	// Two handcrafted procedural compositions, all geometry in six ink values.
	if s.ArtFrame != nil {
		beginSVGArtFrame(&b, artDisplayArea(s), s.ArtFrame, "24 24 752 386")
	} else {
		rect(&b, 22, 22, 756, 390, black)
		rect(&b, 24, 24, 752, 386, white)
	}
	b.WriteString(`<defs><clipPath id="art"><rect x="24" y="24" width="752" height="386"/></clipPath></defs><g clip-path="url(#art)">`)
	if s.ArtStyle == "grove" {
		rect(&b, 24, 24, 752, 386, yellow)
		circle(&b, 599, 123, 71, red)
		b.WriteString(`<path d="M24 302Q190 229 376 310T776 278V410H24Z" fill="#588469"/><path d="M24 354Q250 286 445 366T776 338V410H24Z" fill="#39769B"/>`)
		for i := 0; i < 17; i++ {
			x := 35 + i*47
			top := 70 + (i*37)%135
			end := 410
			w := 5 + (i%4)*2
			line(&b, x, top, x+((i%3)-1)*15, end, w, black)
			for j := 0; j < 5; j++ {
				y := top + j*38
				dx := 18 + ((i+j)*7)%31
				line(&b, x, y+22, x-dx, y-7, 3, black)
				line(&b, x, y+25, x+dx, y-12, 3, black)
			}
		}
	} else {
		rect(&b, 24, 24, 752, 386, white)
		circle(&b, 596, 132, 72, yellow)
		circle(&b, 596, 132, 54, red)
		b.WriteString(`<path d="M24 271L148 142l56 53 72-82 184 159 86-63 80 48 150-101V410H24Z" fill="#39769B"/><path d="M24 282Q164 226 310 281T612 272Q705 254 776 271V410H24Z" fill="#588469"/><path d="M24 335Q145 274 321 334T605 328Q700 295 776 326V410H24Z" fill="#20201E"/><path d="M24 366Q156 321 320 380Q480 429 776 350V410H24Z" fill="#39769B"/>`)
		for i := 0; i < 58; i++ {
			x := 32 + (i*97)%736
			y := 368 + (i*23)%38
			l := 8 + (i*11)%50
			line(&b, x, y, x+l, y, 2, white)
		}
		for i := 0; i < 19; i++ {
			x := 38 + i*40
			h := 12 + (i*17)%38
			line(&b, x, 330, x+7, 330-h, 2, black)
			line(&b, x+7, 330-h, x+14, 316, 2, black)
		}
		for i := 0; i < 7; i++ {
			x := 86 + i*28
			y := 67 + (i*11)%20
			b.WriteString(fmt.Sprintf(`<path d="M%d %d q7 -6 14 0 q7 -6 14 0" fill="none" stroke="%s" stroke-width="2"/>`, x, y, black))
		}
	}
	b.WriteString("</g>")
	if s.ArtFrame != nil {
		endSVGArtFrame(&b)
	}
	if s.ShowHeader {
		officeText(&b, 24, 16, 10, black, "start", "Arial,sans-serif", "AMBIENT ART")
	}
	if s.ShowFooter {
		rect(&b, 24, 428, 6, 33, s.Accent)
		officeText(&b, 44, 450, 23, black, "start", "Georgia,serif", s.Title)
	}
	b.WriteString("</svg>")
	return b.String(), nil
}
