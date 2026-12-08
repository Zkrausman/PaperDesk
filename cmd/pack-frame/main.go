package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"paperdesk/internal/paperdesk"
)

func main() {
	in := flag.String("in", "", "exact palette 800×480 PNG input")
	out := flag.String("out", ".paperdesk/device/current.pdk", "PDK1 frame output")
	replace := flag.Bool("replace", false, "explicitly replace an existing frame atomically")
	clear := flag.Bool("clear-for-storage", false, "generate an all-white PDK1 frame (requires an explicit -out)")
	flag.Parse()
	explicitOut := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "out" {
			explicitOut = true
		}
	})
	if *out == "" || (*clear && (*in != "" || !explicitOut)) || (!*clear && *in == "") {
		log.Fatal("specify -in for a PNG, or -clear-for-storage with an explicit -out (no -in)")
	}
	if !*replace {
		if _, e := os.Lstat(*out); e == nil {
			log.Fatal("output exists; use -replace to publish a replacement")
		} else if !os.IsNotExist(e) {
			log.Fatal(e)
		}
	}
	var frame []byte
	if *clear {
		frame = paperdesk.StorageClearFrame()
	} else {
		f, e := os.Open(*in)
		if e != nil {
			log.Fatal(e)
		}
		data, e := io.ReadAll(io.LimitReader(f, paperdesk.MaxFramePNGBytes+1))
		_ = f.Close()
		if e != nil {
			log.Fatal(e)
		}
		frame, e = paperdesk.PackFramePNG(data)
		if e != nil {
			log.Fatal(e)
		}
	}
	if e := paperdesk.PublishFrame(*out, frame); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("PDK1: %d bytes, SHA-256 %x\n", len(frame), sha256.Sum256(frame))
}
