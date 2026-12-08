package paperdesk

import (
	"fmt"
	"html"
	"strings"
	"time"
)

func renderImportedAgenda(b *strings.Builder, scene Scene, view AgendaView) {
	day, _ := time.Parse("2006-01-02", view.Date)
	label := "LOCAL ICS SNAPSHOT"
	if view.Stale {
		label = "STALE ICS SNAPSHOT · REIMPORT TO UPDATE"
	}
	detail := "Imported read-only calendar"
	if view.Source == "subscription" {
		label = "LOCAL ICS SUBSCRIPTION"
		detail = "Read-only local calendar file"
		if view.Stale {
			label = "STALE LOCAL ICS · LAST GOOD SNAPSHOT"
		}
	}
	fmt.Fprintf(b, `<text x="35" y="79" font-family="Arial,sans-serif" font-size="10" font-weight="700" letter-spacing="1.8" fill="%s">%s · %s</text><text x="33" y="122" font-family="Georgia,serif" font-size="%d" font-weight="700" fill="%s">%s</text><text x="35" y="145" font-family="Arial,sans-serif" font-size="12" fill="%s">%s · %s</text>`, scene.Accent, html.EscapeString(strings.ToUpper(day.Format("Monday · 2 January"))), label, titleFontSize(scene.Title), black, html.EscapeString(scene.Title), black, html.EscapeString(view.Zone), detail)
	slots := []Rect{}
	if scene.Template != "" {
		slots, _ = LayoutSlots(scene.Template, len(scene.Widgets))
	} else {
		for _, kind := range scene.Widgets {
			switch kind {
			case "agenda":
				slots = append(slots, Rect{32, 166, 462, 276})
			case "calendar":
				slots = append(slots, Rect{510, 166, 258, 130})
			case "gallery":
				slots = append(slots, Rect{510, 310, 258, 132})
			}
		}
	}
	for i, kind := range scene.Widgets {
		r := slots[i]
		switch kind {
		case "agenda":
			renderImportedEvents(b, scene.Accent, r, view)
		case "calendar":
			renderImportedDate(b, scene.Accent, r, day, len(view.Items))
		case "gallery":
			if r.H >= 240 && r.W < 300 {
				renderTallGallery(b, scene.Accent, r)
			} else {
				fmt.Fprintf(b, `<svg x="%d" y="%d" width="%d" height="%d" viewBox="0 0 258 132" preserveAspectRatio="xMidYMid meet" overflow="hidden">`, r.X, r.Y, r.W, r.H)
				renderMiniGallery(b, scene.Accent, 1, 1, 256, 130)
				b.WriteString(`</svg>`)
			}
		}
	}
}
func shortenText(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
func renderImportedEvents(b *strings.Builder, accent string, r Rect, view AgendaView) {
	slotBackground(b, r, "AGENDA · LOCAL FILE", accent)
	if len(view.Items) == 0 {
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Georgia,serif" font-size="17" fill="%s">No events for this day</text>`, r.X+15, r.Y+59, black)
		return
	}
	maxRows := (r.H - 52) / 43
	if maxRows < 1 {
		maxRows = 1
	}
	if maxRows > 6 {
		maxRows = 6
	}
	count := min(maxRows, len(view.Items))
	wide := r.W >= 400
	for i, e := range view.Items[:count] {
		y := r.Y + 43 + i*43
		when := e.Start.Format("15:04")
		if e.AllDay {
			when = "ALL DAY"
		} else if e.Start.Format("2006-01-02") != view.Date {
			when = "ONGOING"
		}
		title := shortenText(e.Title, 20)
		if wide {
			title = shortenText(e.Title, (r.W-108)/10)
		}
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Arial,sans-serif" font-size="10" font-weight="700" fill="%s">%s</text>`, r.X+15, y, accent, when)
		tx, ty := r.X+15, y+17
		if wide {
			tx, ty = r.X+93, y+3
		}
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Georgia,serif" font-size="15" font-weight="700" fill="%s">%s</text>`, tx, ty, black, html.EscapeString(title))
	}
	if len(view.Items) > count {
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Arial,sans-serif" font-size="10" fill="%s">+ %d more</text>`, r.X+15, r.Y+r.H-9, accent, len(view.Items)-count)
	}
}
func renderImportedDate(b *strings.Builder, accent string, r Rect, day time.Time, count int) {
	slotBackground(b, r, "CALENDAR · LOCAL FILE", accent)
	fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Georgia,serif" font-size="39" font-weight="700" fill="%s">%d</text><text x="%d" y="%d" font-family="Georgia,serif" font-size="16" fill="%s">%s</text><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="11" fill="%s">%s · %d events</text>`, r.X+14, r.Y+69, accent, day.Day(), r.X+78, r.Y+51, black, day.Format("January 2006"), r.X+78, r.Y+69, black, day.Format("Monday"), count)
	if r.H >= 200 {
		step := (r.W - 24) / 7
		if step > 44 {
			step = 44
		}
		for i, label := range []string{"M", "T", "W", "T", "F", "S", "S"} {
			fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="10" fill="%s">%s</text>`, r.X+12+step/2+i*step, r.Y+102, green, label)
		}
		first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
		offset := (int(first.Weekday()) + 6) % 7
		last := first.AddDate(0, 1, -1).Day()
		for d := 1; d <= last; d++ {
			pos := d - 1 + offset
			x := r.X + 12 + step/2 + pos%7*step
			y := r.Y + 126 + pos/7*23
			fill := black
			if d == day.Day() {
				fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="10" fill="%s"/>`, x, y-4, accent)
				if accent != yellow {
					fill = white
				}
			}
			fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="10" fill="%s">%d</text>`, x, y, fill, d)
		}
	}
}
