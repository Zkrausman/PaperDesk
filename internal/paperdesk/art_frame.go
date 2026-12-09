package paperdesk

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"
)

type ArtFrame struct {
	Mat       int    `json:"mat"`
	Border    int    `json:"border"`
	MatInk    string `json:"matInk"`
	BorderInk string `json:"borderInk"`
	Fit       string `json:"fit"`
	ThemeInks bool   `json:"themeInks,omitempty"`
}

func artFrameKind(kind string) bool {
	return kind == "gallery" || kind == "museum" || kind == "ambient" || kind == "generative" || kind == "seasonal"
}
func validateArtFrame(s Scene) error {
	f := s.ArtFrame
	if f == nil {
		return nil
	}
	if !artFrameKind(s.Kind) {
		return errors.New("framing is available only for art pages")
	}
	if f.Mat < 0 || f.Mat > 64 || f.Border != 0 && f.Border != 2 && f.Border != 6 || !isInk(f.MatInk) || !isInk(f.BorderInk) || f.Fit != "contain" && f.Fit != "cover" {
		return errors.New("invalid art frame: mat 0–64, border 0/2/6, six inks, contain or cover")
	}
	if (s.Kind == "museum" || s.Kind == "seasonal") && f.Fit != "contain" {
		return errors.New("museum and seasonal framing preserve the entire artwork")
	}
	return nil
}
func DefaultArtFrame() *ArtFrame {
	return &ArtFrame{Mat: 0, Border: 0, MatInk: white, BorderInk: black, Fit: "contain", ThemeInks: true}
}

// Theme-following surrounds change only the mat and rule, never art pixels.
func themedArtFrame(frame *ArtFrame, t *Theme) *ArtFrame {
	if frame == nil || t == nil || !frame.ThemeInks {
		return frame
	}
	f := *frame
	f.MatInk = t.Background
	f.BorderInk = t.Text
	return &f
}
func artDisplayArea(s Scene) image.Rectangle {
	top, bottom := 0, 480
	if s.ShowHeader {
		top = 24
	}
	if s.ShowFooter {
		bottom = 424
	}
	return image.Rect(0, top, 800, bottom)
}
func frameRects(area image.Rectangle, f *ArtFrame) (image.Rectangle, image.Rectangle) {
	outer := area.Inset(f.Mat)
	return outer, outer.Inset(f.Border)
}

// Frames themselves are a user-selected six-ink artwork surround. Keep their
// exact colors and protected artwork outside theme role recoloring.
func beginSVGArtFrame(b *strings.Builder, area image.Rectangle, f *ArtFrame, view string) {
	outer, inner := frameRects(area, f)
	b.WriteString("<g>")
	rect(b, area.Min.X, area.Min.Y, area.Dx(), area.Dy(), strings.ToUpper(f.MatInk))
	if f.Border > 0 {
		rect(b, outer.Min.X, outer.Min.Y, outer.Dx(), outer.Dy(), strings.ToUpper(f.BorderInk))
	}
	fit := "meet"
	if f.Fit == "cover" {
		fit = "slice"
	}
	fmt.Fprintf(b, `<svg x="%d" y="%d" width="%d" height="%d" viewBox="%s" preserveAspectRatio="xMidYMid %s" overflow="hidden">`, inner.Min.X, inner.Min.Y, inner.Dx(), inner.Dy(), view, fit)
}
func endSVGArtFrame(b *strings.Builder) { b.WriteString("</svg></g>") }
func designRasterArt(out *image.Paletted, area image.Rectangle, f *ArtFrame, render func(width, height int, mat uint8) ([]byte, error)) error {
	outer, inner := frameRects(area, f)
	if inner.Empty() {
		return errors.New("frame leaves no artwork area")
	}
	mat := inkIndex(f.MatInk)
	solidInkRect(out, area, mat)
	if f.Border > 0 {
		solidInkRect(out, outer, inkIndex(f.BorderInk))
	}
	data, e := render(inner.Dx(), inner.Dy(), mat)
	if e != nil {
		return e
	}
	art, e := png.Decode(bytes.NewReader(data))
	if e != nil || art.Bounds().Dx() != inner.Dx() || art.Bounds().Dy() != inner.Dy() {
		return errors.New("invalid art raster")
	}
	draw.Draw(out, inner, art, art.Bounds().Min, draw.Src)
	return nil
}
func rasterArtArea(s Scene, caption bool) image.Rectangle {
	top, bot := 0, 480
	if s.ShowHeader {
		top = 16
	}
	if caption {
		bot = 400
	} else if s.ShowFooter {
		bot = 464
	}
	return image.Rect(0, top, 800, bot)
}
