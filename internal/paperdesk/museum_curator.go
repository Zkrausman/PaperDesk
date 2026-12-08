package paperdesk

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"strings"
	"time"
)

type MuseumInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Date        string `json:"date"`
	Collection  string `json:"collection"`
	Era         string `json:"era"`
	Medium      string `json:"medium"`
	Context     string `json:"context"`
	Source      string `json:"source"`
	Credit      string `json:"credit"`
	Institution string `json:"institution"`
	Rights      string `json:"rights"`
}
type MuseumSelection struct {
	Catalog         []MuseumInfo `json:"catalog"`
	Selected        *MuseumInfo  `json:"selected,omitempty"`
	Fallback        bool         `json:"fallback"`
	SelectionReason string       `json:"selectionReason,omitempty"`
}

func museumInfo(w MuseumWork) (MuseumInfo, error) {
	r, _, e := museumSource(w)
	if e != nil || !validMuseumInstitution(r) || r.Credit == "" {
		return MuseumInfo{}, errors.New("unverified artwork metadata")
	}
	institution, rights := "The Met / Open Access", "Public domain / CC0"
	if r.Provider == "loc" {
		institution = "Library of Congress"
		rights = r.PublicDomainBasis + "; " + r.RightsAdvisory
	}
	return MuseumInfo{ID: w.ID, Title: w.ShortTitle, Artist: r.Artist, Date: r.Date, Collection: w.Collection, Era: w.Era, Medium: w.Medium, Context: w.Context, Source: r.URL, Credit: r.Credit, Institution: institution, Rights: rights}, nil
}

// The injected check makes corrupt/missing local assets independently testable.
func firstVerifiedMuseum(candidates []MuseumWork, check func(MuseumWork) bool) (MuseumWork, bool, bool) {
	for i, w := range candidates {
		if check(w) {
			return w, i > 0, true
		}
	}
	return MuseumWork{}, false, false
}
func museumSelection(selection, collection string, now time.Time, caption, context bool) (MuseumSelection, error) {
	candidates, e := museumCandidates(selection, collection, now)
	if e != nil {
		return MuseumSelection{}, e
	}
	return museumSelectionResolved(candidates, "", caption, context)
}
func museumSelectionResolved(candidates []MuseumWork, reason string, caption, context bool) (MuseumSelection, error) {
	result := MuseumSelection{Catalog: []MuseumInfo{}, SelectionReason: reason}
	for _, w := range museumWorks {
		if info, e := museumInfo(w); e == nil {
			result.Catalog = append(result.Catalog, info)
		}
	}
	chosen, fallback, ok := firstVerifiedMuseum(candidates, func(w MuseumWork) bool {
		if _, e := museumInfo(w); e != nil {
			return false
		}
		if context || w.ID != candidates[0].ID {
			_, e := museumPlate(w.ID+"-context.png", nil)
			return e == nil
		}
		if caption {
			_, e := museumPlate(w.ID+"-caption.png", nil)
			return e == nil
		}
		return true
	})
	if ok {
		info, e := museumInfo(chosen)
		if e == nil {
			result.Selected = &info
		}
	}
	result.Fallback = fallback || !ok
	return result, nil
}
func (c *LocalContent) museumRoute(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/museum", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		selection := q.Get("work")
		if selection == "" {
			selection = "daily"
		}
		candidates, reason, e := c.museumDecision(selection, q.Get("collection"), c.now())
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		result, e := museumSelectionResolved(candidates, reason, q.Get("caption") == "true", q.Get("context") == "true")
		if e != nil {
			writeError(w, 422, e.Error())
			return
		}
		writeJSON(w, 200, result)
	})
}

