package paperdesk

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

type themeShape struct {
	token         int
	tag           string
	x, y, w, h, r float64
	fill          string
}
type themeViewport struct{ shapes []themeShape }
type themeScope struct {
	protected bool
	view      *themeViewport
}

func attrValue(e xml.StartElement, key string) string {
	for _, a := range e.Attr {
		if a.Name.Local == key {
			return a.Value
		}
	}
	return ""
}
func attrFloat(e xml.StartElement, key string) float64 {
	v, _ := strconv.ParseFloat(attrValue(e, key), 64)
	return v
}
func setAttr(e *xml.StartElement, key, value string) {
	for i := range e.Attr {
		if e.Attr[i].Name.Local == key {
			e.Attr[i].Value = value
			return
		}
	}
	e.Attr = append(e.Attr, xml.Attr{Name: xml.Name{Local: key}, Value: value})
}
func mappedThemeInk(s Scene, t Theme, e xml.StartElement, v string) string {
	v = strings.ToUpper(v)
	if v == black {
		return t.Text
	}
	if v == white {
		return t.Background
	}
	// Retain the high/low semantic distinction in forecast and legacy
	// solar times; lettering will fall back to readable Text if necessary.
	if e.Name.Local == "text" && (s.Kind == "weather" || s.Kind == "astronomy") {
		y := attrFloat(e, "y")
		if (s.Kind == "weather" && (y == 264 || y == 309)) || (s.Kind == "astronomy" && s.SkyView != "tonight" && y == 306) {
			if v == red {
				return t.Accent
			}
			if v == blue {
				return t.Secondary
			}
		}
	}
	if v == strings.ToUpper(s.Accent) {
		return t.Accent
	}
	if v == red || v == yellow {
		return t.Accent
	}
	if v == blue || v == green {
		return t.Secondary
	}
	return v
}
func (s themeShape) contains(x, y float64) bool {
	if s.tag == "rect" {
		return x >= s.x && x <= s.x+s.w && y >= s.y && y <= s.y+s.h
	}
	return math.Hypot(x-s.x, y-s.y) <= s.r
}
func readableInk(preferred, bg string, t Theme) (string, bool) {
	if isInk(preferred) && ThemeContrast(preferred, bg) >= 4.5 {
		return preferred, true
	}
	for _, c := range []string{t.Text, t.Background, black, white, yellow, blue} {
		if ThemeContrast(c, bg) >= 4.5 {
			return c, true
		}
	}
	return "", false
}

