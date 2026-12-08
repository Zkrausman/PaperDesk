package paperdesk

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestArtFrameValidationAndRoundTrip(t *testing.T) {
	s := LivingLandscapeScene()
	s.ArtFrame = DefaultArtFrame()
	for _, edit := range []func(*ArtFrame){func(f *ArtFrame) { f.Mat = 65 }, func(f *ArtFrame) { f.Border = 3 }, func(f *ArtFrame) { f.MatInk = "#123456" }, func(f *ArtFrame) { f.Fit = "stretch" }} {
		bad := *s.ArtFrame
		edit(&bad)
		copy := s
		copy.ArtFrame = &bad
		if validateArtFrame(copy) == nil {
			t.Fatal("invalid frame accepted", bad)
		}
	}
	m := DefaultConfig().Scenes[4]
	m.ArtFrame = DefaultArtFrame()
	m.ArtFrame.Fit = "cover"
	if validateArtFrame(m) == nil {
		t.Fatal("museum crop accepted")
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	doc := store.Get()
	s.ArtFrame.Mat = 21
	s.ArtFrame.Border = 2
	doc.Scenes = append(doc.Scenes, s)
	doc.Rotation.PageIDs = append(doc.Rotation.PageIDs, s.ID)
	if _, e = store.Save(doc); e != nil {
		t.Fatal(e)
	}
	doc.Scenes[len(doc.Scenes)-1].ArtFrame.Mat = 60
	reopened, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	got := reopened.Get()
	if f := got.Scenes[len(got.Scenes)-1].ArtFrame; f == nil || f.Mat != 21 || f.Border != 2 {
		t.Fatal(f)
	}
}
func TestArtFrameNativeRender(t *testing.T) {
	s := DefaultConfig().Scenes[4]
	s.MuseumWork = "red-fuji"
	s.MuseumCaption = false
	s.MuseumContext = false
	s.ArtFrame = &ArtFrame{Mat: 24, Border: 6, MatInk: yellow, BorderInk: black, Fit: "contain"}
	b, e := RenderMuseum(s, time.Time{})
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(bytes.NewReader(b))
	if e != nil || img.Bounds() != image.Rect(0, 0, 800, 480) {
		t.Fatal(e)
	}
	for _, c := range []struct {
		x, y int
		ink  string
	}{{0, 0, yellow}, {23, 23, yellow}, {24, 24, black}, {29, 29, black}} {
		if img.At(c.x, c.y) != photoPalette[inkIndex(c.ink)] {
			a, bb, cc, d := img.At(c.x, c.y).RGBA()
			a2, b2, c2, d2 := photoPalette[inkIndex(c.ink)].RGBA()
			if a != a2 || bb != b2 || cc != c2 || d != d2 {
				t.Fatal("wrong frame ink", c)
			}
		}
	}
	l := LivingLandscapeScene()
	l.ArtFrame = DefaultArtFrame()
	l.ArtFrame.Mat = 16
	l.ArtFrame.Fit = "cover"
	svg, e := RenderLivingLandscape(l, LandscapeState{Date: "2026-12-08", Season: "winter", Light: "dusk", Weather: "snow"})
	if e != nil || !strings.Contains(svg, `x="16" y="16" width="768" height="448"`) || !strings.Contains(svg, "xMidYMid slice") {
		t.Fatal(e, svg[:min(200, len(svg))])
	}
	checkDisplaySVG(t, []byte(svg))
}

func TestArtFramePhotoAndTheme(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	src := image.NewPaletted(image.Rect(0, 0, 80, 48), photoPalette)
	fillPaletted(src, 2)
	var data bytes.Buffer
	if e := png.Encode(&data, src); e != nil {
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
	s.ArtFrame = &ArtFrame{Mat: 20, Border: 6, MatInk: yellow, BorderInk: black, Fit: "contain"}
	s.ShowHeader = true
	s.ShowFooter = true
	theme := ThemePresets()[0]
	raw, _, e := c.RenderWithTheme(s, 0, &theme)
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	check := func(x, y int, idx uint8) {
		t.Helper()
		r, g, b, a := img.At(x, y).RGBA()
		rr, gg, bb, aa := photoPalette[idx].RGBA()
		if r != rr || g != gg || b != bb || a != aa {
			t.Fatal("unexpected color", x, y, idx)
		}
	}
	check(0, 16, inkIndex(yellow))
	check(20, 36, inkIndex(black))
	check(400, 240, 2)
	l := LivingLandscapeScene()
	l.ArtFrame = &ArtFrame{Mat: 20, Border: 6, MatInk: yellow, BorderInk: black, Fit: "contain"}
	svg, e := RenderLivingLandscape(l, LandscapeState{Date: "2026-12-08", Season: "winter", Light: "dusk", Weather: "snow"})
	if e != nil {
		t.Fatal(e)
	}
	themed, e := themeSVG([]byte(svg), l, theme)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(string(themed), `fill="#F0C84B"`) || !strings.Contains(string(themed), `fill="#20201E"`) {
		t.Fatal("frame inks recolored")
	}
}
