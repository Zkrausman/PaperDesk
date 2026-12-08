// Export real six-ink artwork frames and a deterministic weekly plan, offline.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"time"
)

func main() {
	out := "samples/gallery-designer"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	put := func(name string, b []byte) {
		p := filepath.Join(out, name)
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
	for _, v := range []struct {
		file, id, mat, edge string
		width, border       int
		context             bool
	}{
		{"red-fuji-full", "red-fuji", "#F7F5EF", "#20201E", 0, 0, false},
		{"ursa-major-framed", "ursa-major", "#F7F5EF", "#20201E", 24, 6, false},
		{"rose-curator-mat", "frankfort-rose", "#F7F5EF", "#20201E", 16, 2, true},
	} {
		s := paperdesk.DefaultConfig().Scenes[4]
		s.MuseumWork = v.id
		s.MuseumCaption = false
		s.MuseumContext = v.context
		s.ArtFrame = &paperdesk.ArtFrame{Mat: v.width, Border: v.border, MatInk: v.mat, BorderInk: v.edge, Fit: "contain"}
		b, e := paperdesk.RenderMuseum(s, time.Time{})
		if e != nil {
			panic(e)
		}
		put(v.file+".png", b)
	}
	for _, v := range []struct {
		file, fit   string
		mat, border int
	}{{"landscape-full", "cover", 0, 0}, {"landscape-framed", "contain", 28, 6}} {
		s := paperdesk.LivingLandscapeScene()
		s.ArtFrame = paperdesk.DefaultArtFrame()
		s.ArtFrame.Mat = v.mat
		s.ArtFrame.Border = v.border
		s.ArtFrame.Fit = v.fit
		b, e := paperdesk.RenderLivingLandscape(s, paperdesk.LandscapeState{Date: "2026-12-08", Season: "winter", Light: "dusk", Weather: "clear"})
		if e != nil {
			panic(e)
		}
		put(v.file+".svg", []byte(b))
	}
	r := paperdesk.RotationModel{PageIDs: []string{"red-fuji-full", "rose-curator-mat", "ursa-major-framed"}, Enabled: true, IntervalMinutes: 60, FullRefreshOnly: true,
		Adaptive: &paperdesk.AdaptiveSchedule{Zone: "UTC", Fallback: "ursa-major-framed", Rules: []paperdesk.SceneRule{
			{PageID: "red-fuji-full", Mode: "time", Days: 127, Start: 360, End: 660},
			{PageID: "rose-curator-mat", Mode: "time", Days: 62, Start: 660, End: 1080},
			{PageID: "red-fuji-full", Mode: "time", Days: 65, Start: 660, End: 1080},
		}}}
	plan, e := paperdesk.BuildWeekPlan(paperdesk.WeekPreviewRequest{Rotation: r, StartDate: "2026-12-07", Zone: "UTC", AnchorPage: "ursa-major-framed", Minutes: []int{480, 720, 1200}}, paperdesk.OfficeProfile{})
	if e != nil {
		panic(e)
	}
	b, e := json.MarshalIndent(plan, "", "  ")
	if e != nil {
		panic(e)
	}
	put("week-plan.json", append(b, '\n'))
}
