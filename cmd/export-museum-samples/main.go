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
	context := flag.Bool("context-plates", false, "emit curator and fallback plates")
	curator := flag.Bool("curator", false, "emit curated artwork frames")
	legacy := flag.Bool("legacy", false, "only original three M10 works")
	natural := flag.Bool("natural", false, "only natural history works")
	flag.Parse()
	if e := run(*out, *captions, *context, *curator, *legacy, *natural); e != nil {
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
func run(out string, captions, context, curator, legacy, natural bool) error {
	if e := os.MkdirAll(out, 0755); e != nil {
		return e
	}
	for i, w := range paperdesk.MuseumWorks() {
		if natural && w.Collection != "botanical" && w.Collection != "birds" && w.Collection != "astronomical" {
			continue
		}
		if legacy && i >= 3 {
			break
		}
		if context {
			svg, e := paperdesk.MuseumContextSVG(w.ID)
			if e != nil {
				return e
			}
			if e = write(filepath.Join(out, w.ID+"-context.svg"), []byte(svg)); e != nil {
				return e
			}
			continue
		}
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
		if curator {
			s.MuseumContext = true
			b, e := paperdesk.RenderMuseum(s, time.Time{})
			if e != nil {
				return e
			}
			if e = write(filepath.Join(out, w.ID+"-curator.png"), b); e != nil {
				return e
			}
			continue
		}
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
	if context {
		return write(filepath.Join(out, "museum-fallback.svg"), []byte(paperdesk.MuseumFallbackSVG()))
	}
	return nil
}
