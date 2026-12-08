package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"strings"
	"time"
)

// The bundled sources are the Met Open Access API's public-domain small
// originals. Every record retains per-work attribution and source SHA-256.
// No network request is made to render the museum page.
//
//go:embed museum_assets/*
var museumAssets embed.FS

type MuseumWork struct {
	ID         string
	ObjectID   int
	ShortTitle string
}

var museumWorks = []MuseumWork{
	{"great-wave", 36491, "Under the Wave off Kanagawa"},
	{"wheat-field", 436535, "Wheat Field with Cypresses"},
	{"ejiri", 56988, "Ejiri in Suruga Province"},
}

func MuseumWorks() []MuseumWork { return append([]MuseumWork(nil), museumWorks...) }
func museumWorkKnown(id string) bool {
	for _, w := range museumWorks {
		if w.ID == id {
			return true
		}
	}
	return false
}
func museumWorkFor(selection string, now time.Time) (MuseumWork, error) {
	if selection == "daily" {
		// UTC date ordinal modulo the curated collection; floor for pre-epoch dates.
		day := now.UTC().Truncate(24*time.Hour).Unix() / 86400
		n := int64(len(museumWorks))
		i := (day%n + n) % n
		return museumWorks[i], nil
	}
	for _, w := range museumWorks {
		if selection == w.ID {
			return w, nil
		}
	}
	return MuseumWork{}, errors.New("unknown museum artwork")
}

type museumRecord struct {
	ObjectID     int    `json:"objectID"`
	Title        string `json:"title"`
	Artist       string `json:"artistDisplayName"`
	Date         string `json:"objectDate"`
	PublicDomain bool   `json:"isPublicDomain"`
	SHA256       string `json:"sha256"`
}

func museumSource(work MuseumWork) (museumRecord, []byte, error) {
	var rec museumRecord
	prefix := fmt.Sprintf("museum_assets/%d", work.ObjectID)
	meta, e := museumAssets.ReadFile(prefix + ".json")
	if e != nil {
		return rec, nil, e
	}
	if e = json.Unmarshal(meta, &rec); e != nil || rec.ObjectID != work.ObjectID || !rec.PublicDomain || rec.Artist == "" || rec.Date == "" || rec.Title == "" {
		return rec, nil, errors.New("museum artwork record is not verified")
	}
	data, e := museumAssets.ReadFile(prefix + ".jpg")
	if e != nil {
		return rec, nil, e
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != rec.SHA256 {
		return rec, nil, errors.New("museum source digest mismatch")
	}
	return rec, data, nil
}

// MuseumCaptionSVG builds a fixed, reproducible caption plate for the local
// Go PNG compositor. The plate is rasterized offline with the same six-ink
// tool as other samples, avoiding font or browser dependencies at runtime.
func MuseumCaptionSVG(id string) (string, error) {
	work, e := museumWorkFor(id, time.Time{})
	if e != nil {
		return "", e
	}
	rec, _, e := museumSource(work)
	if e != nil {
		return "", e
	}
	s := Scene{Title: work.ShortTitle}
	var b strings.Builder
	officeStart(&b, s, "Museum caption plate for an attributed public-domain artwork.")
	line(&b, 32, 409, 768, 409, 1, black)
	officeText(&b, 44, 437, 22, black, "start", "Georgia,serif", work.ShortTitle)
	label(&b, 44, 458, black, "start", rec.Artist+"  ·  "+rec.Date)
	label(&b, 768, 436, green, "end", "THE MET  /  OPEN ACCESS")
	label(&b, 768, 458, black, "end", "PUBLIC DOMAIN  ·  SIX-INK INTERPRETATION")
	b.WriteString("</svg>")
	return b.String(), nil
}
func RenderMuseum(s Scene, now time.Time) ([]byte, error) { return renderMuseum(s, now, nil) }
func renderMuseum(s Scene, now time.Time, t *Theme) ([]byte, error) {
	if e := ValidateScene(s); e != nil {
		return nil, e
	}
	if s.Kind != "museum" {
		return nil, errors.New("museum scene required")
	}
	work, e := museumWorkFor(s.MuseumWork, now)
	if e != nil {
		return nil, e
	}
	_, source, e := museumSource(work)
	if e != nil {
		return nil, e
	}
	// Contain rather than crop: preserve the complete museum image, pulled
	// through the same bounded gallery decoder and deterministic palette mapper.
	width, height, x, y := 768, 448, 16, 16
	if s.MuseumCaption {
		width, height, x, y = 736, 380, 32, 16
	}
	rendered, e := renderPhotoAt(source, "contain", "ordered", width, height)
	if e != nil {
		return nil, e
	}
	art, e := png.Decode(bytes.NewReader(rendered))
	if e != nil {
		return nil, e
	}
	out := image.NewPaletted(image.Rect(0, 0, 800, 480), photoPalette)
	bg := uint8(1)
	if t != nil {
		bg = inkIndex(t.Background)
	}
	fillPaletted(out, bg)
	if s.MuseumCaption {
		data, e := museumAssets.ReadFile("museum_assets/" + work.ID + "-caption.png")
		if e != nil {
			return nil, e
		}
		caption, e := png.Decode(bytes.NewReader(data))
		if e != nil || caption.Bounds().Dx() != 800 || caption.Bounds().Dy() != 480 {
			return nil, errors.New("invalid local museum caption plate")
		}
		if t == nil {
			draw.Draw(out, image.Rect(0, 400, 800, 480), caption, image.Pt(0, 400), draw.Src)
		} else {
			// Only the caption plate is themed. The separately rendered artwork
			// rectangle (including its own preserved mat) is never recolored.
			for y := 400; y < 480; y++ {
				for x := 0; x < 800; x++ {
					r, g, b, _ := caption.At(x, y).RGBA()
					original := fmt.Sprintf("#%02X%02X%02X", r/257, g/257, b/257)
					role := t.Text
					if original == white {
						role = t.Background
					} else if original == green {
						if ThemeContrast(t.Secondary, t.Background) >= 4.5 {
							role = t.Secondary
						}
					}
					out.SetColorIndex(x, y, inkIndex(role))
				}
			}
		}
		for i, ink := range inks {
			accent := s.Accent
			if t != nil {
				accent = t.Accent
			}
			if strings.EqualFold(ink.Hex, accent) {
				for yy := 420; yy < 461; yy++ {
					for xx := 32; xx < 38; xx++ {
						out.SetColorIndex(xx, yy, uint8(i))
					}
				}
				break
			}
		}
	}
	draw.Draw(out, image.Rect(x, y, x+width, y+height), art, art.Bounds().Min, draw.Src)
	var b bytes.Buffer
	e = png.Encode(&b, out)
	return b.Bytes(), e
}
