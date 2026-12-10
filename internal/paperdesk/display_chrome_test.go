package paperdesk

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"image"
	"image/png"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var unwantedPanelText = regexp.MustCompile(`(?i)paperdesk|e1002|800\s*(×|x|by)\s*480|six[- ](ink|color)`)

func checkDisplaySVG(t *testing.T, data []byte) {
	t.Helper()
	if bytes.Contains(bytes.ToLower(data), []byte("paperdesk")) {
		t.Fatal("product identity leaked into frame")
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != "text" {
			continue
		}
		var value string
		if e = d.DecodeElement(&value, &el); e != nil {
			t.Fatal(e)
		}
		if unwantedPanelText.MatchString(value) {
			t.Fatalf("display diagnostic/branding text %q", value)
		}
	}
}
func TestDisplayChromeNativeSVG(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	c.now = func() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }
	scenes := append(append(DefaultConfig().Scenes, LegacyConfig().Scenes...), CustomSampleScene())
	approximate := DefaultConfig().Scenes[3]
	approximate.SkyView = "approximate"
	scenes = append(scenes, approximate)
	for _, s := range scenes {
		if s.Kind == "museum" {
			continue
		}
		t.Run(s.Kind+"-"+s.SkyView, func(t *testing.T) {
			seen := map[string]bool{}
			for mode := 0; mode < 4; mode++ {
				s.ShowHeader = mode&1 != 0
				s.ShowFooter = mode&2 != 0
				raw, kind, e := c.Render(s, 0)
				if e != nil || !strings.HasPrefix(kind, "image/svg") {
					t.Fatal(e, kind)
				}
				checkDisplaySVG(t, raw)
				if s.Kind == "ambient" && bytes.Contains(bytes.ToLower(raw), []byte("<image")) {
					t.Fatal("ambient artwork must not embed app branding or other bitmap overlays")
				}
				if seen[string(raw)] {
					t.Fatal("header/footer not independently effective")
				}
				seen[string(raw)] = true
				switch s.Kind {
				case "weather":
					if !bytes.Contains(raw, []byte("NO FORECAST")) || !bytes.Contains(raw, []byte("UNKNOWN")) {
						t.Fatal("weather status disappeared")
					}
				case "astronomy":
					if !bytes.Contains(raw, []byte("LOCATION NOT SET")) {
						t.Fatal("location status disappeared")
					}
				case "agenda":
					if !bytes.Contains(raw, []byte("SYNTHETIC DEMO")) {
						t.Fatal("sample provenance disappeared")
					}
				case "custom":
					if !bytes.Contains(raw, []byte("NO FORECAST")) {
						t.Fatal("widget status disappeared")
					}
				}
				theme := ThemePresets()[0]
				themed, _, e := c.RenderWithTheme(s, 0, &theme)
				if e != nil {
					t.Fatal(e)
				}
				checkDisplaySVG(t, themed)
				if s.Kind == "ambient" && bytes.Contains(bytes.ToLower(themed), []byte("<image")) {
					t.Fatal("themed ambient artwork must not embed app branding or bitmap overlays")
				}
			}
		})
	}
}
func rgbaEqual(a, b image.Image, x, y int) bool {
	r, g, bl, al := a.At(x, y).RGBA()
	rr, gg, bb, aa := b.At(x, y).RGBA()
	return r == rr && g == gg && bl == bb && al == aa
}
func assertOnlyRegionChanged(t *testing.T, a, b image.Image, region image.Rectangle) {
	t.Helper()
	changed := false
	for y := 0; y < 480; y++ {
		for x := 0; x < 800; x++ {
			if !rgbaEqual(a, b, x, y) {
				if !image.Pt(x, y).In(region) {
					t.Fatalf("unexpected pixel change %d,%d", x, y)
				}
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("toggle did not change a pixel")
	}
}
func TestDisplayChromeMuseumPNG(t *testing.T) {
	// Check embedded plate sources too; PNG pixels are tested via the actual compositor.
	for _, w := range MuseumWorks() {
		svg, e := MuseumCaptionSVG(w.ID)
		if e != nil {
			t.Fatal(e)
		}
		checkDisplaySVG(t, []byte(svg))
		svg, e = MuseumContextSVG(w.ID)
		if e != nil {
			t.Fatal(e)
		}
		checkDisplaySVG(t, []byte(svg))
	}
	checkDisplaySVG(t, []byte(MuseumFallbackSVG()))
	checkDisplaySVG(t, []byte(WoodblockContactSheetSVG()))
	s := DefaultConfig().Scenes[4]
	s.MuseumWork = "great-wave"
	s.MuseumContext = true
	for _, context := range []bool{true, false} {
		s.MuseumContext = context
		s.MuseumCaption = true
		var frames [4]image.Image
		for mode := 0; mode < 4; mode++ {
			s.ShowHeader = mode&1 != 0
			s.ShowFooter = mode&2 != 0
			b, e := RenderMuseum(s, time.Time{})
			if e != nil {
				t.Fatal(e)
			}
			img, e := png.Decode(bytes.NewReader(b))
			if e != nil || img.Bounds() != image.Rect(0, 0, 800, 480) {
				t.Fatal("invalid native image", e)
			}
			frames[mode] = img
		}
		top := image.Rect(0, 0, 800, 59)
		bottom := image.Rect(0, 400, 800, 480)
		if !context {
			top = image.Rect(0, 0, 800, 16)
		}
		assertOnlyRegionChanged(t, frames[0], frames[1], top)
		assertOnlyRegionChanged(t, frames[0], frames[2], bottom)
		assertOnlyRegionChanged(t, frames[1], frames[3], bottom)
		assertOnlyRegionChanged(t, frames[2], frames[3], top)
		// Left attribution stays identical in curator footer.
		if context {
			for y := 454; y < 480; y++ {
				for x := 0; x < 500; x++ {
					if !rgbaEqual(frames[0], frames[2], x, y) {
						t.Fatal("attribution changed")
					}
				}
			}
		}
	}
}
func TestDisplayChromeWorkspaceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	w := store.Get()
	for _, s := range w.Scenes {
		if s.ShowHeader || s.ShowFooter {
			t.Fatal("new scene chrome enabled")
		}
	}
	w.Version = 9
	raw, _ := json.Marshal(w)
	migrated, e := DecodeWorkspace(bytes.NewReader(raw))
	if e != nil || migrated.Version != WorkspaceVersion {
		t.Fatal("migration", e)
	}
	w = migrated
	for i := 0; i < 4; i++ {
		w.Scenes[i].ShowHeader = i&1 != 0
		w.Scenes[i].ShowFooter = i&2 != 0
	}
	if _, e = store.Save(w); e != nil {
		t.Fatal(e)
	}
	again, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 4; i++ {
		s := again.Get().Scenes[i]
		if s.ShowHeader != (i&1 != 0) || s.ShowFooter != (i&2 != 0) {
			t.Fatal("settings lost", i)
		}
	}
}

func TestDisplayChromePhotoMat(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	source := image.NewRGBA(image.Rect(0, 0, 32, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 32; x++ {
			source.Set(x, y, photoPalette[2])
		}
	}
	var data bytes.Buffer
	if e := png.Encode(&data, source); e != nil {
		t.Fatal(e)
	}
	info, e := c.Photos.Import(data.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	s := LegacyConfig().Scenes[1]
	s.PhotoIDs = []string{info.ID}
	s.PhotoFit = "contain"
	s.PhotoDither = "none"
	s.PhotoIntervalMinutes = 30
	// Unframed unthemed default remains full frame. With optional mat, all
	// four themed states retain the exact same central artwork pixels.
	full, _, e := c.Render(s, 0)
	if e != nil {
		t.Fatal(e)
	}
	expected, e := c.Photos.Render(info.ID, s.PhotoFit, s.PhotoDither)
	if e != nil || !bytes.Equal(full, expected) {
		t.Fatal("default photo changed", e)
	}
	theme := ThemePresets()[0]
	var frames [4]image.Image
	for mode := 0; mode < 4; mode++ {
		s.ShowHeader = mode&1 != 0
		s.ShowFooter = mode&2 != 0
		b, _, e := c.RenderWithTheme(s, 0, &theme)
		if e != nil {
			t.Fatal(e)
		}
		frames[mode], e = png.Decode(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
	}
	assertOnlyRegionChanged(t, frames[0], frames[1], image.Rect(0, 0, 800, 16))
	assertOnlyRegionChanged(t, frames[0], frames[2], image.Rect(0, 464, 800, 480))
	assertOnlyRegionChanged(t, frames[1], frames[3], image.Rect(0, 464, 800, 480))
}
