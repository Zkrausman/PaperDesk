package paperdesk

import (
	"fmt"
	"html"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	black  = "#20201E"
	white  = "#F7F5EF"
	red    = "#D85045"
	yellow = "#F0C84B"
	green  = "#588469"
	blue   = "#39769B"
)

func RenderSVG(scene Scene) (string, error) { return RenderSVGWithAgenda(scene, nil) }
func RenderSVGWithAgenda(scene Scene, agenda *AgendaView) (string, error) {
	if err := ValidateScene(scene); err != nil {
		return "", err
	}
	if scene.Kind == "custom" {
		return RenderCustom(scene, CustomData{})
	}
	if scene.Kind == "weather" {
		return RenderWeather(scene, nil, time.Time{})
	}
	if scene.Kind == "museum" {
		return "", fmt.Errorf("use the local museum PNG renderer for this page")
	}
	if scene.Kind == "astronomy" && scene.SkyView == "tonight" {
		return RenderTonightSky(scene, SkyQuery{}, nil, SkyStatus{Problem: "location-not-set", USNO: "offline", JPL: "offline"})
	}
	if scene.Kind == "astronomy" {
		return RenderAstronomy(scene, time.Now())
	}
	if scene.Kind == "generative" {
		return RenderGenerative(scene, time.Now())
	}
	if scene.Kind == "ambient" {
		return renderAmbient(scene)
	}
	if scene.UseCalendar && agenda == nil {
		return "", fmt.Errorf("import a local calendar before rendering this page")
	}
	if len(scene.PhotoIDs) > 0 {
		return "", fmt.Errorf("use the local photo renderer for this gallery")
	}
	var b strings.Builder
	b.Grow(8_000)
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-labelledby="frame-title frame-description">`, CanvasWidth, CanvasHeight, CanvasWidth, CanvasHeight)
	if agenda == nil {
		fmt.Fprintf(&b, `<title id="frame-title">%s</title><desc id="frame-description">An 800 by 480 six-color e-paper preview. All calendar and agenda entries are synthetic.</desc>`, html.EscapeString(scene.Title))
	} else {
		fmt.Fprintf(&b, `<title id="frame-title">%s</title><desc id="frame-description">Local imported agenda preview.</desc>`, html.EscapeString(scene.Title))
	}
	fmt.Fprintf(&b, `<rect width="800" height="480" fill="%s"/><rect x="0" y="0" width="800" height="7" fill="%s"/>`, white, scene.Accent)
	b.WriteString(`<circle cx="37" cy="34" r="12" fill="#20201E"/><path d="M31 34h12M37 28v12" stroke="#F7F5EF" stroke-width="2"/><text x="59" y="39" font-family="Arial,sans-serif" font-size="14" font-weight="700" letter-spacing="1.2" fill="#20201E">PAPERDESK</text><text x="174" y="39" font-family="Arial,sans-serif" font-size="11" letter-spacing="1.5" fill="#588469">LOCAL PREVIEW</text><rect x="648" y="20" width="116" height="28" rx="14" fill="#20201E"/><circle cx="665" cy="34" r="4" fill="#F0C84B"/><text x="677" y="38" font-family="Arial,sans-serif" font-size="10" font-weight="700" letter-spacing="1" fill="#F7F5EF">E1002 · E6</text>`)

	if scene.Kind == "gallery" {
		renderGallery(&b, scene)
	} else if agenda != nil {
		renderImportedAgenda(&b, scene, *agenda)
	} else {
		renderAgenda(&b, scene)
	}
	footer := `<path d="M32 455H768" stroke="#20201E" stroke-opacity=".25"/><text x="34" y="471" font-family="Arial,sans-serif" font-size="9" letter-spacing="1.2" fill="#20201E">PAPERDESK · SYNTHETIC DEMO</text><text x="766" y="471" text-anchor="end" font-family="Arial,sans-serif" font-size="9" letter-spacing="1.2" fill="#20201E">800 × 480 · FULL COLOR</text></svg>`
	if agenda != nil {
		sourceLabel := "LOCAL ICS SNAPSHOT"
		if agenda.Source == "subscription" {
			sourceLabel = "LOCAL ICS SUBSCRIPTION"
		}
		footer = strings.Replace(footer, "SYNTHETIC DEMO", sourceLabel, 1)
	}
	b.WriteString(footer)
	return b.String(), nil
}

func renderAgenda(b *strings.Builder, scene Scene) {
	fmt.Fprintf(b, `<text x="35" y="79" font-family="Arial,sans-serif" font-size="10" font-weight="700" letter-spacing="1.8" fill="%s">MONDAY · 23 NOVEMBER</text>`, scene.Accent)
	fmt.Fprintf(b, `<text x="33" y="122" font-family="Georgia,serif" font-size="%d" font-weight="700" fill="%s">%s</text>`, titleFontSize(scene.Title), black, html.EscapeString(scene.Title))
	b.WriteString(`<text x="35" y="145" font-family="Arial,sans-serif" font-size="12" fill="#20201E" opacity=".75">A small daily dashboard, drawn for slow color e-paper.</text>`)
	if scene.Template != "" {
		renderTemplate(b, scene)
		return
	}
	widgets := make(map[string]bool, len(scene.Widgets))
	for _, widget := range scene.Widgets {
		widgets[widget] = true
	}
	if widgets["agenda"] {
		renderAgendaCard(b, scene.Accent, 32, 166, 462, 276)
	}
	if widgets["calendar"] {
		renderCalendarCard(b, scene.Accent, 510, 166, 258, 130)
	}
	if widgets["gallery"] {
		renderMiniGallery(b, scene.Accent, 510, 310, 258, 132)
	}
	if !widgets["agenda"] && (widgets["calendar"] || widgets["gallery"]) {
		b.WriteString(`<text x="400" y="315" text-anchor="middle" font-family="Georgia,serif" font-size="24" fill="#20201E" opacity=".55">Make room for what matters.</text>`)
	}
}

func renderAgendaCard(b *strings.Builder, accent string, x, y, w, h int) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" rx="14" fill="%s" stroke="%s" stroke-width="1.5"/><rect x="%d" y="%d" width="8" height="%d" rx="4" fill="%s"/><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="10" font-weight="700" letter-spacing="1.5" fill="%s">TODAY'S AGENDA</text>`, x, y, w, h, white, black, x+16, y+19, h-38, accent, x+38, y+39, black)
	rows := []struct{ time, title, detail string }{
		{"09:30", "A quiet start", "Review notes and choose one priority"},
		{"11:00", "Walk by the water", "A little space between meetings"},
		{"13:30", "Make something useful", "Sketch the next small improvement"},
		{"16:00", "Close the loop", "Write down what can wait"},
	}
	for i, row := range rows {
		ry := y + 76 + i*48
		if i > 0 {
			fmt.Fprintf(b, `<path d="M%d %dH%d" stroke="#20201E" stroke-opacity=".2"/>`, x+39, ry-16, x+w-22)
		}
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Arial,sans-serif" font-size="11" font-weight="700" fill="%s">%s</text><circle cx="%d" cy="%d" r="4" fill="%s"/><text x="%d" y="%d" font-family="Georgia,serif" font-size="17" font-weight="700" fill="#20201E">%s</text><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="10" fill="#20201E" opacity=".7">%s</text>`, x+40, ry, accent, row.time, x+118, ry-5, accent, x+132, ry, row.title, x+132, ry+17, row.detail)
	}
}

