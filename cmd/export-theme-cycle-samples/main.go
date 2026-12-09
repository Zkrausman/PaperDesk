// Real native day/night comparisons from fixed sample data; no account access.
package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	out := "samples/theme-cycle"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	temp, e := os.MkdirTemp("", "paperdesk-theme-cycle-")
	if e != nil {
		panic(e)
	}
	// The sample gallery imports only a generated photographic-style gradient;
	// no user library contents or real profile are read.
	c := paperdesk.NewLocalContent(temp)
	defer os.RemoveAll(temp)
	photo := image.NewRGBA(image.Rect(0, 0, 360, 230))
	for y := 0; y < 230; y++ {
		for x := 0; x < 360; x++ {
			r, g, b := uint8(100+x/4), uint8(150+y/5), uint8(180-x/5)
			if y > 130+((x/18)%4)*9 {
				r, g, b = uint8(65+x/6), uint8(110+(x+y)%65), uint8(73+y/7)
			}
			photo.SetRGBA(x, y, color.RGBA{r, g, b, 255})
		}
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, photo); e != nil {
		panic(e)
	}
	saved, e := c.Photos.Import(buf.Bytes())
	if e != nil {
		panic(e)
	}
	gallery := paperdesk.LegacyConfig().Scenes[1]
	gallery.PhotoIDs = []string{saved.ID}
	gallery.PhotoFit = "contain"
	gallery.PhotoDither = "ordered"
	gallery.PhotoIntervalMinutes = 30
	gallery.ArtFrame = paperdesk.DefaultArtFrame()
	gallery.ArtFrame.Mat = 24
	gallery.ArtFrame.Border = 2
	museum := paperdesk.DefaultConfig().Scenes[4]
	museum.MuseumWork = "red-fuji"
	museum.MuseumCaption = true
	museum.ArtFrame = paperdesk.DefaultArtFrame()
	museum.ArtFrame.Mat = 16
	museum.ArtFrame.Border = 2
	seasonal := paperdesk.SeasonalArtScene()
	seasonal.SeasonalMode = "winter"
	seasonal.ArtFrame.Mat = 24
	seasonal.ArtFrame.Border = 2
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, v := range []struct {
		name  string
		theme paperdesk.Theme
	}{{"day", paperdesk.ThemePresets()[0]}, {"night", paperdesk.ThemePresets()[1]}} {
		write := func(name, kind string, b []byte) {
			ext := ".svg"
			if strings.HasPrefix(kind, "image/png") {
				ext = ".png"
			}
			p := filepath.Join(out, name+"-"+v.name+ext)
			if old, e := os.ReadFile(p); e == nil {
				if !bytes.Equal(old, b) {
					panic("refusing to replace " + p)
				}
			} else if os.IsNotExist(e) {
				if e := os.WriteFile(p, b, 0644); e != nil {
					panic(e)
				}
			} else {
				panic(e)
			}
			fmt.Println(p)
		}
		for _, sample := range []string{"weather", "ambient", "generative", "sky", "dashboard", "custom", "gallery"} {
			b, kind, e := paperdesk.ThemePreview(v.theme, sample)
			if e != nil {
				panic(e)
			}
			write(sample, kind, b)
		}
		b, kind, e := c.RenderWithTheme(gallery, 0, &v.theme)
		if e != nil {
			panic(e)
		}
		write("photo", kind, b)
		// Pinned museum work, fixed selected winter date and no external data.
		b, kind, e = c.RenderWithTheme(museum, 0, &v.theme)
		if e != nil {
			panic(e)
		}
		write("museum", kind, b)
		b, e = paperdesk.RenderSeasonalArt(seasonal, paperdesk.ResolveSeasonal(now, paperdesk.OfficeProfile{}, "winter"), &v.theme)
		if e != nil {
			panic(e)
		}
		write("seasonal", "image/png", b)
	}
}
