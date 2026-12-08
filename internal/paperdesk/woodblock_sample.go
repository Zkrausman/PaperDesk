package paperdesk

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"time"
)

type woodblockSample struct{ theme, id, title, artist string }

var woodblockSamples = []woodblockSample{
	{"CLEAR", "red-fuji", "South Wind, Clear Sky", "Katsushika Hokusai"},
	{"WIND", "ejiri", "Ejiri in Suruga Province", "Katsushika Hokusai"},
	{"RAIN", "shono-rain", "Sudden Shower in Shōno", "Utagawa Hiroshige"},
	{"SNOW", "kanbara-snow", "Snowy Evening at Kanbara", "Utagawa Hiroshige"},
	{"TWILIGHT", "ryogoku-twilight", "Twilight Moon at Ryōgoku Bridge", "Utagawa Hiroshige"},
}

func woodblockPosition(i int) (int, int) { return 24 + (i%3)*252, 72 + (i/3)*188 }
func WoodblockContactSheetSVG() string {
	var b strings.Builder
	officeStart(&b, Scene{Title: "Weather in Woodblock"}, "Five Met Open Access prints rendered through the six-ink compositor; a thematic contact sheet.")
	rect(&b, 0, 0, 800, 7, blue)
	label(&b, 24, 29, blue, "start", "PAPERDESK  /  THE COLLECTION")
	officeText(&b, 24, 54, 28, black, "start", "Georgia,serif", "Weather in Woodblock")
	label(&b, 776, 30, black, "end", "FIVE THEMATICS · EDO JAPAN")
	for i, w := range woodblockSamples {
		x, y := woodblockPosition(i)
		rect(&b, x, y, 236, 132, white)
		line(&b, x, y+136, x+236, y+136, 1, black)
		label(&b, x, y+151, blue, "start", w.theme)
		title := w.title
		if w.id == "ryogoku-twilight" {
			title = "Twilight Moon at Ryōgoku"
		}
		officeText(&b, x, y+168, 15, black, "start", "Georgia,serif", title)
		officeText(&b, x, y+181, 10, black, "start", "Arial,sans-serif", w.artist)
	}
	x, y := woodblockPosition(5)
	rect(&b, x, y, 236, 181, black)
	label(&b, x+14, y+29, yellow, "start", "THE ART OF WEATHER")
	for i, v := range []string{"Fresh forecast chooses", "a corresponding print.", "", "Stale or unknown?", "Daily rotation.", "", "Twilight is approximate."} {
		if v != "" {
			officeText(&b, x+14, y+51+18*i, 13, white, "start", "Arial,sans-serif", v)
		}
	}
	line(&b, 24, 455, 776, 455, 1, black)
	label(&b, 24, 473, black, "start", "THE MET · OPEN ACCESS · PUBLIC DOMAIN")
	label(&b, 776, 473, black, "end", "800 × 480 / SIX INKS")
	b.WriteString("</svg>")
	return b.String()
}
func RenderWoodblockContactSheet(plate []byte) ([]byte, error) {
	base, e := png.Decode(bytes.NewReader(plate))
	if e != nil || base.Bounds().Dx() != 800 || base.Bounds().Dy() != 480 {
		return nil, errors.New("invalid sample plate")
	}
	out := image.NewPaletted(image.Rect(0, 0, 800, 480), photoPalette)
	draw.Draw(out, out.Bounds(), base, base.Bounds().Min, draw.Src)
	for i, w := range woodblockSamples {
		work, e := museumWorkFor(w.id, time.Time{})
		if e != nil {
			return nil, e
		}
		_, data, e := museumSource(work)
		if e != nil {
			return nil, e
		}
		art, e := renderPhotoAt(data, "contain", "ordered", 236, 132)
		if e != nil {
			return nil, e
		}
		img, e := png.Decode(bytes.NewReader(art))
		if e != nil {
			return nil, e
		}
		x, y := woodblockPosition(i)
		draw.Draw(out, image.Rect(x, y, x+236, y+132), img, img.Bounds().Min, draw.Src)
	}
	var b bytes.Buffer
	e = png.Encode(&b, out)
	return b.Bytes(), e
}
