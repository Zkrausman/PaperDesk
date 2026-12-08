// Reproducible offline catalog sky for a public representative site.
// No user configuration or network request.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"time"
)

func main() {
	out := flag.String("out", "samples/m12/catalog-only.svg", "sample SVG")
	flag.Parse()
	if e := run(*out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run(out string) error {
	root, e := os.MkdirTemp("", "paperdesk-sky-example-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(root)
	c := paperdesk.NewLocalContent(root)
	p := paperdesk.OfficeProfile{Version: 1, Configured: true, City: "Greenwich · example", Latitude: 51.48, Longitude: 0, Zone: "Europe/London", WeatherProvider: "manual"}
	if _, e = c.Office.Set(p); e != nil {
		return e
	}
	if _, e = c.Sky.Set(paperdesk.SkySettings{Version: 1, Observation: "21:00", Date: "2026-12-08"}); e != nil {
		return e
	}
	q, snap, st := c.Sky.State(p, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
	scene := paperdesk.DefaultConfig().Scenes[3]
	svg, e := paperdesk.RenderTonightSky(scene, q, snap, st)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(out), 0755); e != nil {
		return e
	}
	if old, e := os.ReadFile(out); e == nil {
		if bytes.Equal(old, []byte(svg)) {
			fmt.Println(out)
			return nil
		}
		return fmt.Errorf("refusing to overwrite %s", out)
	} else if !os.IsNotExist(e) {
		return e
	}
	f, e := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, e = f.WriteString(svg)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr == nil {
		fmt.Println(out)
	}
	return closeErr
}
