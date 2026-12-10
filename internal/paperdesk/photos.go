package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

const MaxPhotoBytes = 8 << 20
const MaxPhotoPixels = 12_000_000
const MaxPhotos = 32

var photoPalette = color.Palette{color.RGBA{32, 32, 30, 255}, color.RGBA{247, 245, 239, 255}, color.RGBA{216, 80, 69, 255}, color.RGBA{240, 200, 75, 255}, color.RGBA{88, 132, 105, 255}, color.RGBA{57, 118, 155, 255}}

type PhotoInfo struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}
type PhotoLibrary struct {
	dir string
	mu  sync.Mutex
}

func NewPhotoLibrary(dir string) *PhotoLibrary { return &PhotoLibrary{dir: dir} }
func validPhotoID(id string) bool {
	if len(id) != 64 {
		return false
	}
	decoded, e := hex.DecodeString(id)
	return e == nil && len(decoded) == 32 && id == hex.EncodeToString(decoded)
}
func decodePhoto(data []byte) (image.Image, int, error) {
	if len(data) == 0 || len(data) > MaxPhotoBytes {
		return nil, 0, errors.New("photo must be nonempty JPEG or PNG data of at most 8 MiB")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, 0, errors.New("invalid JPEG or PNG")
	}
	if format != "jpeg" && format != "png" {
		return nil, 0, errors.New("only JPEG and PNG are supported")
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > MaxPhotoPixels {
		return nil, 0, errors.New("photo exceeds 8192 pixels per side or 12 megapixels")
	}
	img, got, err := image.Decode(bytes.NewReader(data))
	if err != nil || got != format || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return nil, 0, errors.New("photo could not be decoded consistently")
	}
	return img, photoOrientation(data, format), nil
}
func orientedSize(w, h, o int) (int, int) {
	if o >= 5 && o <= 8 {
		return h, w
	}
	return w, h
}
func orientedPoint(x, y, w, h, o int) (int, int) {
	switch o {
	case 2:
		return w - 1 - x, y
	case 3:
		return w - 1 - x, h - 1 - y
	case 4:
		return x, h - 1 - y
	case 5:
		return y, x
	case 6:
		return y, h - 1 - x
	case 7:
		return w - 1 - y, h - 1 - x
	case 8:
		return w - 1 - y, x
	default:
		return x, y
	}
}
func photoOrientation(data []byte, format string) int {
	if format == "jpeg" {
		for i := 2; i+4 <= len(data) && data[i] == 0xff; {
			marker := data[i+1]
			i += 2
			if marker == 0xda || marker == 0xd9 {
				break
			}
			n := int(binary.BigEndian.Uint16(data[i : i+2]))
			if n < 2 || i+n > len(data) {
				break
			}
			seg := data[i+2 : i+n]
			if marker == 0xe1 && bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
				return tiffOrientation(seg[6:])
			}
			i += n
		}
	}
	if format == "png" {
		for i := 8; i+12 <= len(data); {
			n := uint64(binary.BigEndian.Uint32(data[i : i+4]))
			if n > uint64(len(data)-i-12) {
				break
			}
			if string(data[i+4:i+8]) == "eXIf" {
				return tiffOrientation(data[i+8 : i+8+int(n)])
			}
			i += 12 + int(n)
		}
	}
	return 1
}
func tiffOrientation(data []byte) int {
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 {
		return 1
	}
	off := uint64(order.Uint32(data[4:8]))
	if off > uint64(len(data)-2) {
		return 1
	}
	i := int(off)
	count := int(order.Uint16(data[i : i+2]))
	i += 2
	for j := 0; j < count && i+12 <= len(data); j++ {
		if order.Uint16(data[i:i+2]) == 0x112 && order.Uint16(data[i+2:i+4]) == 3 && order.Uint32(data[i+4:i+8]) == 1 {
			v := int(order.Uint16(data[i+8 : i+10]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
		i += 12
	}
	return 1
}
func photoInfo(id string, img image.Image, o int) PhotoInfo {
	w, h := orientedSize(img.Bounds().Dx(), img.Bounds().Dy(), o)
	return PhotoInfo{id, w, h}
}
func (p *PhotoLibrary) Import(data []byte) (PhotoInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	img, o, err := decodePhoto(data)
	if err != nil {
		return PhotoInfo{}, err
	}
	id := fmt.Sprintf("%x", sha256.Sum256(data))
	info := photoInfo(id, img, o)
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		return PhotoInfo{}, err
	}
	path := filepath.Join(p.dir, id+".img")
	if _, err := os.Stat(path); err == nil {
		return info, nil
	}
	files, err := os.ReadDir(p.dir)
	if err != nil {
		return PhotoInfo{}, err
	}
	count := 0
	for _, entry := range files {
		n := entry.Name()
		if entry.Type().IsRegular() && len(n) == 68 && n[64:] == ".img" && validPhotoID(n[:64]) {
			count++
		}
	}
	if count >= MaxPhotos {
		return PhotoInfo{}, errors.New("gallery is full (32 photos)")
	}
	if err := atomicData(path, data); err != nil {
		return PhotoInfo{}, err
	}
	return info, nil
}
func (p *PhotoLibrary) listLocked() ([]PhotoInfo, error) {
	entries, err := os.ReadDir(p.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []PhotoInfo{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []PhotoInfo{}
	for _, entry := range entries {
		n := entry.Name()
		if entry.Type().IsRegular() && len(n) == 68 && n[64:] == ".img" && validPhotoID(n[:64]) {
			if len(out) >= MaxPhotos {
				return nil, errors.New("gallery exceeds 32 files")
			}
			data, err := readBounded(filepath.Join(p.dir, n), MaxPhotoBytes)
			if err != nil {
				return nil, err
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxPhotoPixels {
				return nil, errors.New("invalid stored photo")
			}
			w, h := orientedSize(cfg.Width, cfg.Height, photoOrientation(data, format))
			out = append(out, PhotoInfo{n[:64], w, h})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
func (p *PhotoLibrary) List() ([]PhotoInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.listLocked()
}
func (p *PhotoLibrary) Render(id, fit, dither string) ([]byte, error) {
	return p.renderAt(id, fit, dither, CanvasWidth, CanvasHeight)
}
func (p *PhotoLibrary) Thumbnail(id string) ([]byte, error) {
	return p.renderAt(id, "contain", "none", 160, 96)
}
func (p *PhotoLibrary) renderAt(id, fit, dither string, width, height int) ([]byte, error) {
	return p.renderAtMat(id, fit, dither, width, height, 1)
}
func (p *PhotoLibrary) renderAtMat(id, fit, dither string, width, height int, mat uint8) ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !validPhotoID(id) {
		return nil, errors.New("invalid photo id")
	}
	data, err := readBounded(filepath.Join(p.dir, id+".img"), MaxPhotoBytes)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(data)) != id {
		return nil, errors.New("stored photo digest mismatch")
	}
	return renderPhotoAtMat(data, fit, dither, width, height, mat)
}

// smartCropOrigin estimates a focus point from a fixed 32×32 oriented
// luminance grid. Contrast-rich content receives more weight; a mild center
// prior prevents arbitrary movement in nearly uniform images. It is a local
// heuristic, not subject/face detection, and always clamps to cover bounds.
func smartCropOrigin(img image.Image, o, w, h, width, height int, scale float64) (float64, float64) {
	const grid = 32
	var lum [grid][grid]float64
	b := img.Bounds()
	for y := 0; y < grid; y++ {
		for x := 0; x < grid; x++ {
			sx := min(w-1, int((float64(x)+.5)*float64(w)/grid))
			sy := min(h-1, int((float64(y)+.5)*float64(h)/grid))
			xx, yy := orientedPoint(sx, sy, b.Dx(), b.Dy(), o)
			r, g, blue, a := img.At(xx+b.Min.X, yy+b.Min.Y).RGBA()
			lum[y][x] = (.2126*float64(r)+.7152*float64(g)+.0722*float64(blue))/257 + (1-float64(a)/65535)*245
		}
	}
	var total, sx, sy float64
	for y := 1; y < grid-1; y++ {
		for x := 1; x < grid-1; x++ {
			dx := math.Abs(lum[y][x+1] - lum[y][x-1])
			dy := math.Abs(lum[y+1][x] - lum[y-1][x])
			weight := math.Max(0, math.Min(180, dx+dy)-8)
			total += weight
			sx += weight * (float64(x) + .5) / grid
			sy += weight * (float64(y) + .5) / grid
		}
	}
	cx, cy := .5, .5
	if total > 100 {
		cx = .15*.5 + .85*sx/total
		cy = .15*.5 + .85*sy/total
	}
	ox := float64(width)/2 - cx*float64(w)*scale
	oy := float64(height)/2 - cy*float64(h)*scale
	return math.Max(float64(width)-float64(w)*scale, math.Min(0, ox)), math.Max(float64(height)-float64(h)*scale, math.Min(0, oy))
}

// RenderPhoto applies EXIF orientation, centered contain/cover or a bounded
// contrast-based smart crop, and deterministic
// weighted nearest ink, ordered Bayer or error-diffusion dithering. The source is never changed.
func RenderPhoto(data []byte, fit, dither string) ([]byte, error) {
	return renderPhotoAt(data, fit, dither, CanvasWidth, CanvasHeight)
}
func renderPhotoAt(data []byte, fit, dither string, width, height int) ([]byte, error) {
	return renderPhotoAtMat(data, fit, dither, width, height, 1)
}
func renderPhotoAtMat(data []byte, fit, dither string, width, height int, mat uint8) ([]byte, error) {
	if int(mat) >= len(photoPalette) {
		return nil, errors.New("invalid photo mat ink")
	}

	if fit != "contain" && fit != "cover" && fit != "smart" {
		return nil, errors.New("fit must be contain, cover or smart")
	}
	if dither != "none" && dither != "ordered" && dither != "diffusion" {
		return nil, errors.New("dither must be none, ordered or diffusion")
	}
	img, o, err := decodePhoto(data)
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	w, h := orientedSize(bounds.Dx(), bounds.Dy(), o)
	scale := math.Min(float64(width)/float64(w), float64(height)/float64(h))
	if fit == "cover" || fit == "smart" {
		scale = math.Max(float64(width)/float64(w), float64(height)/float64(h))
	}
	ox := (float64(width) - float64(w)*scale) / 2
	oy := (float64(height) - float64(h)*scale) / 2
	if fit == "smart" {
		ox, oy = smartCropOrigin(img, o, w, h, width, height, scale)
	}
	out := image.NewPaletted(image.Rect(0, 0, width, height), photoPalette)
	var current, next [][3]float64
	if dither == "diffusion" {
		current = make([][3]float64, width+2)
		next = make([][3]float64, width+2)
	}
	mr, mg, mb, _ := photoPalette[mat].RGBA()
	matte := [3]float64{float64(mr) / 257, float64(mg) / 257, float64(mb) / 257}
	bayer := [4][4]int{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			sx := (float64(x)+.5-ox)/scale - .5
			sy := (float64(y)+.5-oy)/scale - .5
			if sx < -.5 || sx >= float64(w)-.5 || sy < -.5 || sy >= float64(h)-.5 {
				out.SetColorIndex(x, y, mat)
				continue
			}
			var rgb [3]float64
			alphaSum, totalWeight := 0., 0.
			// image.Color.RGBA supplies premultiplied 16-bit channels.
			// Composite against the selected mat before filtering.
			accumulate := func(x, y int, weight float64) {
				if weight <= 0 {
					return
				}
				xx, yy := orientedPoint(x, y, bounds.Dx(), bounds.Dy(), o)
				r, g, b, a := img.At(xx+bounds.Min.X, yy+bounds.Min.Y).RGBA()
				alpha := float64(a) / 65535
				rgb[0] += weight * (float64(r)/257 + (1-alpha)*matte[0])
				rgb[1] += weight * (float64(g)/257 + (1-alpha)*matte[1])
				rgb[2] += weight * (float64(b)/257 + (1-alpha)*matte[2])
				alphaSum += weight * alpha
				totalWeight += weight
			}
			if scale < 1 {
				// Integrate the full source footprint when shrinking. A single
				// bilinear sample aliases repeated patterns at integer scales.
				half := .5 / scale
				left, right := math.Max(0, sx+.5-half), math.Min(float64(w), sx+.5+half)
				top, bottom := math.Max(0, sy+.5-half), math.Min(float64(h), sy+.5+half)
				for yy := int(math.Floor(top)); yy < min(h, int(math.Ceil(bottom))); yy++ {
					wy := math.Min(bottom, float64(yy+1)) - math.Max(top, float64(yy))
					for xx := int(math.Floor(left)); xx < min(w, int(math.Ceil(right))); xx++ {
						wx := math.Min(right, float64(xx+1)) - math.Max(left, float64(xx))
						accumulate(xx, yy, wx*wy)
					}
				}
				if totalWeight > 0 {
					for k := range rgb {
						rgb[k] /= totalWeight
					}
				}
			} else {
				sx = math.Max(0, math.Min(float64(w-1), sx))
				sy = math.Max(0, math.Min(float64(h-1), sy))
				ix, iy := int(sx), int(sy)
				fx, fy := sx-float64(ix), sy-float64(iy)
				for dy := 0; dy <= 1; dy++ {
					for dx := 0; dx <= 1; dx++ {
						weight := []float64{1 - fx, fx}[dx] * []float64{1 - fy, fy}[dy]
						accumulate(min(ix+dx, w-1), min(iy+dy, h-1), weight)
					}
				}
			}
			// Transparent pixels are part of the mat, not dithered artwork.
			// Do not diffuse error into or through such pixels.
			if alphaSum == 0 || totalWeight <= 0 {
				out.SetColorIndex(x, y, mat)
				continue
			}

			if dither == "diffusion" {
				for k := 0; k < 3; k++ {
					rgb[k] = math.Max(0, math.Min(255, rgb[k]+current[x+1][k]))
				}
			}
			shift := 0.
			if dither == "ordered" {
				shift = (float64(bayer[y%4][x%4]) - 7.5) * 5
			}
			best := math.Inf(1)
			idx := uint8(0)
			for i, c := range photoPalette {
				r, g, b, _ := c.RGBA()
				dr := math.Max(0, math.Min(255, rgb[0]+shift)) - float64(r)/257
				dg := math.Max(0, math.Min(255, rgb[1]+shift)) - float64(g)/257
				db := math.Max(0, math.Min(255, rgb[2]+shift)) - float64(b)/257
				dist := 3*dr*dr + 4*dg*dg + 2*db*db
				if dist < best {
					best = dist
					idx = uint8(i)
				}
			}
			out.SetColorIndex(x, y, idx)
			if dither == "diffusion" {
				r, g, b, _ := photoPalette[idx].RGBA()
				chosen := [3]float64{float64(r) / 257, float64(g) / 257, float64(b) / 257}
				for k := 0; k < 3; k++ {
					err := rgb[k] - chosen[k]
					current[x+2][k] += err * 7 / 16
					next[x][k] += err * 3 / 16
					next[x+1][k] += err * 5 / 16
					next[x+2][k] += err / 16
				}
			}
		}
		if dither == "diffusion" {
			current, next = next, current
			clear(next)
		}
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, out)
	return buf.Bytes(), err
}
