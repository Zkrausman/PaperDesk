// Generate a wholly synthetic contrast-rich composition and render using the
// same bounded photo import/curation pipeline used by the host.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
)

func source() []byte {
	const w, h = 1440, 600
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := float64(y) / h
			c := color.RGBA{uint8(220 - 45*v), uint8(222 - 40*v), uint8(203 - 20*v), 255}
			ground := 415 + 25*math.Sin(float64(x)/205)
			if float64(y) > ground {
				c = color.RGBA{102, 141, 111, 255}
			}
			if float64(y) > 480+18*math.Sin(float64(x)/113) {
				c = color.RGBA{74, 114, 125, 255}
			}
			// An off-center sun and a graphic, striped lighthouse with dark windows.
			if (x-1170)*(x-1170)+(y-170)*(y-170) < 100*100 {
				c = color.RGBA{232, 174, 62, 255}
			}
			if y >= 240 && y < 475 && x > 1120 && (x < 1220-(y-240)/20) {
				if (y-240)/36%2 == 0 {
					c = color.RGBA{232, 225, 205, 255}
				} else {
					c = color.RGBA{182, 63, 52, 255}
				}
			}
			if y >= 216 && y < 252 && x > 1105 && x < 1235 {
				c = color.RGBA{30, 36, 34, 255}
			}
			if y >= 192 && y < 218 && x > 1124 && x < 1216 {
				c = color.RGBA{238, 190, 60, 255}
				if (x-1124)/16%2 == 0 {
					c = color.RGBA{32, 38, 36, 255}
				}
			}
			if y >= 171 && y < 193 && int(math.Abs(float64(x-1170))) < int(float64(y-171)*2.6) {
				c = color.RGBA{35, 40, 39, 255}
			}
			if y >= 365 && y < 401 && x > 1160 && x < 1176 {
				c = color.RGBA{25, 32, 33, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		panic(e)
	}
	return b.Bytes()
}
func main() {
	out := "samples/m18"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	temp, e := os.MkdirTemp("", "paperdesk-photo-synthetic-")
	if e != nil {
		panic(e)
	}
	defer os.RemoveAll(temp)
	p := paperdesk.NewLocalContent(temp)
	info, e := p.Photos.Import(source())
	if e != nil {
		panic(e)
	}
	scene := paperdesk.LegacyConfig().Scenes[1]
	scene.PhotoIDs = []string{info.ID}
	scene.PhotoIntervalMinutes = 30
	for _, entry := range []struct{ name, fit, dither string }{{"center-ordered", "cover", "ordered"}, {"smart-ordered", "smart", "ordered"}, {"smart-diffusion", "smart", "diffusion"}, {"full-fit", "contain", "none"}} {
		scene.PhotoFit = entry.fit
		scene.PhotoDither = entry.dither
		b, _, e := p.Render(scene, 0)
		if e != nil {
			panic(e)
		}
		path := filepath.Join(out, entry.name+".png")
		if old, e := os.ReadFile(path); e == nil {
			if !bytes.Equal(old, b) {
				panic("refusing overwrite " + path)
			}
		} else if os.IsNotExist(e) {
			f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if e != nil {
				panic(e)
			}
			if _, e = f.Write(b); e != nil {
				panic(e)
			}
			if e = f.Close(); e != nil {
				panic(e)
			}
		} else {
			panic(e)
		}
		fmt.Println(path)
	}
}
