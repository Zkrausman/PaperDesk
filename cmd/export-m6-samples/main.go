// Render before, after and stale frames using synthetic local subscription data.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"paperdesk/internal/paperdesk"
)

func main() {
	out := flag.String("out", "samples/m6", "output directory")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(out string) error {
	tmp, err := os.MkdirTemp("", "paperdesk-m6-samples-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	source := filepath.Join(tmp, "synthetic.ics")
	replace := func(name string) error {
		data, err := os.ReadFile(filepath.Join("internal/paperdesk/testdata", name))
		if err != nil {
			return err
		}
		if err = os.WriteFile(source+".new", data, 0600); err != nil {
			return err
		}
		return os.Rename(source+".new", source)
	}
	if err = replace("subscription-before.ics"); err != nil {
		return err
	}
	now := time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)
	store := paperdesk.NewCalendarStore(filepath.Join(tmp, "data", "calendar.json"))
	if err = store.ConfigureSubscription(source, "America/New_York", 5*time.Minute, now); err != nil {
		return err
	}
	defer store.CloseSubscription()
	scene := paperdesk.DefaultConfig().Scenes[0]
	scene.Title = "A changing studio day"
	scene.Accent = "#39769B"
	scene.Template = "mirror"
	scene.UseCalendar = true
	scene.CalendarDate = "2026-12-08"
	if err = os.MkdirAll(out, 0755); err != nil {
		return err
	}
	render := func(name string, wantStale bool) error {
		view, err := store.Agenda(scene.CalendarDate, now)
		if err != nil {
			return err
		}
		if view.Stale != wantStale {
			return fmt.Errorf("unexpected freshness for %s", name)
		}
		svg, err := paperdesk.RenderSVGWithAgenda(scene, &view)
		if err != nil {
			return err
		}
		p := filepath.Join(out, name+".svg")
		if old, err := os.ReadFile(p); err == nil {
			if !bytes.Equal(old, []byte(svg)) {
				return fmt.Errorf("refusing to overwrite %s", p)
			}
			fmt.Println(p)
			return nil
		} else if !os.IsNotExist(err) {
			return err
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = f.WriteString(svg)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Println(p)
		return nil
	}
	if err = render("before", false); err != nil {
		return err
	}
	if err = replace("subscription-after.ics"); err != nil {
		return err
	}
	now = now.Add(5 * time.Minute)
	if _, err = store.RefreshSubscription(now); err != nil {
		return err
	}
	if err = render("after", false); err != nil {
		return err
	}
	if err = os.WriteFile(source, []byte("not a calendar"), 0600); err != nil {
		return err
	}
	now = now.Add(5 * time.Minute)
	if _, err = store.RefreshSubscription(now); err != nil {
		return err
	}
	return render("stale", true)
}