func MuseumContextSVG(id string) (string, error) {
	w, e := museumWorkFor(id, time.Time{})
	if e != nil {
		return "", e
	}
	info, e := museumInfo(w)
	if e != nil {
		return "", e
	}
	var b strings.Builder
	officeStart(&b, Scene{Title: w.ShortTitle}, "A curated museum plate for the native local six-ink compositor.")
	rect(&b, 0, 0, 800, 8, blue)
	label(&b, 24, 39, blue, "start", "THE COLLECTION")
	label(&b, 776, 39, black, "end", "CURATOR'S CARD")
	line(&b, 24, 57, 776, 57, 1, black)
	line(&b, 510, 75, 510, 440, 2, black)
	rect(&b, 524, 79, 5, 28, green)
	for i, v := range customLines(w.ShortTitle, 18, 3) {
		officeText(&b, 540, 96+27*i, 23, black, "start", "Georgia,serif", v)
	}
	for i, v := range customLines(info.Artist, 27, 2) {
		officeText(&b, 525, 183+20*i, 16, black, "start", "Arial,sans-serif", v)
	}
	label(&b, 525, 224, black, "start", info.Date)
	for i, v := range customLines(w.Era, 28, 2) {
		officeText(&b, 525, 248+17*i, 13, black, "start", "Arial,sans-serif", v)
	}
	officeText(&b, 525, 285, 13, black, "start", "Arial,sans-serif", w.Medium)
	line(&b, 525, 298, 775, 298, 1, black)
	for i, v := range customLines(w.Context, 28, 5) {
		officeText(&b, 525, 322+20*i, 15, black, "start", "Georgia,serif", v)
	}
	line(&b, 24, 451, 776, 451, 1, black)
	sourceLabel := "THE MET · OPEN ACCESS · PUBLIC DOMAIN"
	if info.Institution == "Library of Congress" {
		sourceLabel = "LIBRARY OF CONGRESS · PUBLIC DOMAIN (US)"
	}
	label(&b, 24, 473, black, "start", sourceLabel)
	label(&b, 776, 473, black, "end", "CURATED COLLECTION")
	b.WriteString("</svg>")
	return b.String(), nil
}
func MuseumFallbackSVG() string {
	var b strings.Builder
	officeStart(&b, Scene{Title: "Museum cache unavailable"}, "No verified local artwork; no network fallback.")
	rect(&b, 0, 0, 800, 24, black)
	officeText(&b, 30, 17, 13, white, "start", "Arial,sans-serif", "OFFLINE CACHE FALLBACK")
	rect(&b, 36, 75, 728, 340, white)
	line(&b, 36, 75, 764, 75, 2, black)
	line(&b, 36, 415, 764, 415, 2, black)
	officeText(&b, 400, 205, 35, black, "middle", "Georgia,serif", "Museum cache unavailable")
	officeText(&b, 400, 253, 19, black, "middle", "Arial,sans-serif", "No verified artwork can be displayed.")
	officeText(&b, 400, 288, 15, black, "middle", "Arial,sans-serif", "No external request was made.")
	b.WriteString("</svg>")
	return b.String()
}
func museumPlate(name string, t *Theme) (*image.Paletted, error) {
	data, e := museumAssets.ReadFile("museum_assets/" + name)
	if e != nil {
		return nil, e
	}
	im, e := png.Decode(bytes.NewReader(data))
	if e != nil || im.Bounds().Dx() != 800 || im.Bounds().Dy() != 480 {
		return nil, errors.New("invalid museum plate")
	}
	out := image.NewPaletted(image.Rect(0, 0, 800, 480), photoPalette)
	// Verify every plate pixel and map only chrome, never artwork.
	keys := map[uint32]uint8{}
	for i, c := range photoPalette {
		r, g, b, _ := c.RGBA()
		keys[uint32(r>>8)<<16|uint32(g>>8)<<8|uint32(b>>8)] = uint8(i)
	}
	mapping := [6]uint8{0, 1, 2, 3, 4, 5}
	if t != nil {
		mapping[0] = inkIndex(t.Text)
		mapping[1] = inkIndex(t.Background)
		for i := 2; i < 6; i++ {
			role := t.Accent
			if i == 4 || i == 5 {
				role = t.Secondary
			}
			if ThemeContrast(role, t.Background) < 4.5 {
				role = t.Text
			}
			mapping[i] = inkIndex(role)
		}
	}
	for y := 0; y < 480; y++ {
		for x := 0; x < 800; x++ {
			r, g, b, a := im.At(x, y).RGBA()
			i, ok := keys[uint32(r>>8)<<16|uint32(g>>8)<<8|uint32(b>>8)]
			if !ok || a != 65535 {
				return nil, errors.New("museum plate uses non-device ink")
			}
			out.SetColorIndex(x, y, mapping[i])
		}
	}
	return out, nil
}
func museumOfflineFrame(t *Theme) ([]byte, error) {
	plate, e := museumPlate("museum-fallback.png", t)
	if e != nil {
		return nil, e
	}
	var b bytes.Buffer
	e = png.Encode(&b, plate)
	return b.Bytes(), e
}
func renderMuseumContext(s Scene, w MuseumWork, source []byte, t *Theme, fallback bool) ([]byte, error) {
	plate, e := museumPlate(w.ID+"-context.png", t)
	if e != nil {
		return nil, e
	}
	bg := uint8(1)
	if t != nil {
		bg = inkIndex(t.Background)
	}
	if !s.ShowHeader {
		solidInkRect(plate, image.Rect(0, 0, 800, 59), bg)
	}
	if !s.ShowFooter {
		solidInkRect(plate, image.Rect(0, 449, 800, 454), bg)
		solidInkRect(plate, image.Rect(500, 454, 800, 480), bg)
	}
	if s.ArtFrame != nil {
		if e = designRasterArt(plate, image.Rect(24, 74, 494, 438), s.ArtFrame, func(width, height int, mat uint8) ([]byte, error) {
			return renderMuseumArtMat(w, source, width, height, mat)
		}); e != nil {
			return nil, e
		}
	} else {
		artData, e := renderMuseumArt(w, source, "contain", "ordered", 470, 364)
		if e != nil {
			return nil, e
		}
		art, e := png.Decode(bytes.NewReader(artData))
		if e != nil {
			return nil, e
		}
		draw.Draw(plate, image.Rect(24, 74, 494, 438), art, art.Bounds().Min, draw.Src)
	}

	if fallback {
		badge, e := museumPlate("museum-fallback.png", nil)
		if e != nil {
			return nil, e
		}
		draw.Draw(plate, image.Rect(0, 0, 800, 24), badge, image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	e = png.Encode(&b, plate)
	return b.Bytes(), e
}
