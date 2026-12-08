// Export independent display header/footer states using the native museum compositor.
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
	out := "samples/display-chrome"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if e := os.MkdirAll(out, 0755); e != nil {
		panic(e)
	}
	s := paperdesk.DefaultConfig().Scenes[4]
	s.MuseumWork = "red-fuji"
	s.MuseumContext = true
	for _, entry := range []struct {
		name           string
		header, footer bool
	}{{"clean", false, false}, {"header", true, false}, {"footer", false, true}, {"header-footer", true, true}} {
		s.ShowHeader, s.ShowFooter = entry.header, entry.footer
		data, e := paperdesk.RenderMuseum(s, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC))
		if e != nil {
			panic(e)
		}
		path := filepath.Join(out, entry.name+".png")
		if old, e := os.ReadFile(path); e == nil {
			if !bytes.Equal(old, data) {
				panic("refusing to overwrite " + path)
			}
		} else if os.IsNotExist(e) {
			f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if e != nil {
				panic(e)
			}
			if _, e = f.Write(data); e != nil {
				panic(e)
			}
			if e = f.Close(); e != nil {
				panic(e)
			}
		} else {
			panic(e)
		}
		fmt.Println(path)
	}
}
