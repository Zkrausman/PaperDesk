package paperdesk

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestSmartPhotoCropAndDiffusion(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1400, 500))
	for y := 0; y < 500; y++ {
		for x := 0; x < 1400; x++ {
			c := color.RGBA{220, 210, 180, 255}
			if x > 1080 && x < 1360 && y > 75 && y < 425 {
				if (x/35+y/35)%2 == 0 {
					c = color.RGBA{15, 20, 25, 255}
				} else {
					c = color.RGBA{245, 225, 50, 255}
				}
			}
			img.SetRGBA(x, y, c)
		}
	}
	scale := float64(480) / 500
	ox, oy := smartCropOrigin(img, 1, 1400, 500, 800, 480, scale)
	center := (800 - 1400*scale) / 2
	if ox >= center-100 || oy != 0 {
		t.Fatalf("smart crop did not favor right content: %.2f %.2f", ox, oy)
	}
	var source bytes.Buffer
	if e := png.Encode(&source, img); e != nil {
		t.Fatal(e)
	}
	for _, mode := range []struct{ fit, dither string }{{"smart", "ordered"}, {"smart", "diffusion"}, {"cover", "diffusion"}, {"contain", "diffusion"}} {
		t.Run(mode.fit+"-"+mode.dither, func(t *testing.T) {
			first, e := RenderPhoto(source.Bytes(), mode.fit, mode.dither)
			if e != nil {
				t.Fatal(e)
			}
			second, e := RenderPhoto(source.Bytes(), mode.fit, mode.dither)
			if e != nil || !bytes.Equal(first, second) {
				t.Fatalf("not deterministic: %v", e)
			}
			out, e := png.Decode(bytes.NewReader(first))
			if e != nil || out.Bounds().Dx() != 800 || out.Bounds().Dy() != 480 {
				t.Fatalf("bad frame %v", e)
			}
			for _, c := range out.(*image.Paletted).Palette {
				found := false
				for _, expected := range photoPalette {
					if c == expected {
						found = true
						break
					}
					r, g, b, a := c.RGBA()
					er, eg, eb, ea := expected.RGBA()
					if r == er && g == eg && b == eb && a == ea {
						found = true
						break
					}
				}
				if !found {
					t.Fatal("bad ink")
				}
			}
		})
	}
	uniform := image.NewUniform(color.RGBA{210, 210, 210, 255})
	x, y := smartCropOrigin(uniform, 1, 1400, 500, 800, 480, scale)
	if math.Abs(x-center) > 1e-8 || math.Abs(y) > 1e-8 {
		t.Fatalf("uniform crop not centered: %f %f", x, y)
	}
}

// A synthetic ramp checks local color coverage against the native nearest-ink
// baseline; this is a software quality regression, not panel calibration.
func TestPhotoDitherPreservesLocalToneOnNeutralRamp(t *testing.T) {
	const width, height = 128, 16
	source := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			value := uint8(x * 2)
			source.SetNRGBA(x, y, color.NRGBA{R: value, G: value, B: value, A: 255})
		}
	}
	data := auditPNG(t, source)
	localToneError := func(mode string) float64 {
		t.Helper()
		pngBytes, err := renderPhotoAtMat(data, "contain", mode, width, height, 0)
		if err != nil {
			t.Fatal(err)
		}
		frame, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatal(err)
		}
		var total float64
		tiles := 0
		for left := 0; left < width; left += 8 {
			var want, got float64
			for y := 0; y < height; y++ {
				for x := left; x < left+8; x++ {
					value, _, _, _ := source.At(x, y).RGBA()
					want += float64(value) / 257
					r, g, b, _ := frame.At(x, y).RGBA()
					got += (.2126*float64(r) + .7152*float64(g) + .0722*float64(b)) / 257
				}
			}
			const pixels = 8 * height
			total += math.Abs(want/pixels - got/pixels)
			tiles++
		}
		return total / float64(tiles)
	}
	none, ordered, diffusion := localToneError("none"), localToneError("ordered"), localToneError("diffusion")
	if ordered >= none*0.65 {
		t.Fatalf("ordered dither local-tone error = %.2f, nearest = %.2f", ordered, none)
	}
	if diffusion >= ordered*0.55 {
		t.Fatalf("error diffusion local-tone error = %.2f, ordered = %.2f", diffusion, ordered)
	}
}