func renderCalendarCard(b *strings.Builder, accent string, x, y, w, h int) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" rx="14" fill="%s" stroke="#20201E" stroke-width="1.5"/><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="9" font-weight="700" letter-spacing="1.4" fill="%s">CALENDAR · SAMPLE</text><text x="%d" y="%d" font-family="Georgia,serif" font-size="17" font-weight="700" fill="#20201E">November 2026</text>`, x, y, w, h, white, x+16, y+22, accent, x+16, y+47)
	week := []string{"M", "T", "W", "T", "F", "S", "S"}
	for col, day := range week {
		cx := x + 25 + col*31
		fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="8" font-weight="700" fill="#588469">%s</text>`, cx, y+66, day)
	}
	// This deliberately labels a static synthetic month; there is no clock or live calendar connection.
	days := []string{"23", "24", "25", "26", "27", "28", "29"}
	for col, day := range days {
		cx := x + 25 + col*31
		if col == 0 {
			fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="11" fill="%s"/>`, cx, y+91, accent)
		}
		fill := black
		if col == 0 && (accent == red || accent == blue || accent == green) {
			fill = white
		}
		fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="10" font-weight="700" fill="%s">%s</text>`, cx, y+95, fill, day)
	}
}

func renderMiniGallery(b *strings.Builder, accent string, x, y, w, h int) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" rx="14" fill="%s" stroke="#20201E" stroke-width="1.5"/><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="9" font-weight="700" letter-spacing="1.4" fill="%s">GALLERY · SAMPLE ART</text>`, x, y, w, h, white, x+16, y+21, accent)
	miniLandscape(b, x+16, y+32, 69, 57, yellow, blue, green, 0)
	miniLandscape(b, x+94, y+32, 69, 57, blue, red, black, 1)
	miniLandscape(b, x+172, y+32, 69, 57, green, yellow, blue, 2)
	b.WriteString(fmt.Sprintf(`<text x="%d" y="%d" font-family="Arial,sans-serif" font-size="8" fill="#20201E">Three local illustration samples</text>`, x+16, y+112))
}

