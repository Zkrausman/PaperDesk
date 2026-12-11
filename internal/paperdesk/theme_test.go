package paperdesk

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestThemePresetsAndInvalidRoles(t *testing.T) {
	if len(ThemePresets()) < 6 {
		t.Fatal("missing presets")
	}
	for _, p := range ThemePresets() {
		if e := ValidateTheme(p); e != nil {
			t.Fatal(p, e)
		}
	}
	base := ThemePresets()[1]
	for _, edit := range []func(*Theme){func(t *Theme) { t.Background = "#123456" }, func(t *Theme) { t.Text = t.Background }, func(t *Theme) { t.Accent = t.Background }, func(t *Theme) { t.Secondary = t.Background }, func(t *Theme) { t.Name = "bad\nname" }, func(t *Theme) { t.ID = "bad theme" }, func(t *Theme) { t.Background = red; t.Text = white }} {
		bad := base
		edit(&bad)
		if ValidateTheme(bad) == nil {
			t.Fatal("invalid theme accepted", bad)
		}
	}
	b, _ := json.Marshal(ThemeFile{1, base})
	got, e := DecodeThemeFile(b)
	if e != nil || got != base {
		t.Fatal(got, e)
	}
	for _, bad := range [][]byte{append(append([]byte(nil), b...), []byte("{}")...), bytes.Repeat([]byte(" "), MaxThemeBytes+1), []byte(`{"version":9,"theme":{}}`)} {
		if _, e = DecodeThemeFile(bad); e == nil {
			t.Fatal("bad theme file accepted")
		}
	}
}
func TestThemeMigrationPersistenceAndReferences(t *testing.T) {
	legacy := DefaultWorkspace()
	legacy.Version = 4
	legacy.ThemeDefault = ""
	legacy.Revision = 8
	legacy.Scenes[0].Title = "Saved layout"
	legacy.Rotation.Enabled = true
	b, _ := json.Marshal(legacy)
	migrated, e := DecodeWorkspace(bytes.NewReader(b))
	legacy.Version = WorkspaceVersion
	legacy.ThemeDefault = OriginalTheme
	if e != nil || !reflect.DeepEqual(legacy, migrated) {
		t.Fatal("migration changed old layout", e)
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, _ := OpenWorkspace(path)
	w := store.Get()
	custom := Theme{ID: "custom-linen", Name: "Studio linen", Background: white, Text: black, Accent: blue, Secondary: red}
	w.Themes = []Theme{custom}
	w.ThemeDefault = "midnight"
	w.Scenes[0].ThemeID = custom.ID
	w.Scenes[1].ThemeID = OriginalTheme
	if _, e = store.Save(w); e != nil {
		t.Fatal(e)
	}
	reopened, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	got := reopened.Get()
	a, _ := ResolveTheme(got, got.Scenes[0])
	btheme, _ := ResolveTheme(got, got.Scenes[1])
	c, _ := ResolveTheme(got, got.Scenes[2])
	if a == nil || *a != custom || btheme != nil || c == nil || c.ID != "midnight" {
		t.Fatal(a, btheme, c)
	}
	got.Themes[0].Name = "renamed"
	if reopened.Get().Themes[0].Name != "Studio linen" {
		t.Fatal("mutable theme slice exposed")
	}
	got.Themes = nil
	if ValidateWorkspace(got) == nil {
		t.Fatal("dangling custom page accepted")
	}
	got = reopened.Get()
	got.Themes[0].Name = "Midnight"
	if ValidateWorkspace(got) == nil {
		t.Fatal("custom collides with preset")
	}
	got = reopened.Get()
	got.ThemeDefault = "missing"
	if ValidateWorkspace(got) == nil {
		t.Fatal("unknown default")
	}
}
func inspectThemedSVG(t *testing.T, b []byte) {
	t.Helper()
	var root struct {
		XMLName xml.Name `xml:"svg"`
		Width   string   `xml:"width,attr"`
		Height  string   `xml:"height,attr"`
	}
	if e := xml.Unmarshal(b, &root); e != nil || root.Width != "800" || root.Height != "480" {
		t.Fatal("invalid native SVG", e)
	}
	colors := regexp.MustCompile(`(?i)#[0-9a-f]{6}`)
	for _, ink := range colors.FindAll(b, -1) {
		if !isInk(string(ink)) {
			t.Fatal("non device color", string(ink))
		}
	}
}
func protectedInkSequence(t *testing.T, b []byte) []string {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(b))
	depth := 0
	var inks []string
	for {
		token, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		switch el := token.(type) {
		case xml.StartElement:
			if depth > 0 || el.Name.Local == "g" || el.Name.Local == "defs" {
				depth++
				for _, a := range el.Attr {
					if a.Name.Local == "fill" || a.Name.Local == "stroke" {
						inks = append(inks, a.Value)
					}
				}
			}
		case xml.EndElement:
			if depth > 0 {
				depth--
			}
		}
	}
	return inks
}
func TestThemeAllNativeRenderersAndProtectedArtwork(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	now := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	data, _ := fixtureWeather(t)
	if _, e := c.Weather.Import(data, now); e != nil {
		t.Fatal(e)
	}
	p := OfficeProfile{Version: 1, Configured: true, City: "Reference city", Latitude: 51.48, Longitude: 0, Zone: "Europe/London", WeatherProvider: "manual"}
	if _, e := c.Office.Set(p); e != nil {
		t.Fatal(e)
	}
	scenes := append(DefaultConfig().Scenes, LegacyConfig().Scenes...)
	legacy := scenes[3]
	legacy.SkyView = "approximate"
	scenes = append(scenes, legacy)
	for _, s := range scenes {
		for _, theme := range ThemePresets() {
			b, kind, e := c.RenderWithTheme(s, 0, &theme)
			if e != nil {
				t.Fatal(s.Kind, theme.ID, e)
			}
			if strings.HasPrefix(kind, "image/png") {
				if im, e := png.Decode(bytes.NewReader(b)); e != nil || im.Bounds() != image.Rect(0, 0, 800, 480) {
					t.Fatal(e)
				}
				continue
			}
			inspectThemedSVG(t, b)
			base := s
			base.themeActive = true
			original, _, e := c.Render(base, 0)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(protectedInkSequence(t, original), protectedInkSequence(t, b)) {
				t.Fatal("art or sky ink mapping altered", s.Kind, theme.ID)
			}
		}
	}
	// Explicitly exercise imported-calendar widget chrome.
	ics, e := os.ReadFile("testdata/subscription-before.ics")
	if e != nil {
		t.Fatal(e)
	}
	if _, e := c.Calendar.Import(ics, "America/New_York", now); e != nil {
		t.Fatal(e)
	}
	agenda := LegacyConfig().Scenes[0]
	agenda.UseCalendar = true
	agenda.CalendarDate = "2026-12-08"
	th := ThemePresets()[1]
	b, _, e := c.RenderWithTheme(agenda, 0, &th)
	if e != nil || !strings.Contains(string(b), "Studio open day") {
		t.Fatal(e)
	}
	inspectThemedSVG(t, b)
}
func TestThemeBadgeContrastFallback(t *testing.T) {
	t0 := ThemePresets()[2]
	raw := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="800" height="480"><rect width="800" height="480" fill="#F7F5EF"/><circle cx="100" cy="100" r="12" fill="#D85045"/><text x="100" y="104" font-size="10" fill="#F7F5EF">23</text></svg>`)
	b, e := themeSVG(raw, LegacyConfig().Scenes[0], t0)
	if e != nil || !strings.Contains(string(b), `fill="#20201E" stroke="#D85045"`) || !strings.Contains(string(b), `fill="#F7F5EF">23`) {
		t.Fatal(e, string(b))
	}
}

// Only letterboxed pixels may change when a photographic or historical
// composition follows the theme. Test every source-covered pixel, not just a
// central crop; margins must match the exact selected mat ink.
func assertThemedContain(t *testing.T, a, b []byte, area image.Rectangle, source []byte, beforeMat, afterMat string) {
	t.Helper()
	src, o, e := decodePhoto(source)
	if e != nil {
		t.Fatal(e)
	}
	w, h := orientedSize(src.Bounds().Dx(), src.Bounds().Dy(), o)
	scale := math.Min(float64(area.Dx())/float64(w), float64(area.Dy())/float64(h))
	x0 := float64(area.Min.X) + (float64(area.Dx())-float64(w)*scale)/2
	y0 := float64(area.Min.Y) + (float64(area.Dy())-float64(h)*scale)/2
	x1, y1 := x0+float64(w)*scale, y0+float64(h)*scale
	first, e := png.Decode(bytes.NewReader(a))
	if e != nil {
		t.Fatal(e)
	}
	second, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	if first.Bounds() != image.Rect(0, 0, 800, 480) || first.Bounds() != second.Bounds() {
		t.Fatal("native bounds")
	}
	inkA, inkB := color.RGBAModel.Convert(photoPalette[inkIndex(beforeMat)]), color.RGBAModel.Convert(photoPalette[inkIndex(afterMat)])
	// Match the renderer's source-coverage check at exact half-pixel edges.
	// Equivalent floating-point expressions can differ by a few ULPs there.
	const edgeEpsilon = 1e-7
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			p, q := color.RGBAModel.Convert(first.At(x, y)), color.RGBAModel.Convert(second.At(x, y))
			if float64(x)+.5 >= x0-edgeEpsilon && float64(x)+.5 < x1+edgeEpsilon && float64(y)+.5 >= y0-edgeEpsilon && float64(y)+.5 < y1+edgeEpsilon {
				if p != q {
					t.Fatal("source art recolored", x, y)
				}
			} else if p != inkA || q != inkB {
				t.Fatal("letterbox does not follow mat", x, y, p, q)
			}
		}
	}
}
func TestThemePhotoMuseumPreserveActualPixels(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	dark, blueprint := ThemePresets()[1], ThemePresets()[5]
	photo, e := c.Photos.Import(syntheticPhoto(t))
	if e != nil {
		t.Fatal(e)
	}
	s := LegacyConfig().Scenes[1]
	s.PhotoIDs = []string{photo.ID}
	s.PhotoFit = "contain"
	s.PhotoDither = "ordered"
	s.PhotoIntervalMinutes = 30
	a, _, e := c.RenderWithTheme(s, 0, &dark)
	if e != nil {
		t.Fatal(e)
	}
	b, _, e := c.RenderWithTheme(s, 0, &blueprint)
	if e != nil {
		t.Fatal(e)
	}
	assertThemedContain(t, a, b, image.Rect(16, 16, 784, 464), syntheticPhoto(t), dark.Background, blueprint.Background)
	m := DefaultConfig().Scenes[4]
	m.MuseumWork = "great-wave"
	baseline, e := RenderMuseum(m, time.Time{})
	if e != nil {
		t.Fatal(e)
	}
	themed, e := renderMuseum(m, time.Time{}, &dark)
	if e != nil {
		t.Fatal(e)
	}
	work, e := museumWorkFor("great-wave", time.Time{})
	if e != nil {
		t.Fatal(e)
	}
	_, source, e := museumSource(work)
	if e != nil {
		t.Fatal(e)
	}
	assertThemedContain(t, baseline, themed, image.Rect(32, 16, 768, 396), source, white, dark.Background)
}
func TestThemeAPIPreviewImportAndWorkspaceDefault(t *testing.T) {
	root := t.TempDir()
	store, _ := OpenWorkspace(filepath.Join(root, "workspace.json"))
	c := NewLocalContent(root)
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, store, c)
	th := ThemePresets()[1]
	req, _ := json.Marshal(map[string]any{"theme": th, "sample": "weather"})
	if r := postJSON(h, "/api/theme-preview", req); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	} else {
		inspectThemedSVG(t, r.Body.Bytes())
	}
	th.Text = th.Background
	req, _ = json.Marshal(map[string]any{"theme": th, "sample": "weather"})
	if r := postJSON(h, "/api/theme-preview", req); r.Code != 422 {
		t.Fatal(r.Code)
	}
	imp := func(b []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/theme-import", bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/octet-stream")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}
	file, _ := json.Marshal(ThemeFile{1, ThemePresets()[0]})
	if r := imp(file); r.Code != 200 {
		t.Fatal(r.Code)
	}
	if r := imp(bytes.Repeat([]byte("x"), MaxThemeBytes+1)); r.Code != 400 {
		t.Fatal(r.Code)
	}
	w := store.Get()
	w.ThemeDefault = "midnight"
	if _, e := store.Save(w); e != nil {
		t.Fatal(e)
	}
	s := w.Scenes[0]
	req, _ = json.Marshal(map[string]any{"scene": s, "photoIndex": 0})
	r := postJSON(h, "/api/render-content", req)
	if r.Code != 200 || !strings.Contains(r.Body.String(), `fill="#20201E"`) {
		t.Fatal(r.Code)
	}
	s.ThemeID = OriginalTheme
	req, _ = json.Marshal(map[string]any{"scene": s, "photoIndex": 0})
	r = postJSON(h, "/api/render-content", req)
	original, _, _ := c.Render(s, 0)
	if r.Code != 200 || !bytes.Equal(r.Body.Bytes(), original) {
		t.Fatal("original preview changed")
	}
}
