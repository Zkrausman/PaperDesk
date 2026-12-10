//go:build ignore

// Run from the repository root: go run frontend/tools/generate_icons.go
// (use -check to compare every generated file without writing).
// The owner's approved rectangular PNG is the only artwork source.
// Header copies retain exact bytes. Square platform icons use transparent
// letterboxing and premultiplied-alpha full-frame area downsampling, never
// a crop, redraw, opaque underlay, distortion or optical hint.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"
)

const source = "frontend/artwork/paperdesk-approved.png"
const sourceSHA = "4c58a363885954296d527c9131bef96478a7b22b5b4dfd990a3fe2c2d45f2ca2"
const side = 2048
const sourceHeight = 1152
const destination = "frontend/public/icons"

// areaResize maps the full square containing the original 16:9 image
// to each square platform size. Exact rational overlap, premultiplied
// color sums and unpremultiplication preserve translucent edges without
// dark/opaque padding or changing any aspect ratio.
func areaResize(src *image.NRGBA, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	denom := uint64(side * side)
	for dy := 0; dy < size; dy++ {
		y0, y1 := dy*side, (dy+1)*side
		for dx := 0; dx < size; dx++ {
			x0, x1 := dx*side, (dx+1)*side
			var sums [3]uint64
			var alpha uint64
			for sy := y0 / size; sy < (y1+size-1)/size; sy++ {
				wy := min(y1, (sy+1)*size) - max(y0, sy*size)
				for sx := x0 / size; sx < (x1+size-1)/size; sx++ {
					wx := min(x1, (sx+1)*size) - max(x0, sx*size)
					w := uint64(wx * wy)
					i := src.PixOffset(sx, sy)
					aw := uint64(src.Pix[i+3]) * w
					alpha += aw
					for k := range sums {
						sums[k] += uint64(src.Pix[i+k]) * aw
					}
				}
			}
			i := dst.PixOffset(dx, dy)
			if a := uint8((alpha + denom/2) / denom); a != 0 {
				for k := range sums {
					dst.Pix[i+k] = uint8((sums[k] + alpha/2) / alpha)
				}
				dst.Pix[i+3] = a
			}
		}
	}
	return dst
}

func encodePNG(src *image.NRGBA) []byte {
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestCompression}
	if err := encoder.Encode(&out, src); err != nil {
		log.Fatal(err)
	}
	return out.Bytes()
}

// PNG-in-ICO retains the same resized artwork at each supported resolution.
func encodeICO(sizes []int, images map[int][]byte) []byte {
	header := make([]byte, 6+16*len(sizes))
	binary.LittleEndian.PutUint16(header[2:4], 1)
	binary.LittleEndian.PutUint16(header[4:6], uint16(len(sizes)))
	offset := len(header)
	var payload bytes.Buffer
	for i, size := range sizes {
		entry := header[6+16*i : 6+16*(i+1)]
		entry[0], entry[1] = byte(size%256), byte(size%256)
		binary.LittleEndian.PutUint16(entry[4:6], 1)
		binary.LittleEndian.PutUint16(entry[6:8], 32)
		pngBytes := images[size]
		binary.LittleEndian.PutUint32(entry[8:12], uint32(len(pngBytes)))
		binary.LittleEndian.PutUint32(entry[12:16], uint32(offset))
		offset += len(pngBytes)
		payload.Write(pngBytes)
	}
	return append(header, payload.Bytes()...)
}

func main() {
	check := flag.Bool("check", false, "verify tracked assets without writing")
	flag.Parse()
	raw, err := os.ReadFile(source)
	if err != nil {
		log.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != sourceSHA {
		log.Fatal("approved artwork SHA-256 mismatch")
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil || decoded.Bounds() != image.Rect(0, 0, side, sourceHeight) {
		log.Fatal("approved artwork must be the exact 2048x1152 transparent PNG")
	}
	// Preserve the full landscape including every transparent source pixel.
	// Square icon formats require only centered transparent top/bottom padding.
	src := image.NewNRGBA(image.Rect(0, 0, side, side))
	top := (side - sourceHeight) / 2
	draw.Draw(src, image.Rect(0, top, side, top+sourceHeight), decoded, decoded.Bounds().Min, draw.Src)
	images := map[int][]byte{}
	for _, size := range []int{16, 32, 48, 64, 128, 180, 192, 256, 512} {
		images[size] = encodePNG(areaResize(src, size))
	}
	ico := encodeICO([]int{16, 32, 48, 64, 128, 256}, images)
	files := []struct {
		name string
		data []byte
	}{
		{filepath.Join(destination, "brand.png"), raw},
		{filepath.Join(destination, "icon-192.png"), images[192]},
		{filepath.Join(destination, "icon-256.png"), images[256]},
		{filepath.Join(destination, "icon-512.png"), images[512]},
		{filepath.Join(destination, "touch-180.png"), images[180]},
		{filepath.Join(destination, "favicon.ico"), ico},
		{"web/paperdesk-brand.png", raw},
		{"web/paperdesk.png", images[192]},
		{"web/favicon.ico", ico},
	}
	for _, file := range files {
		if *check {
			got, err := os.ReadFile(file.name)
			if err != nil || !bytes.Equal(got, file.data) {
				log.Fatalf("generated icon differs: %s", file.name)
			}
		} else if err := os.WriteFile(file.name, file.data, 0644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%s %d bytes sha256=%x\n", file.name, len(file.data), sha256.Sum256(file.data))
	}
	for _, old := range []string{
		"frontend/public/icons/maskable-512.png", "frontend/public/icons/paperdesk.svg", "web/paperdesk.svg",
	} {
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			log.Fatalf("obsolete icon must be removed: %s", old)
		}
	}
}
