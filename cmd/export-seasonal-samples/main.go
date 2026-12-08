// Fixed civil dates for offline native reproductions; no owner settings.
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
	out := "samples/seasonal"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	for _, group := range []struct {
		season, start string
		count         int
	}{{"winter", "2026-12-08", 3}, {"spring", "2026-04-12", 2}, {"summer", "2026-07-18", 2}, {"autumn", "2026-10-21", 2}} {
		date, _ := time.Parse("2006-01-02", group.start)
		s := paperdesk.SeasonalArtScene()
		s.SeasonalMode = group.season
		for i := 0; i < group.count; i++ {
			st := paperdesk.SeasonalState{Date: date.AddDate(0, 0, i).Format("2006-01-02"), Season: group.season}
			raw, e := paperdesk.RenderSeasonalArt(s, st, nil)
			if e != nil {
				panic(e)
			}
			p := filepath.Join(out, fmt.Sprintf("%s-%d.png", group.season, i+1))
			if old, e := os.ReadFile(p); e == nil {
				if !bytes.Equal(old, raw) {
					panic("refusing to replace " + p)
				}
			} else if os.IsNotExist(e) {
				if e := os.WriteFile(p, raw, 0644); e != nil {
					panic(e)
				}
			} else {
				panic(e)
			}
			fmt.Println(p)
		}
	}
}