// Theme chrome without altering protected artwork groups or the actual
// chart's color encoding. We transform only our own generated SVG tokens;
// no user-provided XML, CSS, image reference or remote URL is interpreted.
func themeSVG(data []byte, s Scene, t Theme) ([]byte, error) {
	if e := ValidateTheme(t); e != nil {
		return nil, e
	}
	t = normalizedTheme(t)
	dec := xml.NewDecoder(bytes.NewReader(data))
	var tokens []xml.Token
	var scopes []themeScope
	for {
		token, e := dec.RawToken()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch el := token.(type) {
		case xml.StartElement:
			el = el.Copy()
			scope := themeScope{view: &themeViewport{}}
			if len(scopes) > 0 {
				scope = scopes[len(scopes)-1]
			}
			if el.Name.Local == "svg" {
				scope.view = &themeViewport{}
			}
			// All g elements in native scenes are immutable illustration/map
			// groups. defs/clip paths must retain their original geometry.
			if el.Name.Local == "g" || el.Name.Local == "defs" {
				scope.protected = true
			}
			scopes = append(scopes, scope)
			if !scope.protected {
				for i := range el.Attr {
					a := &el.Attr[i]
					if (a.Name.Local == "fill" || a.Name.Local == "stroke") && isInk(a.Value) {
						a.Value = mappedThemeInk(s, t, el, a.Value)
					}
				}
				if el.Name.Local == "text" {
					// The legacy renderer has several translucent labels. A selected
					// theme uses full contrast for text, not mixed anti-ink opacities.
					filtered := el.Attr[:0]
					for _, a := range el.Attr {
						if a.Name.Local != "opacity" {
							filtered = append(filtered, a)
						}
					}
					el.Attr = filtered
					x, y := attrFloat(el, "x"), attrFloat(el, "y")-.35*attrFloat(el, "font-size")
					bg := t.Background
					index := -1
					for i := len(scope.view.shapes) - 1; i >= 0; i-- {
						if scope.view.shapes[i].contains(x, y) {
							bg = scope.view.shapes[i].fill
							index = i
							break
						}
					}
					foreground, ok := readableInk(attrValue(el, "fill"), bg, t)
					if !ok && index >= 0 {
						// A red/green badge can have no ≥4.5 text ink in this physical
						// palette. Use the validated solid text/background contrast pair
						// for this badge, retaining the accent on its outline.
						r := &scope.view.shapes[index]
						shape := tokens[r.token].(xml.StartElement)
						setAttr(&shape, "fill", t.Text)
						setAttr(&shape, "stroke", t.Accent)
						r.fill = t.Text
						tokens[r.token] = shape
						foreground = t.Background
						ok = true
					}
					if !ok {
						foreground = t.Text
					}
					setAttr(&el, "fill", foreground)
				}
				if fill := attrValue(el, "fill"); isInk(fill) {
					switch el.Name.Local {
					case "rect":
						scope.view.shapes = append(scope.view.shapes, themeShape{token: len(tokens), tag: "rect", x: attrFloat(el, "x"), y: attrFloat(el, "y"), w: attrFloat(el, "width"), h: attrFloat(el, "height"), fill: fill})
					case "circle":
						scope.view.shapes = append(scope.view.shapes, themeShape{token: len(tokens), tag: "circle", x: attrFloat(el, "cx"), y: attrFloat(el, "cy"), r: attrFloat(el, "r"), fill: fill})
					}
				}
			}
			tokens = append(tokens, el)
		case xml.EndElement:
			if len(scopes) == 0 {
				return nil, errors.New("invalid native SVG scope")
			}
			scopes = scopes[:len(scopes)-1]
			tokens = append(tokens, el)
		default:
			tokens = append(tokens, xml.CopyToken(token))
		}
	}
	if len(scopes) != 0 {
		return nil, errors.New("unclosed native SVG scope")
	}
	var b bytes.Buffer
	enc := xml.NewEncoder(&b)
	for _, token := range tokens {
		if e := enc.EncodeToken(token); e != nil {
			return nil, e
		}
	}
	if e := enc.Flush(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func inkIndex(hex string) uint8 {
	for i, v := range inks {
		if strings.EqualFold(v.Hex, hex) {
			return uint8(i)
		}
	}
	return 0
}
func fillPaletted(out *image.Paletted, c uint8) {
	for i := range out.Pix {
		out.Pix[i] = c
	}
}
func solidInkRect(out *image.Paletted, r image.Rectangle, c uint8) {
	r = r.Intersect(out.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			out.SetColorIndex(x, y, c)
		}
	}
}

// Optional unlabeled rules in the surrounding mat, not over the image.
func displayMatChrome(out *image.Paletted, s Scene, t *Theme) {
	accent := inkIndex(s.Accent)
	if t != nil {
		accent = inkIndex(t.Accent)
	}
	if s.ShowHeader {
		solidInkRect(out, image.Rect(16, 8, 784, 13), accent)
	}
	if s.ShowFooter {
		solidInkRect(out, image.Rect(16, 467, 784, 472), accent)
	}
}
func mattedPhoto(p *PhotoLibrary, s Scene, index int, t *Theme) ([]byte, error) {
	if index < 0 || index >= len(s.PhotoIDs) {
		return nil, errors.New("photo index out of range")
	}
	s.ArtFrame = themedArtFrame(s.ArtFrame, t)
	if s.ArtFrame != nil {
		out := image.NewPaletted(image.Rect(0, 0, 800, 480), photoPalette)
		bg := uint8(1)
		if t != nil {
			bg = inkIndex(t.Background)
		}
		fillPaletted(out, bg)
		e := designRasterArt(out, rasterArtArea(s, false), s.ArtFrame, func(w, h int, mat uint8) ([]byte, error) {
			return p.renderAtMat(s.PhotoIDs[index], s.PhotoFit, s.PhotoDither, w, h, mat)
		})
		if e != nil {
			return nil, e
		}
		displayMatChrome(out, s, t)
		var b bytes.Buffer
		e = png.Encode(&b, out)
		return b.Bytes(), e
	}
	const w, h = 768, 448
	mat := uint8(1)
	if t != nil {
		mat = inkIndex(t.Background)
	}
	raw, e := p.renderAtMat(s.PhotoIDs[index], s.PhotoFit, s.PhotoDither, w, h, mat)
	if e != nil {
		return nil, e
	}
	art, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	out := image.NewPaletted(image.Rect(0, 0, 800, 480), photoPalette)
	bg := uint8(1)
	if t != nil {
		bg = inkIndex(t.Background)
	}
	fillPaletted(out, bg)
	displayMatChrome(out, s, t)
	draw.Draw(out, image.Rect(16, 16, 784, 464), art, art.Bounds().Min, draw.Src)
	var b bytes.Buffer
	e = png.Encode(&b, out)
	return b.Bytes(), e
}
func (c *LocalContent) RenderWithTheme(s Scene, photoIndex int, t *Theme) ([]byte, string, error) {
	if t == nil {
		return c.Render(s, photoIndex)
	}
	if e := ValidateScene(s); e != nil {
		return nil, "", e
	}
	if e := ValidateTheme(*t); e != nil {
		return nil, "", e
	}
	n := normalizedTheme(*t)
	t = &n
	if len(s.PhotoIDs) > 0 {
		b, e := mattedPhoto(c.Photos, s, photoIndex, t)
		return b, "image/png", e
	}
	if photoIndex != 0 {
		return nil, "", errors.New("photo index requires selected photos")
	}
	if s.Kind == "seasonal" {
		b, e := RenderSeasonalArt(s, c.seasonalState(c.now(), s.SeasonalMode), t)
		return b, "image/png", e
	}
	if s.Kind == "museum" {
		b, e := c.renderMuseum(s, t)
		return b, "image/png", e
	}
	s.themeActive = true
	s.ArtFrame = themedArtFrame(s.ArtFrame, t)
	data, kind, e := c.Render(s, photoIndex)
	if e != nil {
		return nil, "", e
	}
	if !strings.HasPrefix(kind, "image/svg+xml") {
		return nil, "", errors.New("unsupported native theme frame")
	}
	rendered, e := themeSVG(data, s, *t)
	return rendered, kind, e
}

// Representative offline native widget frames for Theme Studio. All
// sample data is synthetic or catalog-only; no provider fetches.
func ThemePreview(t Theme, sample string) ([]byte, string, error) {
	if e := ValidateTheme(t); e != nil {
		return nil, "", e
	}
	now := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	var s Scene
	var svg string
	var e error
	switch sample {
	case "dashboard":
		s = LegacyConfig().Scenes[0]
		s.Title = "The daily edition"
		s.Template = "mirror"
		svg, e = RenderSVG(s)
	case "custom":
		s = CustomSampleScene()
		high, low := 12.0, 4.0
		w := WeatherSnapshot{Version: 1, Synthetic: true, Place: "Illustration Coast", Zone: "UTC", IssuedAt: now, Days: []WeatherDay{{Date: now.Format("2006-01-02"), HighC: &high, LowC: &low}}}
		svg, e = RenderCustom(s, CustomData{Forecast: &w, Weather: w.Status(now), Now: now})
	case "weather":
		s = DefaultConfig().Scenes[0]
		s.Title = "The week ahead"
		w := WeatherSnapshot{Version: 1, Synthetic: true, Place: "Illustration Coast", Zone: "UTC", IssuedAt: now}
		for i, high := range []float64{12, 11, 8, 7, 9, 13, 14} {
			low := high - 8
			rain := []int{10, 25, 85, 65, 15, 5, 20}[i]
			w.Days = append(w.Days, WeatherDay{Date: now.AddDate(0, 0, i).Format("2006-01-02"), HighC: &high, LowC: &low, Rain: &rain})
		}
		svg, e = RenderWeather(s, &w, now)
	case "seasonal":
		s = SeasonalArtScene()
		s.SeasonalMode = "winter"
		b, e := RenderSeasonalArt(s, ResolveSeasonal(now, OfficeProfile{}, "winter"), &t)
		return b, "image/png", e
	case "ambient":
		s = DefaultConfig().Scenes[1]
		svg, e = RenderSVG(s)
	case "generative":
		s = DefaultConfig().Scenes[2]
		svg, e = RenderGenerative(s, now)
	case "gallery":
		s = LegacyConfig().Scenes[1]
		svg, e = RenderSVG(s)
	case "sky":
		s = DefaultConfig().Scenes[3]
		s.themeActive = true
		q := SkyQuery{City: "Greenwich · example", Zone: "Europe/London", Date: "2026-12-08", LocalTime: "21:00", Lat: 51.48, Lon: 0, At: time.Date(2026, 12, 8, 21, 0, 0, 0, time.UTC)}
		svg, e = RenderTonightSky(s, q, nil, SkyStatus{Configured: true, USNO: "offline", JPL: "offline"})
	case "museum":
		s = DefaultConfig().Scenes[4]
		s.MuseumWork = "great-wave"
		b, e := renderMuseum(s, now, &t)
		return b, "image/png", e
	default:
		return nil, "", fmt.Errorf("unknown native theme preview")
	}
	if e != nil {
		return nil, "", e
	}
	b, e := themeSVG([]byte(svg), s, t)
	return b, "image/svg+xml; charset=utf-8", e
}
