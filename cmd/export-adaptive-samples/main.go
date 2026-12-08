// Select and render synthetic adaptive schedule examples; no actual location.
package main

import (
	"bytes"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"time"
)

func main() {
	dir := "samples/m17"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		panic(e)
	}
	morning := paperdesk.CustomSampleScene()
	morning.Title = "A quiet morning"
	morning.Composition[3] = paperdesk.CustomWidget{ID: "note-two", Kind: "text", Title: "THE PLAN", Body: "Begin with one small thing.", Font: "sans", X: 0, Y: 1, W: 2, H: 1}
	day := paperdesk.DefaultConfig().Scenes[2]
	day.Title = "An edition in daylight"
	day.ArtDate = "2026-12-08"
	night := paperdesk.DefaultConfig().Scenes[3]
	night.Title = "After the light"
	night.SkyView = "approximate"
	night.SkyDate = "2026-12-08"
	lat, lon := 0.0, 0.0
	night.SkyLatitude = &lat
	night.SkyLongitude = &lon
	night.SkyZone = "UTC"
	ids := []string{morning.ID, day.ID, night.ID}
	schedule := paperdesk.AdaptiveSchedule{Zone: "UTC", Fallback: night.ID, Rules: []paperdesk.SceneRule{
		{PageID: morning.ID, Mode: "time", Days: 127, Start: 7 * 60, End: 9 * 60},
		{PageID: day.ID, Mode: "daylight", Days: 127},
		{PageID: night.ID, Mode: "dark", Days: 127},
	}}
	p := paperdesk.OfficeProfile{Version: 1, Configured: true, City: "Synthetic equator", Latitude: 0, Longitude: 0, Zone: "UTC", WeatherProvider: "manual"}
	for _, ex := range []struct {
		name string
		hour int
	}{{"morning", 8}, {"daylight", 12}, {"dark", 22}} {
		at := time.Date(2026, 12, 8, ex.hour, 0, 0, 0, time.UTC)
		selected, e := paperdesk.SelectAdaptive(schedule, ids, p, at)
		if e != nil {
			panic(e)
		}
		var svg string
		switch selected.PageID {
		case morning.ID:
			svg, e = paperdesk.RenderCustom(morning, paperdesk.CustomData{})
		case day.ID:
			svg, e = paperdesk.RenderGenerative(day, at)
		case night.ID:
			svg, e = paperdesk.RenderAstronomy(night, at)
		}
		if e != nil || svg == "" {
			panic(fmt.Sprintf("render %s: %v", ex.name, e))
		}
		path := filepath.Join(dir, ex.name+".svg")
		data := []byte(svg)
		if old, e := os.ReadFile(path); e == nil {
			if !bytes.Equal(old, data) {
				panic("refusing overwrite " + path)
			}
		} else if os.IsNotExist(e) {
			f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if e != nil {
				panic(e)
			}
			if _, e = f.Write(data); e != nil {
				panic(e)
			}
			if e = f.Close(); e != nil {
				panic(e)
			}
		} else {
			panic(e)
		}
		fmt.Printf("%s: %s rule %d %s\n", path, selected.PageID, selected.Rule+1, selected.Daylight)
	}
}
