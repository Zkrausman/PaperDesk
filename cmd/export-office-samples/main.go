// Export fixed synthetic office previews. Does not read personal files.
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
	out := flag.String("out", "samples/m7", "output directory")
	edition := flag.Bool("daily", false, "export daily art only")
	sky := flag.Bool("sky", false, "export astronomy examples")
	flag.Parse()
	var e error
	if *sky {
		e = runSky(*out)
	} else if *edition {
		e = runDaily(*out)
	} else {
		e = run(*out)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func write(path string, svg string) error {
	if old, e := os.ReadFile(path); e == nil {
		if bytes.Equal(old, []byte(svg)) {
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
	_, e = f.WriteString(svg)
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
func run(out string) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	data, e := os.ReadFile("internal/paperdesk/testdata/office-weather.json")
	if e != nil {
		return e
	}
	w, e := paperdesk.ParseWeather(data)
	if e != nil {
		return e
	}
	s := paperdesk.DefaultConfig().Scenes
	s[0].WeatherUnit = "C" // M7 historical sample uses Celsius; office default is Fahrenheit.
	for _, v := range []struct {
		name    string
		now     time.Time
		weather *paperdesk.WeatherSnapshot
	}{{"weather", w.IssuedAt, &w}, {"weather-stale", w.IssuedAt.Add(13 * time.Hour), &w}, {"weather-empty", w.IssuedAt, nil}} {
		svg, e := paperdesk.RenderWeather(s[0], v.weather, v.now)
		if e != nil {
			return e
		}
		if e = write(filepath.Join(out, v.name+".svg"), svg); e != nil {
			return e
		}
	}
	for _, style := range []string{"horizon", "grove"} {
		a := s[1]
		a.ArtStyle = style
		if style == "grove" {
			a.Title = "Autumn grove"
		}
		svg, e := paperdesk.RenderSVG(a)
		if e != nil {
			return e
		}
		if e = write(filepath.Join(out, style+".svg"), svg); e != nil {
			return e
		}
	}
	return nil
}

func runDaily(out string) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	s := paperdesk.DefaultConfig().Scenes[2]
	for _, style := range []string{"geometry", "woodblock"} {
		for _, date := range []string{"2026-12-08", "2026-12-09"} {
			s.ArtStyle = style
			s.ArtDate = date
			svg, e := paperdesk.RenderGenerative(s, time.Time{})
			if e != nil {
				return e
			}
			if e = write(filepath.Join(out, style+"-"+date+".svg"), svg); e != nil {
				return e
			}
		}
	}
	return nil
}

func runSky(out string) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	s := paperdesk.DefaultConfig().Scenes[3]
	s.SkyView = "approximate"
	s.Title = "Sun and moon"
	s.SkyDate = "2026-12-08"
	for _, mode := range []string{"unconfigured", "greenwich-example", "summer-polar-example"} {
		if mode == "greenwich-example" {
			lat, lon := 51.48, 0.0
			s.SkyLatitude = &lat
			s.SkyLongitude = &lon
			s.SkyZone = "Europe/London"
			s.Title = "Greenwich · example"
		}
		if mode == "summer-polar-example" {
			lat, lon := 89.0, 0.0
			s.SkyLatitude = &lat
			s.SkyLongitude = &lon
			s.SkyZone = "UTC"
			s.SkyDate = "2026-06-21"
			s.Title = "Polar day · example"
		}
		svg, e := paperdesk.RenderAstronomy(s, time.Time{})
		if e != nil {
			return e
		}
		if e = write(filepath.Join(out, mode+".svg"), svg); e != nil {
			return e
		}
	}
	return nil
}
