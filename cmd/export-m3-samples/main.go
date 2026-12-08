// Render a procedural synthetic source and a synthetic ICS snapshot through
// the same local import and frame-rendering implementation as the app.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"time"

	"paperdesk/internal/paperdesk"
)

func main() {
	out := flag.String("out", "samples/m3", "output directory")
	fixture := flag.String("ics", "internal/paperdesk/testdata/synthetic.ics", "synthetic calendar fixture")
	flag.Parse()
	if err := run(*out, *fixture); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(out, fixture string) error {
	temp, err := os.MkdirTemp("", "paperdesk-m3-samples-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	content := paperdesk.NewLocalContent(temp)
	src, err := landscape()
	if err != nil {
		return err
	}
	photo, err := content.Photos.Import(src)
	if err != nil {
		return err
	}
	gallery := paperdesk.DefaultConfig().Scenes[1]
	gallery.PhotoIDs = []string{photo.ID}
	gallery.PhotoIntervalMinutes = 30
	gallery.PhotoFit = "cover"
	gallery.PhotoDither = "ordered"
	if err = os.MkdirAll(out, 0755); err != nil {
		return err
	}
	for _, mode := range []struct{ fit, dither, name string }{{"cover", "ordered", "landscape-crop-dither.png"}, {"contain", "ordered", "landscape-fit-dither.png"}, {"cover", "none", "landscape-crop-nearest.png"}} {
		gallery.PhotoFit = mode.fit
		gallery.PhotoDither = mode.dither
		data, _, err := content.Render(gallery, 0)
		if err != nil {
			return err
		}
		if err = writeSample(filepath.Join(out, mode.name), data); err != nil {
			return err
		}
	}
	ics, err := os.ReadFile(fixture)
	if err != nil {
		return err
	}
	now := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	if _, err = content.Calendar.Import(ics, "America/New_York", now); err != nil {
		return err
	}
	view, err := content.Calendar.Agenda("2026-12-08", now)
	if err != nil {
		return err
	}
	agenda := paperdesk.DefaultConfig().Scenes[0]
	agenda.Title = "A winter studio day"
	agenda.Accent = "#39769B"
	agenda.Template = "mirror"
	agenda.UseCalendar = true
	agenda.CalendarDate = "2026-12-08"
	svg, err := paperdesk.RenderSVGWithAgenda(agenda, &view)
	if err != nil {
		return err
	}
	if err = writeSample(filepath.Join(out, "local-agenda.svg"), []byte(svg)); err != nil {
		return err
	}
	view.Stale = true
	svg, err = paperdesk.RenderSVGWithAgenda(agenda, &view)
	if err != nil {
		return err
	}
	return writeSample(filepath.Join(out, "stale-agenda.svg"), []byte(svg))
}
func writeSample(path string, data []byte) error {
	if old, e := os.ReadFile(path); e == nil {
		if bytes.Equal(old, data) {
			fmt.Println(path)
			return nil
		}
		return fmt.Errorf("refusing to overwrite %s", path)
	} else if !os.IsNotExist(e) {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Println(path)
	return nil
}

// Procedural sunset over a mountain lake: a deterministic continuous-tone
// source to exercise dithering and crop/fit, not a captured photograph.
func landscape() ([]byte, error) {
	const w, h = 1200, 900
	im := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := float64(x)/w, float64(y)/h
			var c [3]float64
			ridge1 := .52 - .17*math.Exp(-math.Pow((u-.23)/.19, 2)) - .09*math.Exp(-math.Pow((u-.73)/.21, 2)) + .027*math.Sin(46*u) + .012*math.Sin(108*u)
			ridge2 := .60 - .11*math.Exp(-math.Pow((u-.72)/.2, 2)) + .018*math.Sin(30*u) + .007*math.Sin(113*u)
			switch {
			case v < ridge1:
				c = blend([3]float64{57, 124, 177}, [3]float64{252, 190, 109}, math.Pow(math.Min(1, v/.53), 1.7))
				dist := math.Hypot((u-.70)*float64(w)/h, v-.30)
				if dist < .072 {
					c = [3]float64{255, 223, 126}
				} else if dist < .17 {
					c = blend(c, [3]float64{250, 185, 100}, (.17-dist)*2.5)
				}
				cloud := math.Sin(u*30+v*120) + math.Sin(u*11-v*45)
				if v > .13 && v < .42 && cloud > 1.55 {
					c = blend(c, [3]float64{247, 216, 184}, .25)
				}
			case v < ridge2:
				c = blend([3]float64{77, 112, 146}, [3]float64{37, 80, 100}, (v-ridge1)/.20)
				if v-ridge1 < .018 && u < .39 {
					c = blend(c, [3]float64{201, 208, 203}, .62)
				}
			case v < .65:
				c = blend([3]float64{92, 139, 104}, [3]float64{33, 69, 58}, (v-ridge2)/.13)
			default:
				c = blend([3]float64{82, 121, 133}, [3]float64{27, 64, 77}, (v-.65)/.35)
				reflection := math.Exp(-math.Pow((u-.70)/(.08+(v-.65)*.4), 2))
				wave := .5 + .5*math.Sin(v*290+math.Sin(u*39)*1.2)
				c = blend(c, [3]float64{235, 167, 85}, reflection*(.22+wave*.35))
				if wave > .96 {
					c = blend(c, [3]float64{150, 175, 168}, .25)
				}
			}
			// A near bank and conifer silhouette frame the lake, leaving the sun open.
			bank := .92 - .12*math.Exp(-math.Pow((u-.10)/.18, 2)) - .07*math.Exp(-math.Pow((u-.96)/.16, 2)) + .016*math.Sin(25*u)
			if v > bank {
				c = blend([3]float64{35, 62, 45}, [3]float64{17, 34, 30}, (v-bank)/.15)
			}
			for _, tree := range []struct{ x, bottom, height float64 }{{.048, .92, .36}, {.11, .89, .26}, {.92, .91, .28}, {.98, .93, .38}} {
				top := tree.bottom - tree.height
				if v >= top && v <= tree.bottom {
					t := (v - top) / tree.height
					span := (.004 + .045*t) * (0.7 + .3*math.Sin(t*35))
					if math.Abs(u-tree.x) < span || math.Abs(u-tree.x) < .003 {
						c = [3]float64{25, 49, 35}
					}
				}
			}
			hash := uint32(x*73856093) ^ uint32(y*19349663)
			hash ^= hash >> 13
			noise := float64(hash%17) - 8
			for i := range c {
				c[i] = math.Max(0, math.Min(255, c[i]+noise*.48))
			}
			im.SetRGBA(x, y, color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255})
		}
	}
	var b bytes.Buffer
	e := png.Encode(&b, im)
	return b.Bytes(), e
}
func blend(a, b [3]float64, t float64) [3]float64 {
	t = math.Max(0, math.Min(1, t))
	return [3]float64{a[0]*(1-t) + b[0]*t, a[1]*(1-t) + b[1]*t, a[2]*(1-t) + b[2]*t}
}