func renderGallery(b *strings.Builder, scene Scene) {
	fmt.Fprintf(b, `<text x="35" y="79" font-family="Arial,sans-serif" font-size="10" font-weight="700" letter-spacing="1.8" fill="%s">LOCAL GALLERY · SAMPLE ART</text>`, scene.Accent)
	fmt.Fprintf(b, `<text x="33" y="122" font-family="Georgia,serif" font-size="%d" font-weight="700" fill="%s">%s</text>`, titleFontSize(scene.Title), black, html.EscapeString(scene.Title))
	b.WriteString(`<text x="35" y="145" font-family="Arial,sans-serif" font-size="12" fill="#20201E" opacity=".75">Three vector postcards show the six-color preview palette.</text>`)
	cards := []struct {
		title, caption string
		sky, sun, land string
		variant        int
	}{
		{"Golden hour", "A warm end to the day", yellow, red, green, 0},
		{"Coastal walk", "Blue water, open air", blue, yellow, black, 1},
		{"Quiet streets", "A little color at home", white, red, blue, 2},
	}
	for i, card := range cards {
		x := 32 + i*248
		fmt.Fprintf(b, `<rect x="%d" y="166" width="232" height="276" rx="14" fill="%s" stroke="#20201E" stroke-width="1.5"/>`, x, white)
		miniLandscape(b, x+12, 178, 208, 174, card.sky, card.sun, card.land, card.variant)
		fmt.Fprintf(b, `<text x="%d" y="388" font-family="Georgia,serif" font-size="21" font-weight="700" fill="#20201E">%s</text><text x="%d" y="410" font-family="Arial,sans-serif" font-size="11" fill="#20201E" opacity=".72">%s</text><circle cx="%d" cy="424" r="4" fill="%s"/><text x="%d" y="428" font-family="Arial,sans-serif" font-size="8" letter-spacing="1.1" fill="#20201E">LOCAL SAMPLE</text>`, x+16, card.title, x+16, card.caption, x+24, scene.Accent, x+35)
	}
}

func titleFontSize(title string) int {
	switch count := utf8.RuneCountInString(title); {
	case count > 38:
		return 24
	case count > 29:
		return 30
	default:
		return 37
	}
}

func miniLandscape(b *strings.Builder, x, y, w, h int, sky, sun, land string, variant int) {
	fmt.Fprintf(b, `<g><rect x="%d" y="%d" width="%d" height="%d" rx="8" fill="%s"/>`, x, y, w, h, sky)
	if variant == 0 {
		fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="%d" fill="%s"/><path d="M%d %d Q%d %d %d %d T%d %d L%d %d L%d %d L%d %dZ" fill="%s"/>`, x+w*3/4, y+h/3, h/7, sun, x, y+h*3/4, x+w/4, y+h/2, x+w/2, y+h*3/4, x+w*3/4, y+h/2, x+w, y+h*3/4, x+w, y+h, x, y+h, land)
	} else if variant == 1 {
		fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="%d" fill="%s"/><path d="M%d %d Q%d %d %d %d T%d %d L%d %d L%d %dZ" fill="%s"/>`, x+w/4, y+h/3, h/8, sun, x, y+h*2/3, x+w/3, y+h/2, x+w*2/3, y+h*2/3, x+w, y+h/2, x+w, y+h, x, y+h, land)
	} else {
		fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="%d" fill="%s"/><path d="M%d %dL%d %dL%d %dL%d %dZ" fill="%s"/><path d="M%d %dV%dM%d %dV%d" stroke="#F7F5EF" stroke-width="3"/>`, x+w*3/4, y+h/3, h/8, sun, x+w/5, y+h, x+w/4, y+h/3, x+w*3/4, y+h/3, x+w*4/5, y+h, land, x+w*2/5, y+h/2, y+h, x+w*3/5, y+h/2, y+h)
	}
	b.WriteString(`</g>`)
}
