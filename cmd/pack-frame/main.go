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
	flag.Parse()
	if *in == "" || *out == "" {
		log.Fatal("specify -in and -out")
	}
	if !*replace {
		if _, e := os.Lstat(*out); e == nil {
			log.Fatal("output exists; use -replace to publish a replacement")
		} else if !os.IsNotExist(e) {
			log.Fatal(e)
		}
	}
	f, e := os.Open(*in)
	if e != nil {
		log.Fatal(e)
	}
	data, e := io.ReadAll(io.LimitReader(f, paperdesk.MaxFramePNGBytes+1))
	_ = f.Close()
	if e != nil {
		log.Fatal(e)
	}
	frame, e := paperdesk.PackFramePNG(data)
	if e != nil {
		log.Fatal(e)
	}
	if e = paperdesk.PublishFrame(*out, frame); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("PDK1: %d bytes, SHA-256 %x\n", len(frame), sha256.Sum256(frame))
}
