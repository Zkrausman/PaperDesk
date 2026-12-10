package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image/color"
	"image/png"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const FrameHeaderSize = 20
const FramePayloadSize = CanvasWidth * CanvasHeight / 2
const FrameWireSize = FrameHeaderSize + FramePayloadSize
const MaxFramePNGBytes = 2 << 20
const FrameContentType = "application/vnd.paperdesk.frame"

// PDK1 uses two palette indices per byte, high nibble first, in row-major order.
// All multi-byte fields are big-endian. CRC-32/IEEE detects accidental corruption.
func PackFramePNG(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > MaxFramePNGBytes {
		return nil, errors.New("frame PNG must be nonempty and at most 2 MiB")
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(data))
	if e != nil || cfg.Width != CanvasWidth || cfg.Height != CanvasHeight {
		return nil, errors.New("frame must be an 800×480 PNG")
	}
	img, e := png.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	out := newFrame()
	table := make(map[color.RGBA64]uint8, len(photoPalette))
	for i, c := range photoPalette {
		table[color.RGBA64Model.Convert(c).(color.RGBA64)] = uint8(i)
	}
	for y := 0; y < CanvasHeight; y++ {
		for x := 0; x < CanvasWidth; x++ {
			// RGBA64 conversion preserves full channel and alpha precision;
			// reducing to 8-bit here would silently accept near-ink pixels.
			c := color.RGBA64Model.Convert(img.At(x, y)).(color.RGBA64)
			idx, ok := table[c]
			if !ok {
				return nil, fmt.Errorf("non-palette or transparent pixel at (%d,%d)", x, y)
			}
			pos := y*CanvasWidth + x
			if pos%2 == 0 {
				out[FrameHeaderSize+pos/2] = idx << 4
			} else {
				out[FrameHeaderSize+pos/2] |= idx
			}
		}
	}
	binary.BigEndian.PutUint32(out[16:20], crc32.ChecksumIEEE(out[FrameHeaderSize:]))
	return out, nil
}

// StorageClearFrame is an ordinary all-white PDK1 frame. It does not
// introduce a device command or bypass the normal refresh and cache policy.
func StorageClearFrame() []byte {
	out := newFrame()
	for i := FrameHeaderSize; i < len(out); i++ {
		out[i] = 0x11
	}
	binary.BigEndian.PutUint32(out[16:20], crc32.ChecksumIEEE(out[FrameHeaderSize:]))
	return out
}
func newFrame() []byte {
	out := make([]byte, FrameWireSize)
	copy(out, "PDK1")
	out[4] = 1
	out[5] = 1
	binary.BigEndian.PutUint16(out[6:8], CanvasWidth)
	binary.BigEndian.PutUint16(out[8:10], CanvasHeight)
	binary.BigEndian.PutUint32(out[12:16], FramePayloadSize)
	return out
}
func ValidateFrame(data []byte) error {
	if len(data) != FrameWireSize {
		return fmt.Errorf("frame must be exactly %d bytes", FrameWireSize)
	}
	if string(data[:4]) != "PDK1" || data[4] != 1 || data[5] != 1 || binary.BigEndian.Uint16(data[6:8]) != CanvasWidth || binary.BigEndian.Uint16(data[8:10]) != CanvasHeight || data[10] != 0 || data[11] != 0 || binary.BigEndian.Uint32(data[12:16]) != FramePayloadSize {
		return errors.New("invalid PDK1 header")
	}
	if binary.BigEndian.Uint32(data[16:20]) != crc32.ChecksumIEEE(data[FrameHeaderSize:]) {
		return errors.New("frame checksum mismatch")
	}
	for _, b := range data[FrameHeaderSize:] {
		if b>>4 > 5 || b&15 > 5 {
			return errors.New("frame contains an invalid palette index")
		}
	}
	return nil
}
func LoadFrame(path string) ([]byte, error) {
	data, e := readDeviceFile(path, FrameWireSize)
	if e != nil {
		return nil, e
	}
	return data, ValidateFrame(data)
}

// Read explicitly selected feed input using the existing bounded, no-follow
// regular-file reader on Linux and Windows. Return only fixed diagnostics,
// never filenames or file contents.
func readDeviceFile(path string, max int) ([]byte, error) {
	if !safeRegularSubscriptionSupported {
		return nil, errors.New("safe device feed file access requires Linux or Windows")
	}
	absolute, err := filepath.Abs(path)
	if path == "" || err != nil || validateSubscriptionPath(absolute) != nil {
		return nil, errors.New("select a local regular file")
	}
	root, err := os.OpenRoot(filepath.Dir(absolute))
	if err == nil {
		defer root.Close()
		if validateSubscriptionRoot(root) != nil {
			return nil, errors.New("select a local regular file")
		}
		var data []byte
		data, err = readRegularBounded(root, filepath.Base(absolute), max)
		if err == nil {
			return data, nil
		}
	}
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, os.ErrNotExist
	case errors.Is(err, errNotRegular):
		return nil, errors.New("select a regular file, not a link or directory")
	case errors.Is(err, errRegularLimit):
		return nil, errors.New("file exceeds the size limit")
	case errors.Is(err, errSourceChanged):
		return nil, errors.New("file changed while being read; retry")
	default:
		return nil, errors.New("file could not be read; check local permissions")
	}
}

