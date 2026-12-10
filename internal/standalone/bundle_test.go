package standalone

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"testing"
	"time"

	"paperdesk/internal/paperdesk"
)

var fixtureAnchor = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC).Unix()

// Deterministic six-ink PDK1 fixtures. The first two payload bytes encode
// a bounded base-six number; recompute the ordinary PDK1 CRC.
func fixtureFrame(n int) []byte {
	frame := paperdesk.StorageClearFrame()
	for i := 0; i < 2; i++ {
		hi := byte(n % 6)
		n /= 6
		lo := byte(n % 6)
		n /= 6
		frame[paperdesk.FrameHeaderSize+i] = hi<<4 | lo
	}
	binary.BigEndian.PutUint32(frame[16:20], crc32.ChecksumIEEE(frame[paperdesk.FrameHeaderSize:]))
	return frame
}
func fixturePackage(t *testing.T, g uint64, nums ...int) *Verified {
	t.Helper()
	scenes := make([]Scene, 0, len(nums))
	for _, n := range nums {
		scenes = append(scenes, Scene{fixtureFrame(n), 5})
	}
	p, e := Build(g, fixtureAnchor, scenes, fixtureFrame(nums[0]))
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestBundleExactBytesDedupAndImmutableDecode(t *testing.T) {
	a, b := fixtureFrame(1), fixtureFrame(2)
	p, e := Build(7, fixtureAnchor, []Scene{{a, 5}, {b, 30}, {a, 1440}}, b)
	if e != nil {
		t.Fatal(e)
	}
	r := p.Receipt()
	if r.AssetCount != 2 || r.SlotCount != 3 || r.ManifestBytes != 104 || r.FrameBytes != 384040 || r.BundleBytes != 384144 || r.ScheduleBytes != 108 || r.PackageBytes != 384268 {
		t.Fatalf("wrong receipt %#v", r)
	}
	// Independent Python stdlib struct/CRC/SHA-256 construction, as documented
	// in the v1 wire contract, fixes byte order and every serialized field.
	if r.BundleSHA256 != "fe28a2bab7e2c2fbbb19578b33d69fbda6aa1d76af9c9352b285bd46ea67d722" ||
		r.ScheduleSHA256 != "5334d13e5c2eb62b55a34f551e82dc3ab870cf8a77418b6054f4aa19e121f6ff" ||
		r.PackageSHA256 != "584120fac0841940376b05520f084179a79930560db1cc2d42ec769eb2fb6c8c" {
		t.Fatal("v1 golden binary changed")
	}
	if r.RequiredFreeBeforeStage != r.BundleBytes+r.ScheduleBytes+FreeReserveBytes || r.TwoEqualGenerationsWithReserves != 2*(r.BundleBytes+r.ScheduleBytes)+ExistingCacheBytes+FutureDataReserveBytes+FreeReserveBytes {
		t.Fatal("wrong modeled budget")
	}
	if got := p.Slots(); got[0] != (Slot{0, 5}) || got[1] != (Slot{1, 30}) || got[2] != (Slot{0, 1440}) || p.FallbackIndex() != 1 {
		t.Fatal("order/dedupe")
	}
	raw := p.PackageBytes()
	p2, e := DecodePackage(raw)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(raw, p2.PackageBytes()) || p2.Receipt().PackageSHA256 != r.PackageSHA256 {
		t.Fatal("round trip is not deterministic")
	}
	a[20] ^= 0x10
	raw[20] ^= 0x01
	f, _ := p2.Frame(0)
	f[20] ^= 0x10
	slots := p2.Slots()
	slots[0].AssetIndex = 1
	if p2.Receipt().PackageSHA256 != r.PackageSHA256 || p.Receipt().PackageSHA256 != r.PackageSHA256 {
		t.Fatal("public bytes mutated verified package")
	}
	if _, e = p2.Frame(-1); e == nil {
		t.Fatal("invalid frame index")
	}
}
func TestBundleTwentyFramesAndBounds(t *testing.T) {
	var scenes []Scene
	for i := 0; i < 20; i++ {
		scenes = append(scenes, Scene{fixtureFrame(i), 5})
	}
	p, e := Build(1, fixtureAnchor, scenes, fixtureFrame(0))
	if e != nil {
		t.Fatal(e)
	}
	r := p.Receipt()
	if r.AssetCount != 20 || r.FrameBytes != 3840400 || r.ManifestBytes != 752 || r.BundleBytes != 3841152 || r.ScheduleBytes != 176 || r.PackageBytes != 3841344 || r.BundleBytes > MaxBundleBytes {
		t.Fatalf("wrong maximum receipt %#v", r)
	}
	if _, e = Build(1, fixtureAnchor, scenes, fixtureFrame(20)); !errors.Is(e, ErrBudget) {
		t.Fatal("fallback must count toward distinct asset limit", e)
	}
	scenes = append(scenes, Scene{fixtureFrame(20), 5})
	if _, e = Build(1, fixtureAnchor, scenes, fixtureFrame(0)); !errors.Is(e, ErrBudget) {
		t.Fatal("21 frames accepted", e)
	}
	repeated := make([]Scene, MaxSlots)
	for i := range repeated {
		repeated[i] = Scene{fixtureFrame(0), 5}
	}
	if _, e = Build(1, fixtureAnchor, repeated, fixtureFrame(0)); e != nil {
		t.Fatal(e)
	}
	if _, e = Build(1, fixtureAnchor, append(repeated, repeated[0]), fixtureFrame(0)); e == nil {
		t.Fatal("too many slots accepted")
	}
	for _, n := range []int{-1, 0, 4, 1441} {
		if _, e = Build(1, fixtureAnchor, []Scene{{fixtureFrame(0), n}}, fixtureFrame(0)); e == nil {
			t.Fatalf("dwell %d accepted", n)
		}
	}
	for _, anchor := range []int64{minUTC - 1, maxUTC} {
		if _, e = Build(1, anchor, []Scene{{fixtureFrame(0), 5}}, fixtureFrame(0)); e == nil {
			t.Fatal("bad anchor accepted")
		}
	}
	if _, e = Build(0, fixtureAnchor, []Scene{{fixtureFrame(0), 5}}, fixtureFrame(0)); e == nil {
		t.Fatal("zero generation accepted")
	}
}
func bindSchedule(bundle, schedule []byte) {
	b := sha256.Sum256(bundle)
	copy(schedule[16:48], b[:])
	checksumSchedule(schedule)
}
func checksumSchedule(s []byte) {
	sum := sha256.Sum256(s[:len(s)-ScheduleDigestBytes])
	copy(s[len(s)-ScheduleDigestBytes:], sum[:])
}
func TestBundleRejectsOrdinaryMalformedRecords(t *testing.T) {
	p := fixturePackage(t, 1, 1, 2)
	q := fixturePackage(t, 2, 1, 2)
	if _, e := DecodePair(p.BundleBytes(), q.ScheduleBytes()); e == nil {
		t.Fatal("mismatched generation accepted")
	}
	for _, tc := range []struct {
		name string
		edit func([]byte, []byte)
	}{
		{"future bundle version", func(b, s []byte) { b[5] = 2; bindSchedule(b, s) }},
		{"wrong panel profile", func(b, s []byte) { b[7] = 2; bindSchedule(b, s) }},
		{"wrong dimensions", func(b, s []byte) { b[9] ^= 1; bindSchedule(b, s) }},
		{"wrong palette", func(b, s []byte) { b[12] = 7; bindSchedule(b, s) }},
		{"wrong asset length", func(b, s []byte) { b[67] ^= 1; bindSchedule(b, s) }},
		{"wrong manifest digest", func(b, s []byte) { b[32] ^= 1; bindSchedule(b, s) }},
		{"corrupt frame CRC with valid outer hashes", func(b, s []byte) {
			manifest := BundleHeaderBytes + 2*AssetEntryBytes
			f := b[manifest : manifest+paperdesk.FrameWireSize]
			f[20] ^= 1
			sum := sha256.Sum256(f)
			copy(b[32:64], sum[:])
			bindSchedule(b, s)
		}},
		{"invalid ink with valid frame CRC and outer hashes", func(b, s []byte) {
			manifest := BundleHeaderBytes + 2*AssetEntryBytes
			f := b[manifest : manifest+paperdesk.FrameWireSize]
			f[20] = 0x66
			binary.BigEndian.PutUint32(f[16:], crc32.ChecksumIEEE(f[20:]))
			sum := sha256.Sum256(f)
			copy(b[32:64], sum[:])
			bindSchedule(b, s)
		}},
		{"future schedule version", func(b, s []byte) { s[5] = 2; checksumSchedule(s) }},
		{"invalid fallback index", func(b, s []byte) { s[59] = 2; checksumSchedule(s) }},
		{"invalid slot reference", func(b, s []byte) { s[65] = 2; checksumSchedule(s) }},
		{"invalid dwell", func(b, s []byte) { s[67] = 4; checksumSchedule(s) }},
		{"schedule corruption", func(b, s []byte) { s[len(s)-1] ^= 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, s := p.BundleBytes(), p.ScheduleBytes()
			tc.edit(b, s)
			if _, e := DecodePair(b, s); e == nil {
				t.Fatal("invalid pair accepted")
			}
		})
	}
	b, s := p.BundleBytes(), p.ScheduleBytes()
	for _, bad := range [][]byte{nil, b[:1], b[:len(b)-1], append(bytes.Clone(b), 0)} {
		if _, e := DecodePair(bad, s); e == nil {
			t.Fatal("wrong bundle length accepted")
		}
	}
	for _, bad := range [][]byte{nil, s[:1], s[:len(s)-1], append(bytes.Clone(s), 0)} {
		if _, e := DecodePair(b, bad); e == nil {
			t.Fatal("wrong schedule length accepted")
		}
	}
	raw := p.PackageBytes()
	for _, bad := range [][]byte{raw[:15], raw[:len(raw)-1], append(bytes.Clone(raw), 0)} {
		if _, e := DecodePackage(bad); e == nil {
			t.Fatal("wrong transport length accepted")
		}
	}
	if _, e := DecodePackage(make([]byte, MaxPackageBytes+1)); !errors.Is(e, ErrBudget) {
		t.Fatal("oversized envelope accepted")
	}
}
