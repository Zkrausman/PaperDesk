package paperdesk

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const CustomCols, CustomRows = 4, 2
const MaxCustomWidgets = 8

// Widget ID is local to its scene. Grid coordinates are zero-based; spans
// cannot overlap. No arbitrary HTML, URL, font loading or executable input.
type CustomWidget struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	Font  string `json:"font"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
}

func customTextOK(s string, n int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > n {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == 0xfffe || r == 0xffff {
			return false
		}
	}
	return true
}

func validateCustom(s Scene) error {
	if s.Kind != "custom" {
		if len(s.Composition) > 0 {
			return errors.New("composition requires a custom page")
		}
		return nil
	}
	if len(s.Composition) < 1 || len(s.Composition) > MaxCustomWidgets {
		return errors.New("custom page needs 1–8 widgets")
	}
	ids := map[string]bool{}
	var occupied [CustomRows][CustomCols]bool
	for _, w := range s.Composition {
		if !themeIDPattern.MatchString(w.ID) || ids[w.ID] {
			return errors.New("invalid or duplicate custom widget ID")
		}
		ids[w.ID] = true
		if w.X < 0 || w.X >= CustomCols || w.Y < 0 || w.Y >= CustomRows || w.W < 1 || w.W > CustomCols-w.X || w.H < 1 || w.H > CustomRows-w.Y {
			return errors.New("widget outside composition grid")
		}
		for y := w.Y; y < w.Y+w.H; y++ {
			for x := w.X; x < w.X+w.W; x++ {
				if occupied[y][x] {
					return errors.New("widgets cannot overlap")
				}
				occupied[y][x] = true
			}
		}
		if !customTextOK(w.Title, 36) || strings.TrimSpace(w.Title) == "" || !customTextOK(w.Body, 120) {
			return errors.New("invalid widget text")
		}
		if w.Font != "serif" && w.Font != "sans" && w.Font != "mono" {
			return errors.New("unknown widget typography")
		}
		switch w.Kind {
		case "text", "art":
		case "metric":
			if strings.TrimSpace(w.Body) == "" || utf8.RuneCountInString(w.Body) > 16 {
				return errors.New("metric needs 1–16 characters")
			}
		case "weather", "calendar":
			if w.Body != "" {
				return errors.New("data widgets do not accept manual values")
			}
		default:
			return errors.New("unknown custom widget")
		}
	}
	return nil
}

type CustomData struct {
	Forecast *WeatherSnapshot
	Weather  WeatherStatus
	Agenda   *AgendaView
	Now      time.Time
}

func customFont(w CustomWidget) string {
	switch w.Font {
	case "sans":
		return "Arial,sans-serif"
	case "mono":
		return "monospace"
	default:
		return "Georgia,serif"
	}
}
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
func customLines(text string, max, limit int) []string {
	r := []rune(strings.TrimSpace(text))
	var lines []string
	for len(r) > 0 && len(lines) < limit {
		n := len(r)
		if n > max {
			n = max
			if len(lines) == limit-1 {
				lines = append(lines, truncateRunes(string(r), max))
				break
			}
			for i := max; i > max/2; i-- {
				if r[i-1] == ' ' {
					n = i
					break
				}
			}
		}
		lines = append(lines, strings.TrimSpace(string(r[:n])))
		r = []rune(strings.TrimSpace(string(r[n:])))
	}
	return lines
}

func RenderCustom(s Scene, d CustomData) (string, error) {
	if e := ValidateScene(s); e != nil {
		return "", e
	}
	if s.Kind != "custom" {
		return "", errors.New("custom scene required")
	}
	var b strings.Builder
	officeStart(&b, s, "Custom composition, four by two widget grid, six device inks.")
	rect(&b, 0, 0, 800, 9, s.Accent)
	label(&b, 32, 36, s.Accent, "start", "PAPERDESK   /   WIDGET STUDIO")
	label(&b, 768, 36, black, "end", "CUSTOM COMPOSITION")
	officeText(&b, 32, 92, titleFontSize(s.Title), black, "start", "Georgia,serif", s.Title)
	for _, w := range s.Composition {
		x, y := 32+w.X*187, 116+w.Y*169
		width, height := w.W*187-12, w.H*169-12
		rect(&b, x, y, width, height, white)
		fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="9" fill="none" stroke="%s" stroke-width="2"/>`, x, y, width, height, black)
		rect(&b, x+12, y+12, 5, 24, s.Accent)
		titleMax := (width - 40) / 12
		officeText(&b, x+26, y+29, 14, black, "start", "Arial,sans-serif", truncateRunes(w.Title, titleMax))
		font := customFont(w)
		left := x + 17
		bottom := y + height - 15
		switch w.Kind {
		case "metric":
			size := 32
			if width >= 350 {
				size = 54
			}
			max := (width - 34) / size
			if max < 3 {
				max = 3
			}
			v := truncateRunes(w.Body, max)
			officeText(&b, left, y+height/2+18, size, black, "start", font, v)
			label(&b, left, bottom, black, "start", "PERSONAL METRIC")
		case "weather":
			source := "NO FORECAST"
			value := "— / —"
			detail := "Local snapshot"
			if d.Forecast != nil {
				source = "FORECAST"
				if d.Weather.Synthetic {
					source = "SYNTHETIC"
				}
				if d.Weather.Stale {
					source += " · STALE"
				}
				loc, e := calendarZone(d.Forecast.Zone)
				if e == nil {
					day := d.Now.In(loc).Format("2006-01-02")
					for _, v := range d.Forecast.Days {
						if v.Date == day {
							value = displayTemp(v.HighC, "F") + " / " + displayTemp(v.LowC, "F")
							break
						}
					}
				}
				detail = d.Forecast.IssuedAt.UTC().Format("02 Jan 15:04 UTC")
			}
			officeText(&b, left, y+79, 25, black, "start", font, value)
			label(&b, left, y+104, black, "start", "HIGH / LOW °F")
			label(&b, left, bottom-15, black, "start", truncateRunes(detail, (width-30)/6))
			label(&b, left, bottom, black, "start", truncateRunes(source, (width-30)/6))
		case "calendar":
			source := "NO LOCAL CALENDAR"
			if d.Agenda != nil {
				source = "LOCAL ICS"
				if d.Agenda.Stale {
					source += " · STALE"
				}
				size := 16
				if len(d.Agenda.Items) == 0 {
					officeText(&b, left, y+70, size, black, "start", font, "No events")
				}
				maxRows := (height - 68) / 25
				for i, item := range d.Agenda.Items {
					if i >= maxRows {
						break
					}
					officeText(&b, left, y+60+25*i, size, black, "start", font, truncateRunes(item.Title, (width-35)/14))
				}
			} else {
				officeText(&b, left, y+70, 15, black, "start", font, "Import an ICS")
			}
			label(&b, left, bottom, black, "start", truncateRunes(source, (width-30)/6))
		case "art":
			cx := x + width/2
			cy := y + height/2 + 12
			r := (height - 66) / 2
			if r > (width-30)/2 {
				r = (width - 30) / 2
			}
			fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="%d" fill="%s"/><path d="M%d %dL%d %dL%d %dZ" fill="%s"/>`, cx, cy, r, s.Accent, cx-r, cy+r, cx, cy-r, cx+r, cy+r, black)
		default:
			size := 22
			if width >= 350 {
				size = 24
			}
			max := (width - 34) / size
			lines := customLines(w.Body, max, (height-55)/(size+8))
			for i, v := range lines {
				officeText(&b, left, y+63+i*(size+8), size, black, "start", font, v)
			}
		}
	}
	line(&b, 32, 458, 768, 458, 1, black)
	label(&b, 32, 474, black, "start", "PAPERDESK · LOCAL COMPOSITION")
	label(&b, 768, 474, black, "end", "800 × 480 / SIX INKS")
	b.WriteString("</svg>")
	return b.String(), nil
}

func CustomSampleScene() Scene {
	return Scene{ID: "custom", Kind: "custom", Title: "A deliberate day", Accent: blue, Widgets: []string{"custom"}, Composition: []CustomWidget{
		{ID: "note", Kind: "text", Title: "TODAY'S INTENTION", Body: "Do fewer things, with greater care.", Font: "serif", X: 0, Y: 0, W: 2, H: 1},
		{ID: "metric", Kind: "metric", Title: "FOCUS", Body: "03", Font: "mono", X: 2, Y: 0, W: 1, H: 1},
		{ID: "art", Kind: "art", Title: "FORM STUDY", Font: "sans", X: 3, Y: 0, W: 1, H: 1},
		{ID: "weather", Kind: "weather", Title: "OUTLOOK", Font: "serif", X: 0, Y: 1, W: 2, H: 1},
		{ID: "thought", Kind: "text", Title: "MAKE SPACE", Body: "Time for quiet work.", Font: "sans", X: 2, Y: 1, W: 2, H: 1},
	}}
}
