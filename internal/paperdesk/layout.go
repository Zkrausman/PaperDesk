package paperdesk

import (
	"fmt"
	"strings"
)

type Rect struct{ X, Y, W, H int }

// LayoutSlots returns the ordered, non-overlapping widget regions. Empty
// template is the legacy M1 layout; explicit templates fill available slots.
func LayoutSlots(template string, count int) ([]Rect, error) {
	if count < 1 || count > 3 {
		return nil, fmt.Errorf("layout needs 1–3 widgets")
	}
	switch template {
	case "classic", "mirror", "columns":
	default:
		return nil, fmt.Errorf("unknown template %q", template)
	}
	if count == 1 {
		return []Rect{{32, 166, 736, 276}}, nil
	}
	if template == "columns" {
		width := (736 - (count-1)*16) / count
		slots := make([]Rect, count)
		for i := range slots {
			slots[i] = Rect{32 + i*(width+16), 166, width, 276}
		}
		return slots, nil
	}
	if count == 2 {
		if template == "mirror" {
			return []Rect{{306, 166, 462, 276}, {32, 166, 258, 276}}, nil
		}
		return []Rect{{32, 166, 462, 276}, {510, 166, 258, 276}}, nil
	}
	if template == "mirror" {
		return []Rect{{306, 166, 462, 276}, {32, 166, 258, 130}, {32, 310, 258, 132}}, nil
	}
	return []Rect{{32, 166, 462, 276}, {510, 166, 258, 130}, {510, 310, 258, 132}}, nil
}

func renderTemplate(b *strings.Builder, scene Scene) {
	slots, _ := LayoutSlots(scene.Template, len(scene.Widgets))
	for i, widget := range scene.Widgets {
		slot := slots[i]
		if widget == "agenda" && (slot.W < 400 || slot.H < 240) {
			renderCompactAgenda(b, scene.Accent, slot)
			continue
		}
		if widget == "calendar" && slot.H >= 240 && slot.W < 300 {
			renderMonth(b, scene.Accent, slot)
			continue
		}
		if widget == "gallery" && slot.H >= 240 && slot.W < 300 {
			renderTallGallery(b, scene.Accent, slot)
			continue
		}
		// The card keeps its aspect ratio and a hard viewport boundary. Its
		// native drawing coordinates are still shared with M1.
		w, h := 258, 132
		if widget == "agenda" {
			w, h = 462, 276
		}
		fmt.Fprintf(b, `<svg x="%d" y="%d" width="%d" height="%d" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" overflow="hidden">`, slot.X, slot.Y, slot.W, slot.H, w, h)
		switch widget {
		case "agenda":
			renderAgendaCard(b, scene.Accent, 1, 1, w-2, h-2)
		case "calendar":
			renderCalendarCard(b, scene.Accent, 1, 1, w-2, h-2)
		case "gallery":
			renderMiniGallery(b, scene.Accent, 1, 1, w-2, h-2)
		}
		b.WriteString(`</svg>`)
	}
}

func slotBackground(b *strings.Builder, r Rect, title, accent string) {
	fmt.Fprintf(b, `<rect x="%d" y="%d" width="%d" height="%d" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/><text x="%d" y="%d" font-family="Arial,sans-serif" font-weight="700" letter-spacing="1" font-size="10" fill="%s">%s</text>`, r.X+1, r.Y+1, r.W-2, r.H-2, white, black, r.X+14, r.Y+22, accent, title)
}
func renderCompactAgenda(b *strings.Builder, accent string, r Rect) {
	slotBackground(b, r, "TODAY'S AGENDA", accent)
	items := []struct{ time, title string }{{"09:30", "A quiet start"}, {"11:00", "Walk by the water"}, {"13:30", "Make something useful"}, {"16:00", "Close the loop"}}
	if r.H < 200 {
		items = items[:2]
	}
	gap := (r.H - 30) / len(items)
	for i, item := range items {
		y := r.Y + 37 + i*gap
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Arial,sans-serif" font-weight="700" font-size="11" fill="%s">%s</text><text x="%d" y="%d" font-family="Georgia,serif" font-weight="700" font-size="14" fill="%s">%s</text>`, r.X+15, y+9, accent, item.time, r.X+15, y+27, black, item.title)
		if i+1 < len(items) {
			fmt.Fprintf(b, `<path d="M%d %dH%d" stroke="%s" stroke-opacity=".35"/>`, r.X+15, y+gap-4, r.X+r.W-15, black)
		}
	}
}
func renderMonth(b *strings.Builder, accent string, r Rect) {
	slotBackground(b, r, "CALENDAR · SAMPLE", accent)
	fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Georgia,serif" font-weight="700" font-size="19" fill="%s">November 2026</text>`, r.X+14, r.Y+49, black)
	step := (r.W - 24) / 7
	for i, label := range []string{"M", "T", "W", "T", "F", "S", "S"} {
		fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="10" fill="%s">%s</text>`, r.X+12+step/2+i*step, r.Y+77, green, label)
	}
	for d := 1; d <= 30; d++ {
		pos := d + 5
		x := r.X + 12 + step/2 + (pos%7)*step
		y := r.Y + 101 + (pos/7)*28
		fill := black
		if d == 23 {
			fmt.Fprintf(b, `<circle cx="%d" cy="%d" r="11" fill="%s"/>`, x, y-4, accent)
			if accent != yellow {
				fill = white
			}
		}
		fmt.Fprintf(b, `<text x="%d" y="%d" text-anchor="middle" font-family="Arial,sans-serif" font-size="11" fill="%s">%d</text>`, x, y, fill, d)
	}
}
func renderTallGallery(b *strings.Builder, accent string, r Rect) {
	slotBackground(b, r, "GALLERY · SAMPLE ART", accent)
	items := []struct{ title, sky, sun, land string }{{"Golden hour", yellow, red, green}, {"Coastal walk", blue, yellow, black}, {"Quiet streets", white, red, blue}}
	for i, item := range items {
		y := r.Y + 35 + i*75
		miniLandscape(b, r.X+14, y, 82, 64, item.sky, item.sun, item.land, i)
		fmt.Fprintf(b, `<text x="%d" y="%d" font-family="Georgia,serif" font-size="14" font-weight="700" fill="%s">%s</text><text x="%d" y="%d" font-family="Arial,sans-serif" font-size="9" fill="%s">LOCAL SAMPLE</text>`, r.X+108, y+26, black, item.title, r.X+108, y+45, accent)
	}
}
