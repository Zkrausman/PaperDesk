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
	Collection string
	Era        string
	Medium     string
	Context    string
}

var museumWorks = []MuseumWork{
	{"great-wave", 36491, "Under the Wave off Kanagawa", "japan", "Edo-period Japan", "Woodblock print", "A towering wave dwarfs boats; distant Mount Fuji anchors Hokusai's series of views."},
	{"wheat-field", 436535, "Wheat Field with Cypresses", "europe", "Late 19th-century Europe", "Oil on canvas", "Painted at Saint-Rémy in 1889, wind-shaped cypresses stand above a field of wheat."},
	{"ejiri", 56988, "Ejiri in Suruga Province", "japan", "Edo-period Japan", "Woodblock print", "A gust scatters travelers' papers as Mount Fuji appears beyond the road."},
	{"water-pitcher", 437881, "Young Woman with a Water Pitcher", "europe", "Dutch Golden Age", "Oil on canvas", "Window light turns a quiet morning ritual into a study of the domestic interior."},
	{"oxbow", 10497, "The Oxbow", "america", "American Romantic landscape", "Oil on canvas", "Storm-struck woods overlook farmland; the river's bend divides the landscape."},
	{"harvesters", 435809, "The Harvesters", "europe", "Netherlandish Renaissance", "Oil on oak", "Harvest labor and midday rest fill a summer landscape from a cycle of the seasons."},
	{"red-fuji", 55736, "South Wind, Clear Sky", "woodblock", "Edo-period Japan", "Woodblock print", "A dawn-red Mount Fuji rises above tiny trees and patterned clouds."},
	{"shono-rain", 36967, "Sudden Shower in Shōno", "woodblock", "Edo-period Japan", "Woodblock print", "Bands of slanting rain sweep across travelers and trees on the Tōkaidō road."},
	{"kanbara-snow", 36937, "Snowy Evening at Kanbara", "woodblock", "Edo-period Japan", "Woodblock print", "Snow softens the slopes and rooftops as small figures travel in the evening."},
	{"ryogoku-twilight", 45294, "Twilight Moon at Ryōgoku Bridge", "woodblock", "Edo-period Japan", "Woodblock print", "The bridge supports cut across the moonlit river, framing the boats and clouds."},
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
func museumCollectionKnown(id string) bool {
	return id == "" || id == "all" || id == "japan" || id == "europe" || id == "america" || id == "woodblock"
}
func museumCandidates(selection, collection string, now time.Time) ([]MuseumWork, error) {
	if !museumCollectionKnown(collection) {
		return nil, errors.New("unknown museum collection")
	}
	if selection != "daily" {
		for _, work := range museumWorks {
			if selection == work.ID {
				return []MuseumWork{work}, nil
			}
		}
		return nil, errors.New("unknown museum artwork")
	}
	var group []MuseumWork
	for _, work := range museumWorks {
		if (collection == "" || collection == "all") && work.Collection != "woodblock" || work.Collection == collection || collection == "woodblock" && work.ID == "ejiri" {
			group = append(group, work)
		}
	}
	if len(group) == 0 {
		return nil, errors.New("empty museum collection")
	}
	day := now.UTC().Truncate(24*time.Hour).Unix() / 86400
	n := int64(len(group))
	i := int((day%n + n) % n)
	return append(append([]MuseumWork{}, group[i:]...), group[:i]...), nil
}
func museumWorkFor(selection string, now time.Time) (MuseumWork, error) {
	works, e := museumCandidates(selection, "all", now)
	if e != nil {
		return MuseumWork{}, e
	}
	return works[0], nil
}

type museumRecord struct {
	ObjectID     int    `json:"objectID"`
	Title        string `json:"title"`
	Artist       string `json:"artistDisplayName"`
	Date         string `json:"objectDate"`
	Period       string `json:"period"`
	PublicDomain bool   `json:"isPublicDomain"`
	SHA256       string `json:"sha256"`
	URL          string `json:"objectURL"`
	Credit       string `json:"creditLine"`
}

func museumSource(work MuseumWork) (museumRecord, []byte, error) {
	var rec museumRecord
	prefix := fmt.Sprintf("museum_assets/%d", work.ObjectID)
	meta, e := museumAssets.ReadFile(prefix + ".json")
	if e != nil {
		return rec, nil, e
	}
	if e = json.Unmarshal(meta, &rec); e != nil || rec.ObjectID != work.ObjectID || !rec.PublicDomain || rec.Artist == "" || (rec.Date == "" && rec.Period == "") || rec.Title == "" {
		return rec, nil, errors.New("museum artwork record is not verified")
	}
	if rec.Date == "" {
		rec.Date = rec.Period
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
	label(&b, 768, 458, black, "end", "PUBLIC DOMAIN")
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
	candidates, e := museumCandidates(s.MuseumWork, s.MuseumCollection, now)
	if e != nil {
		return nil, e
	}
	return renderMuseumResolved(s, candidates, t)
}
func renderMuseumResolved(s Scene, candidates []MuseumWork, t *Theme) ([]byte, error) {
	return renderMuseumCandidates(candidates, func(work MuseumWork, fallback bool) ([]byte, error) { return renderMuseumWork(s, work, t, fallback) }, func() ([]byte, error) { return museumOfflineFrame(t) })
}
func renderMuseumCandidates(candidates []MuseumWork, render func(MuseumWork, bool) ([]byte, error), offline func() ([]byte, error)) ([]byte, error) {
	for i, work := range candidates {
		if rendered, e := render(work, i > 0); e == nil {
			return rendered, nil
		}
	}
	// Fixed selections are never silently replaced. Daily alternatives are
	// restricted to the already-verified local collection.
	return offline()
}
func renderMuseumWork(s Scene, work MuseumWork, t *Theme, fallback bool) ([]byte, error) {
	_, source, e := museumSource(work)
	if e != nil {
		return nil, e
	}
	if s.MuseumContext || fallback {
		return renderMuseumContext(s, work, source, t, fallback)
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
	if s.MuseumCaption && !s.ShowFooter {
		solidInkRect(out, image.Rect(0, 407, 800, 412), bg)
	}
	displayMatChrome(out, s, t)
	draw.Draw(out, image.Rect(x, y, x+width, y+height), art, art.Bounds().Min, draw.Src)
	var b bytes.Buffer
	e = png.Encode(&b, out)
	return b.Bytes(), e
}
