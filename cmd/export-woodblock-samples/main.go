// Reproduce the native contact sheet from verified bundled art and a local plate.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"paperdesk/internal/paperdesk"
	"path/filepath"
)

func main() {
	out := flag.String("out", "samples/woodblock", "sample output directory")
	plate := flag.Bool("plate", false, "emit contact-sheet SVG plate")
	flag.Parse()
	if e := os.MkdirAll(*out, 0755); e != nil {
		panic(e)
	}
	path := filepath.Join(*out, "contact-sheet.png")
	var data []byte
	if *plate {
		path = filepath.Join(*out, "contact-sheet-plate.svg")
		data = []byte(paperdesk.WoodblockContactSheetSVG())
	} else {
		raw, e := os.ReadFile(filepath.Join(*out, "contact-sheet-plate.png"))
		if e != nil {
			panic(e)
		}
		data, e = paperdesk.RenderWoodblockContactSheet(raw)
		if e != nil {
			panic(e)
		}
	}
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
