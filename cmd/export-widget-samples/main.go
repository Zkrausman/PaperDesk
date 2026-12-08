// Export deterministic M16 native widget specimens with synthetic data only.
package main

import (
	"bytes"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
)

func main() {
	dir := "samples/m16"
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		panic(e)
	}
	for _, theme := range paperdesk.ThemePresets() {
		if theme.ID != "newspaper" && theme.ID != "midnight" && theme.ID != "bauhaus" {
			continue
		}
		b, _, e := paperdesk.ThemePreview(theme, "custom")
		if e != nil {
			panic(e)
		}
		path := filepath.Join(dir, theme.ID+"-composition.svg")
		if old, e := os.ReadFile(path); e == nil {
			if !bytes.Equal(old, b) {
				panic("refusing to overwrite " + path)
			}
		} else if os.IsNotExist(e) {
			f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if e != nil {
				panic(e)
			}
			if _, e = f.Write(b); e != nil {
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