// ReadDeviceTokenFile never exposes a filename or token in a diagnostic.
// Accept the customary trailing newline (including CRLF), not unbounded input.
func ReadDeviceTokenFile(path string) (string, error) {
	raw, err := readDeviceFile(path, 130)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", errors.New("token file not found; create it privately and pass -token-file")
		}
		return "", fmt.Errorf("token file: %w; use a private file containing 32–128 ASCII token characters", err)
	}
	token := strings.TrimSpace(string(raw))
	if ValidateDeviceToken(token) != nil {
		return "", errors.New("token file must contain a 32–128 character token using only ASCII letters, digits, underscores or hyphens; do not paste it into the command")
	}
	return token, nil
}

func PublishFrame(path string, data []byte) error {
	if e := ValidateFrame(data); e != nil {
		return e
	}
	return atomicData(path, data)
}
func ParseDeviceAddress(value string) (netip.Addr, error) {
	host, port, e := net.SplitHostPort(value)
	if e != nil {
		return netip.Addr{}, errors.New("use an explicit private IPv4 bind address and port")
	}
	addr, e := netip.ParseAddr(host)
	if e != nil || !addr.Is4() || !addr.IsPrivate() && !addr.IsLoopback() {
		return netip.Addr{}, errors.New("device feed must bind an explicit RFC1918 or loopback IPv4 address")
	}
	num, e := strconv.Atoi(port)
	if e != nil || num < 1 || num > 65535 {
		return netip.Addr{}, errors.New("invalid TCP port")
	}
	return addr, nil
}
func ValidateDeviceToken(token string) error {
	if len(token) < 32 || len(token) > 128 {
		return errors.New("device token must contain 32–128 ASCII letters, digits, underscores or hyphens")
	}
	for _, c := range token {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return errors.New("invalid token character")
		}
	}
	return nil
}
func SelectFeedFrame(paths []string, intervalMinutes int, elapsed time.Duration) (string, error) {
	if len(paths) < 1 || len(paths) > 32 || intervalMinutes < 5 || intervalMinutes > 1440 || elapsed < 0 {
		return "", errors.New("feed needs 1–32 frames and a 5–1440 minute interval")
	}
	for _, path := range paths {
		if path == "" {
			return "", errors.New("empty frame path")
		}
	}
	slot := int64(elapsed/(time.Duration(intervalMinutes)*time.Minute)) % int64(len(paths))
	return paths[slot], nil
}
func NewDeviceFeed(paths []string, intervalMinutes int, token string, elapsed func() time.Duration) (http.Handler, error) {
	if _, e := SelectFeedFrame(paths, intervalMinutes, 0); e != nil {
		return nil, e
	}
	if token != "" {
		if e := ValidateDeviceToken(token); e != nil {
			return nil, e
		}
	}
	if elapsed == nil {
		return nil, errors.New("elapsed time source required")
	}
	paths = append([]string(nil), paths...)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if (r.URL.Path != "/frame" && r.URL.Path != "/status") || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", 405)
			return
		}
		if token != "" {
			provided, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "unauthorized", 401)
				return
			}
		}
		age := elapsed()
		path, e := SelectFeedFrame(paths, intervalMinutes, age)
		if e != nil {
			http.Error(w, "frame unavailable", 503)
			return
		}
		data, e := LoadFrame(path)
		if e != nil {
			http.Error(w, "frame unavailable", 503)
			return
		}
		digest := sha256.Sum256(data)
		if r.URL.Path == "/status" {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(struct {
				Available       bool   `json:"available"`
				FrameNumber     int    `json:"frameNumber"`
				FrameCount      int    `json:"frameCount"`
				IntervalMinutes int    `json:"intervalMinutes"`
				SHA256          string `json:"sha256"`
			}{true, int(age/(time.Duration(intervalMinutes)*time.Minute)%time.Duration(len(paths))) + 1, len(paths), intervalMinutes, fmt.Sprintf("%x", digest)})
			return
		}
		w.Header().Set("Content-Type", FrameContentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, digest))
		w.WriteHeader(200)
		_, _ = w.Write(data)
	}), nil
}

// ReadLocalDeviceArtifact uses the existing bounded no-follow regular-file
// reader for explicitly selected offline device packages. It does not start
// a listener or expose file content/path in errors. The caller must perform
// its own format validation.
func ReadLocalDeviceArtifact(path string, maxBytes int) ([]byte, error) {
	if maxBytes <= 0 || maxBytes > 8<<20 {
		return nil, errors.New("invalid local artifact size bound")
	}
	return readDeviceFile(path, maxBytes)
}
