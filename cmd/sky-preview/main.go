// Explicit local sky setup/export; never prints the private project contact.
// Do not run concurrently with the editor for the same data directory.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root := ""
	if d, e := os.UserConfigDir(); e == nil {
		root = filepath.Join(d, "PaperDesk", "imports")
	}
	data := flag.String("data", root, "private data directory")
	configure := flag.Bool("configure", false, "create initial enabled settings (contact email from stdin)")
	clock := flag.String("time", "21:00", "initial local observation time")
	date := flag.String("date", "", "optional initial pinned civil date")
	refresh := flag.Bool("refresh", false, "check official sources if due")
	out := flag.String("out", "", "private output SVG file")
	flag.Parse()
	if e := run(*data, *configure, *clock, *date, *refresh, *out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run(data string, configure bool, clock, date string, refresh bool, out string) error {
	if data == "" {
		return fmt.Errorf("private data directory required")
	}
	c := paperdesk.NewLocalContent(data)
	p, e := c.Office.Profile()
	if e != nil || !p.Configured {
		return fmt.Errorf("configure the shared office location first")
	}
	old, e := c.Sky.Settings()
	if e != nil {
		return e
	}
	if configure {
		if old.Contact != "" || old.Enabled {
			return fmt.Errorf("sky settings already configured; edit them in the app")
		}
		b, e := io.ReadAll(io.LimitReader(os.Stdin, 257))
		if e != nil || len(b) > 256 {
			return fmt.Errorf("valid contact email required")
		}
		s := paperdesk.SkySettings{Version: 1, Enabled: true, Observation: clock, Date: date, Contact: strings.TrimSpace(string(b))}
		if _, e = c.Sky.Set(s); e != nil {
			return e
		}
		fmt.Println("Private official sky settings saved.")
	}
	if refresh {
		ctx, cancel := context.WithTimeout(context.Background(), 130*time.Second)
		defer cancel()
		c.Sky.Refresh(ctx, p, time.Now())
	}
	_, _, st := c.Sky.State(p, time.Now())
	fmt.Printf("USNO: %s (%s) / JPL: %s (%s)\n", st.USNO, st.USNOProblem, st.JPL, st.JPLProblem)
	if st.At != nil {
		fmt.Println("Observation UTC:", st.At.UTC().Format(time.RFC3339))
	}
	if out == "" {
		return nil
	}
	if e = os.MkdirAll(filepath.Dir(out), 0700); e != nil {
		return e
	}
	b, _, e := c.Render(paperdesk.DefaultConfig().Scenes[3], 0)
	if e != nil {
		return e
	}
	f, e := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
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
	fmt.Println("Private preview saved.")
	return nil
}
