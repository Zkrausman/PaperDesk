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
	out := flag.String("out", "samples/m10", "output directory")
	captions := flag.Bool("captions", false, "emit caption plate SVGs")
	flag.Parse()
	if e := run(*out, *captions); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func write(path string, data []byte) error {
	if old, e := os.ReadFile(path); e == nil {
		if bytes.Equal(old, data) {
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
	_, e = f.Write(data)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr == nil {
		fmt.Println(path)
	}
	return closeErr
}
func run(out string, captions bool) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	for _, w := range paperdesk.MuseumWorks() {
		if captions {
			svg, e := paperdesk.MuseumCaptionSVG(w.ID)
			if e != nil {
				return e
			}
			if e = write(filepath.Join(out, w.ID+"-caption.svg"), []byte(svg)); e != nil {
				return e
			}
			continue
		}
		s := paperdesk.DefaultConfig().Scenes[4]
		s.MuseumWork = w.ID
		for _, caption := range []bool{true, false} {
			s.MuseumCaption = caption
			b, e := paperdesk.RenderMuseum(s, time.Time{})
			if e != nil {
				return e
			}
			name := w.ID
			if !caption {
				name += "-uncaptioned"
			}
			if e = write(filepath.Join(out, name+".png"), b); e != nil {
				return e
			}
		}
	}
	return nil
}