// Pairwise chromatic midpoints exercise mixtures between all six preview inks;
// the existing neutral ramp alone cannot catch a regression isolated to hue.
func TestPhotoDitherPreservesLocalColorAcrossInkPairs(t *testing.T) {
	const columns, rows = 5, 3
	const tileWidth, tileHeight = 32, 32
	width, height := columns*tileWidth, rows*tileHeight
	source := image.NewNRGBA(image.Rect(0, 0, width, height))
	wants := make([][3]float64, 0, len(photoPalette)*(len(photoPalette)-1)/2)
	for first := 0; first < len(photoPalette); first++ {
		for second := first + 1; second < len(photoPalette); second++ {
			a := color.NRGBAModel.Convert(photoPalette[first]).(color.NRGBA)
			b := color.NRGBAModel.Convert(photoPalette[second]).(color.NRGBA)
			want := [3]float64{
				math.Round((float64(a.R) + float64(b.R)) / 2),
				math.Round((float64(a.G) + float64(b.G)) / 2),
				math.Round((float64(a.B) + float64(b.B)) / 2),
			}
			wants = append(wants, want)
			index := len(wants) - 1
			midpoint := color.NRGBA{R: uint8(want[0]), G: uint8(want[1]), B: uint8(want[2]), A: 255}
			left, top := index%columns*tileWidth, index/columns*tileHeight
			for y := top; y < top+tileHeight; y++ {
				for x := left; x < left+tileWidth; x++ {
					source.SetNRGBA(x, y, midpoint)
				}
			}
		}
	}
	data := auditPNG(t, source)
	localColorError := func(mode string) float64 {
		t.Helper()
		encoded, err := renderPhotoAtMat(data, "contain", mode, width, height, 0)
		if err != nil {
			t.Fatal(err)
		}
		again, err := renderPhotoAtMat(data, "contain", mode, width, height, 0)
		if err != nil || !bytes.Equal(encoded, again) {
			t.Fatalf("%s output is not deterministic: %v", mode, err)
		}
		frame, err := png.Decode(bytes.NewReader(encoded))
		if err != nil {
			t.Fatal(err)
		}
		var total float64
		for index, want := range wants {
			left, top := index%columns*tileWidth, index/columns*tileHeight
			var got [3]float64
			// Ignore tile edges where diffusion can carry error across a color
			// transition; score the steady-state local preview-RGB mix in each
			// flat patch, not per-pixel perceptual quality or panel calibration.
			for y := top + 8; y < top+24; y++ {
				for x := left + 8; x < left+24; x++ {
					r, g, b, _ := frame.At(x, y).RGBA()
					got[0] += float64(r) / 257
					got[1] += float64(g) / 257
					got[2] += float64(b) / 257
				}
			}
			const pixels = 16 * 16
			for channel := range got {
				got[channel] /= pixels
			}
			dr, dg, db := got[0]-want[0], got[1]-want[1], got[2]-want[2]
			total += 3*dr*dr + 4*dg*dg + 2*db*db
		}
		return total / float64(len(wants))
	}

	nearest := localColorError("none")
	ordered := localColorError("ordered")
	diffusion := localColorError("diffusion")
	if ordered >= nearest*0.8 {
		t.Fatalf("ordered dither local-color error = %.2f, nearest = %.2f", ordered, nearest)
	}
	if diffusion >= nearest*0.65 {
		t.Fatalf("error diffusion local-color error = %.2f, nearest = %.2f", diffusion, nearest)
	}
}

func TestPhotoCollectionPersistence(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	c := &PhotoCuration{Favorites: []string{a}, Albums: []PhotoAlbum{{ID: "album-one", Name: "Curated", PhotoIDs: []string{b, a}}}}
	if e := validatePhotoCuration(c); e != nil {
		t.Fatal(e)
	}
	bad := cloneCuration(c)
	bad.Favorites = append(bad.Favorites, a)
	if validatePhotoCuration(bad) == nil {
		t.Fatal("duplicate favorites accepted")
	}
	bad = cloneCuration(c)
	bad.Albums = append(bad.Albums, PhotoAlbum{ID: "album-two", Name: " curated "})
	if validatePhotoCuration(bad) == nil {
		t.Fatal("duplicate names accepted")
	}
	bad = cloneCuration(c)
	bad.Albums[0].PhotoIDs = []string{"../private"}
	if validatePhotoCuration(bad) == nil {
		t.Fatal("path-like ID accepted")
	}
	path := filepath.Join(t.TempDir(), "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	w := store.Get()
	w.PhotoCuration = c
	saved, e := store.Save(w)
	if e != nil {
		t.Fatal(e)
	}
	saved.PhotoCuration.Albums[0].PhotoIDs[0] = a
	loaded, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	if loaded.Get().PhotoCuration.Albums[0].PhotoIDs[0] != b || store.Get().PhotoCuration.Albums[0].PhotoIDs[0] != b {
		t.Fatal("album order lost or alias")
	}
}
