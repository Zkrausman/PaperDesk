// Explicit local setup and offline preview/export helper. A provider check
// occurs only with -refresh; do not run it alongside the editor for this data dir.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strconv"
	"time"
)

func main() {
	defaultData := ""
	if dir, e := os.UserConfigDir(); e == nil {
		defaultData = filepath.Join(dir, "PaperDesk", "imports")
	}
	data := flag.String("data", defaultData, "private PaperDesk data directory")
	city := flag.String("city", "", "explicit city label for initial setup")
	zip := flag.String("zip", "", "optional ZIP")
	lat := flag.String("lat", "", "explicit city-level latitude")
	lon := flag.String("lon", "", "explicit city-level longitude")
	zone := flag.String("zone", "", "explicit IANA timezone")
	provider := flag.String("provider", "manual", "manual or nws")
	configure := flag.Bool("configure", false, "create initial private office profile")
	refresh := flag.Bool("refresh", false, "check configured NWS provider once if due")
	out := flag.String("out", "", "private directory for SVG previews")
	flag.Parse()
	if e := run(*data, *city, *zip, *lat, *lon, *zone, *provider, *configure, *refresh, *out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run(data, city, zip, lat, lon, zone, provider string, configure, refresh bool, out string) error {
	if data == "" {
		return errors.New("private data directory is required")
	}
	content := paperdesk.NewLocalContent(data)
	current, e := content.Office.Profile()
	if e != nil {
		return e
	}
	if configure {
		if current.Configured {
			return errors.New("office profile already configured; edit it in the app")
		}
		latitude, e := strconv.ParseFloat(lat, 64)
		if e != nil {
			return errors.New("explicit city latitude required")
		}
		longitude, e := strconv.ParseFloat(lon, 64)
		if e != nil {
			return errors.New("explicit city longitude required")
		}
		p := paperdesk.OfficeProfile{Version: 1, Configured: true, City: city, PostalCode: zip, Latitude: latitude, Longitude: longitude, Zone: zone, WeatherProvider: provider}
		if _, e = content.Office.Set(p); e != nil {
			return e
		}
		fmt.Println("Private office profile saved.")
	} else if city != "" || zip != "" || lat != "" || lon != "" || zone != "" || provider != "manual" {
		return errors.New("location flags require -configure")
	}
	if refresh {
		p, e := content.Office.Profile()
		if e != nil {
			return e
		}
		if !p.Configured || p.WeatherProvider != "nws" {
			return errors.New("select NWS in office settings before refreshing")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		content.Office.Refresh(ctx, time.Now())
	}
	_, status, e := content.WeatherState(time.Now())
	if e != nil {
		return e
	}
	fmt.Printf("Weather source=%s available=%t stale=%t problem=%s\n", status.Provider, status.Available, status.Stale, status.Problem)
	if status.IssuedAt != nil {
		fmt.Println("Forecast issued:", status.IssuedAt.UTC().Format(time.RFC3339))
	}
	if out == "" {
		return nil
	}
	if e = os.MkdirAll(out, 0700); e != nil {
		return e
	}
	for _, i := range []int{0, 3} {
		s := paperdesk.DefaultConfig().Scenes[i]
		b, _, e := content.Render(s, 0)
		if e != nil {
			return e
		}
		path := filepath.Join(out, s.ID+".svg")
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(b)
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Println("Private preview:", path)
	}
	return nil
}
