package paperdesk

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pngFrame(t *testing.T, change bool) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, CanvasWidth, CanvasHeight))
	for y := 0; y < CanvasHeight; y++ {
		for x := 0; x < CanvasWidth; x++ {
			c := color.NRGBAModel.Convert(photoPalette[x%6]).(color.NRGBA)
			if change && x == 0 && y == 0 {
				c = color.NRGBA{1, 2, 3, 255}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func TestFrameWireFormatPaletteChecksum(t *testing.T) {
	data := pngFrame(t, false)
	frame, e := PackFramePNG(data)
	if e != nil {
		t.Fatal(e)
	}
	again, e := PackFramePNG(data)
	if e != nil || !bytes.Equal(frame, again) {
		t.Fatal("not deterministic", e)
	}
	if len(frame) != 192020 || string(frame[:4]) != "PDK1" || binary.BigEndian.Uint16(frame[6:8]) != 800 || binary.BigEndian.Uint16(frame[8:10]) != 480 || binary.BigEndian.Uint32(frame[12:16]) != 192000 || binary.BigEndian.Uint32(frame[16:20]) != crc32.ChecksumIEEE(frame[20:]) {
		t.Fatal("invalid wire metadata")
	}
	if !bytes.Equal(frame[20:23], []byte{0x01, 0x23, 0x45}) {
		t.Fatal("wrong nibble order")
	}
	if e = ValidateFrame(frame); e != nil {
		t.Fatal(e)
	}
	for _, idx := range []int{0, 4, 5, 6, 8, 10, 12, 16, len(frame) - 1} {
		bad := append([]byte(nil), frame...)
		bad[idx] ^= 1
		if ValidateFrame(bad) == nil {
			t.Fatalf("corruption at %d accepted", idx)
		}
	}
	bad := append([]byte(nil), frame...)
	bad[20] = 0x6f
	binary.BigEndian.PutUint32(bad[16:20], crc32.ChecksumIEEE(bad[20:]))
	if ValidateFrame(bad) == nil {
		t.Fatal("CRC-valid invalid inks accepted")
	}
	if ValidateFrame(frame[:len(frame)-1]) == nil || ValidateFrame(append(frame, 0)) == nil {
		t.Fatal("incorrect length accepted")
	}
	if _, e = PackFramePNG(pngFrame(t, true)); e == nil {
		t.Fatal("non-palette input accepted")
	}
	if _, e = PackFramePNG(syntheticPhoto(t)); e == nil {
		t.Fatal("wrong dimensions accepted")
	}
	if _, e = PackFramePNG(make([]byte, MaxFramePNGBytes+1)); e == nil {
		t.Fatal("oversize input accepted")
	}
}
func TestFramePublishAndFeedOnlyValidatedPayload(t *testing.T) {
	frame, e := PackFramePNG(pngFrame(t, false))
	if e != nil {
		t.Fatal(e)
	}
	temp := t.TempDir()
	first := filepath.Join(temp, "one.pdk")
	second := filepath.Join(temp, "two.pdk")
	if e = PublishFrame(first, frame); e != nil {
		t.Fatal(e)
	}
	other := append([]byte(nil), frame...)
	other[20] = 0x54
	binary.BigEndian.PutUint32(other[16:20], crc32.ChecksumIEEE(other[20:]))
	if e = PublishFrame(second, other); e != nil {
		t.Fatal(e)
	}
	if e = PublishFrame(first, []byte("bad")); e == nil {
		t.Fatal("bad publication accepted")
	}
	retained, e := LoadFrame(first)
	if e != nil || !bytes.Equal(retained, frame) {
		t.Fatal("replaced known valid frame", e)
	}
	token := strings.Repeat("a", 32)
	elapsed := time.Duration(0)
	handler, e := NewDeviceFeed([]string{first, second}, 5, token, func() time.Duration { return elapsed })
	if e != nil {
		t.Fatal(e)
	}
	request := func(method, path, auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := request("GET", "/frame", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/frame", "Bearer wrong"); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := request("GET", "/status", ""); w.Code != 401 {
		t.Fatal("unauthenticated status exposed", w.Code)
	}
	if w := request("GET", "/status", "Bearer wrong"); w.Code != 401 || w.Header().Get("WWW-Authenticate") != "Bearer" || strings.Contains(w.Body.String(), token) || strings.Contains(w.Body.String(), first) {
		t.Fatal("invalid bearer exposed status or omitted challenge", w.Code, w.Body.String())
	}
	auth := "Bearer " + token
	if w := request("POST", "/frame", auth); w.Code != 405 {
		t.Fatal(w.Code)
	}
	if w := request("POST", "/status", auth); w.Code != 405 {
		t.Fatal("status accepted non-GET", w.Code)
	}
	for _, path := range []string{"/", "/api/workspace", "/frame?path=other"} {
		if w := request("GET", path, auth); w.Code != 404 {
			t.Fatal(path, w.Code)
		}
	}
	w := request("GET", "/frame", auth)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != FrameContentType || w.Header().Get("Content-Length") != "192020" || !bytes.Equal(w.Body.Bytes(), frame) {
		t.Fatal("feed did not return first exact frame")
	}
	w = request("GET", "/status", auth)
	var status struct {
		Available       bool   `json:"available"`
		FrameNumber     int    `json:"frameNumber"`
		FrameCount      int    `json:"frameCount"`
		IntervalMinutes int    `json:"intervalMinutes"`
		SHA256          string `json:"sha256"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil || w.Code != 200 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Header().Get("Cache-Control") != "no-store" || !status.Available || status.FrameNumber != 1 || status.FrameCount != 2 || status.IntervalMinutes != 5 || status.SHA256 != fmt.Sprintf("%x", sha256.Sum256(frame)) {
		t.Fatalf("unexpected authenticated status: code=%d body=%q err=%v", w.Code, w.Body.String(), err)
	}
	for _, private := range []string{token, first, second} {
		if strings.Contains(w.Body.String(), private) {
			t.Fatal("status disclosed private token or local frame path")
		}
	}
	loopback, err := NewDeviceFeed([]string{first}, 5, "", func() time.Duration { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	loopbackResponse := httptest.NewRecorder()
	loopback.ServeHTTP(loopbackResponse, httptest.NewRequest("GET", "/status", nil))
	if loopbackResponse.Code != http.StatusOK {
		t.Fatal("loopback status should follow the optional-token configuration", loopbackResponse.Code)
	}
	elapsed = 5 * time.Minute
	w = request("GET", "/status", auth)
	if json.Unmarshal(w.Body.Bytes(), &status) != nil || status.FrameNumber != 2 || status.SHA256 != fmt.Sprintf("%x", sha256.Sum256(other)) {
		t.Fatalf("status did not track playlist selection: %q", w.Body.String())
	}
	w = request("GET", "/frame", auth)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), other) {
		t.Fatal("playlist boundary wrong")
	}
	elapsed = 10 * time.Minute
	w = request("GET", "/frame", auth)
	if !bytes.Equal(w.Body.Bytes(), frame) {
		t.Fatal("playlist did not wrap")
	}
	if e = os.WriteFile(first, []byte("torn"), 0600); e != nil {
		t.Fatal(e)
	}
	if w := request("GET", "/frame", auth); w.Code != 503 {
		t.Fatal("invalid published payload leaked", w.Code)
	}
	if w := request("GET", "/status", auth); w.Code != 503 || strings.Contains(w.Body.String(), first) {
		t.Fatal("invalid selected frame was reported ready or path leaked", w.Code, w.Body.String())
	}
}
func TestDeviceAddressAndTokenBounds(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8081", "10.5.0.2:8081", "172.16.2.3:80", "192.168.1.2:65535"} {
		if _, e := ParseDeviceAddress(addr); e != nil {
			t.Fatal(addr, e)
		}
	}
	for _, addr := range []string{"0.0.0.0:8081", ":8081", "8.8.8.8:8081", "localhost:8081", "192.168.1.2:0", "192.168.1.2:65536", "[::1]:8081"} {
		if _, e := ParseDeviceAddress(addr); e == nil {
			t.Fatal("unbounded or public bind accepted", addr)
		}
	}
	if ValidateDeviceToken(strings.Repeat("x", 31)) == nil || ValidateDeviceToken(strings.Repeat("x", 129)) == nil || ValidateDeviceToken(strings.Repeat("a", 32)+" ") == nil {
		t.Fatal("bad token accepted")
	}
	if _, e := SelectFeedFrame([]string{"a"}, 4, 0); e == nil {
		t.Fatal("unsafe playlist interval accepted")
	}
	if _, e := SelectFeedFrame([]string{"a"}, 5, -1); e == nil {
		t.Fatal("negative elapsed accepted")
	}
}

func TestStorageClearFrame(t *testing.T) {
	frame := StorageClearFrame()
	if e := ValidateFrame(frame); e != nil {
		t.Fatal(e)
	}
	for _, packed := range frame[FrameHeaderSize:] {
		if packed != 0x11 {
			t.Fatalf("not all white: %02x", packed)
		}
	}
	if !bytes.Equal(frame, StorageClearFrame()) {
		t.Fatal("clear frame is nondeterministic")
	}
	im := image.NewPaletted(image.Rect(0, 0, CanvasWidth, CanvasHeight), photoPalette)
	for i := range im.Pix {
		im.Pix[i] = 1
	}
	var buf bytes.Buffer
	if e := png.Encode(&buf, im); e != nil {
		t.Fatal(e)
	}
	packed, e := PackFramePNG(buf.Bytes())
	if e != nil || !bytes.Equal(frame, packed) {
		t.Fatal("clear does not match ordinary all-white frame", e)
	}
}

func TestDeviceFilePreflightRejectsNonRegularAndOversized(t *testing.T) {
	dir := t.TempDir()
	frame := filepath.Join(dir, "frame.pdk")
	if e := PublishFrame(frame, StorageClearFrame()); e != nil {
		t.Fatal(e)
	}
	if _, e := LoadFrame(dir); e == nil || !strings.Contains(e.Error(), "regular") {
		t.Fatal("directory accepted", e)
	}
	if _, e := ReadDeviceTokenFile(dir); e == nil || !strings.Contains(e.Error(), "regular") {
		t.Fatal("directory token accepted", e)
	}
	link := filepath.Join(dir, "linked.pdk")
	if e := os.Symlink(frame, link); e == nil {
		if _, e := LoadFrame(link); e == nil {
			t.Fatal("terminal symlink accepted")
		}
		if _, e := ReadDeviceTokenFile(link); e == nil {
			t.Fatal("token symlink accepted")
		}
	}
	large := filepath.Join(dir, "too-large")
	if e := os.WriteFile(large, bytes.Repeat([]byte("x"), FrameWireSize+1), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := LoadFrame(large); e == nil || !strings.Contains(e.Error(), "size limit") {
		t.Fatal("oversized frame accepted", e)
	}
	if _, e := ReadDeviceTokenFile(large); e == nil || !strings.Contains(e.Error(), "size limit") {
		t.Fatal("oversized token accepted", e)
	}
}
