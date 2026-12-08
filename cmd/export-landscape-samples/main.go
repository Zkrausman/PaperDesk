// Native landscape specimens use fixed illustrative states, no owner data.
package main

import (
	"bytes"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
)

func main() {
	out := "samples/landscape"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	samples := []struct{ name, date, season, light, weather string }{
		{"spring-clear", "2026-04-12", "spring", "day", "clear"},
		{"summer-wind", "2026-07-18", "summer", "day", "wind"},
		{"autumn-rain", "2026-10-21", "autumn", "day", "rain"},
		{"winter-snow", "2026-12-08", "winter", "day", "snow"},
		{"winter-dusk", "2026-12-08", "winter", "dusk", "clear"},
		{"summer-night", "2026-07-18", "summer", "night", "clear"},
		{"unknown-fallback", "2026-12-08", "unknown", "unknown", "unknown"},
	}
	for _, v := range samples {
		s := paperdesk.LivingLandscapeScene()
		st := paperdesk.LandscapeState{Date: v.date, Season: v.season, Light: v.light, Weather: v.weather}
		svg, e := paperdesk.RenderLivingLandscape(s, st)
		if e != nil {
			panic(e)
		}
		p := filepath.Join(out, v.name+".svg")
		b := []byte(svg)
		if old, e := os.ReadFile(p); e == nil {
			if !bytes.Equal(old, b) {
				panic("refusing to replace " + p)
			}
		} else if os.IsNotExist(e) {
			f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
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
		fmt.Println(p)
	}
}
