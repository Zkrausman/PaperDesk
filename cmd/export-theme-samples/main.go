// Export native Theme Studio specimens from fixed local data.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
	"strings"
)

func main() {
	out := flag.String("out", "samples/m13", "output directory")
	flag.Parse()
	if e := run(*out); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func write(p string, b []byte) error {
	if old, e := os.ReadFile(p); e == nil {
		if bytes.Equal(old, b) {
			fmt.Println(p)
			return nil
		}
		return fmt.Errorf("refusing to overwrite %s", p)
	} else if !os.IsNotExist(e) {
		return e
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce == nil {
		fmt.Println(p)
	}
	return ce
}
func run(out string) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	presets := append(paperdesk.ThemePresets(), paperdesk.Theme{ID: "custom-sunprint", Name: "Sunprint", Background: "#F7F5EF", Text: "#39769B", Accent: "#D85045", Secondary: "#20201E"})
	for _, t := range presets {
		samples := []string{"dashboard"}
		if t.ID == "midnight" {
			samples = append(samples, "weather", "museum", "sky")
		}
		if t.ID == "bauhaus" {
			samples = append(samples, "weather", "ambient")
		}
		for _, sample := range samples {
			b, kind, e := paperdesk.ThemePreview(t, sample)
			if e != nil {
				return e
			}
			ext := ".svg"
			if strings.HasPrefix(kind, "image/png") {
				ext = ".png"
			}
			if e = write(filepath.Join(out, t.ID+"-"+sample+ext), b); e != nil {
				return e
			}
		}
	}
	return nil
}
