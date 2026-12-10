// Package standalone implements the host-only first E1002 autonomous cycle
// slice. It has no network, device I/O or credentials and does not replace
// the existing firmware/feed.
package standalone

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"paperdesk/internal/paperdesk"
)

const (
	Version                = 1
	E1002Profile           = 1
	MaxAssets              = 20
	MaxSlots               = 32
	MaxBundleBytes         = 4 << 20
	MaxScheduleBytes       = 16 << 10
	BundleHeaderBytes      = 32
	AssetEntryBytes        = 36
	ScheduleHeaderBytes    = 64
	ScheduleSlotBytes      = 4
	ScheduleDigestBytes    = sha256.Size
	PackageHeaderBytes     = 16
	MaxPackageBytes        = PackageHeaderBytes + MaxBundleBytes + MaxScheduleBytes
	FreeReserveBytes       = 4 << 20
	ExistingCacheBytes     = 2 * (paperdesk.FrameWireSize + 20)
	FutureDataReserveBytes = 1 << 20
)

var (
	ErrInvalid     = errors.New("invalid standalone E1002 package")
	ErrUnsupported = errors.New("unsupported standalone package format or device profile")
	ErrBudget      = errors.New("standalone storage budget exceeded")
	// The initial repeating UTC schedule has no civil-time/DST claim.
	minUTC = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	maxUTC = time.Date(2101, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
)

type Scene struct {
	Frame        []byte
	DwellMinutes int
}

type Slot struct {
	AssetIndex   int
	DwellMinutes int
}

type Asset struct {
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

// Receipt exposes sizes, counts, digests and format version only. It carries
// no frames, paths, scene labels, timestamps, coordinates or credentials.
type Receipt struct {
	Version                         int     `json:"version"`
	Generation                      uint64  `json:"generation"`
	AssetCount                      int     `json:"assetCount"`
	SlotCount                       int     `json:"slotCount"`
	ManifestBytes                   int     `json:"manifestBytes"`
	FrameBytes                      int     `json:"frameBytes"`
	BundleBytes                     int     `json:"bundleBytes"`
	ScheduleBytes                   int     `json:"scheduleBytes"`
	PackageBytes                    int     `json:"packageBytes"`
	RequiredFreeBeforeStage         int     `json:"requiredFreeBeforeStage"`
	TwoEqualGenerationsWithReserves int     `json:"twoEqualGenerationsWithReserves"`
	BundleSHA256                    string  `json:"bundleSHA256"`
	ScheduleSHA256                  string  `json:"scheduleSHA256"`
	PackageSHA256                   string  `json:"packageSHA256"`
	Assets                          []Asset `json:"assets"`
}

type asset struct {
	digest [sha256.Size]byte
	frame  []byte
}

// Verified has no publicly mutable frame or config fields. Instances are
// constructed only after complete digest, reference and PDK1 validation.
type Verified struct {
	generation       uint64
	anchor           int64
	fallback         int
	slots            []Slot
	assets           []asset
	bundle, schedule []byte
}

func (p *Verified) Generation() uint64 { return p.generation }
func (p *Verified) AnchorUTC() int64   { return p.anchor }
func (p *Verified) Slots() []Slot      { return append([]Slot(nil), p.slots...) }
func (p *Verified) FallbackIndex() int { return p.fallback }
func (p *Verified) Frame(index int) ([]byte, error) {
	if index < 0 || index >= len(p.assets) {
		return nil, ErrInvalid
	}
	return bytes.Clone(p.assets[index].frame), nil
}
func (p *Verified) Digest(index int) (string, error) {
	if index < 0 || index >= len(p.assets) {
		return "", ErrInvalid
	}
	return hex.EncodeToString(p.assets[index].digest[:]), nil
}
func (p *Verified) BundleBytes() []byte   { return bytes.Clone(p.bundle) }
func (p *Verified) ScheduleBytes() []byte { return bytes.Clone(p.schedule) }

func validUTC(s int64) bool         { return s >= minUTC && s < maxUTC }
func validDwell(n int) bool         { return n >= 5 && n <= 1440 }
func validGeneration(n uint64) bool { return n > 0 }

func Build(generation uint64, anchor int64, scenes []Scene, fallback []byte) (*Verified, error) {
	if !validGeneration(generation) || !validUTC(anchor) || len(scenes) < 1 || len(scenes) > MaxSlots {
		return nil, ErrInvalid
	}
	var assets []asset
	var slots []Slot
	indices := make(map[[sha256.Size]byte]int)
	add := func(frame []byte) (int, error) {
		if e := paperdesk.ValidateFrame(frame); e != nil {
			return 0, fmt.Errorf("%w: invalid PDK1 frame", ErrInvalid)
		}
		sum := sha256.Sum256(frame)
		if i, ok := indices[sum]; ok {
			if !bytes.Equal(assets[i].frame, frame) {
				return 0, ErrInvalid
			}
			return i, nil
		}
		if len(assets) >= MaxAssets {
			return 0, ErrBudget
		}
		i := len(assets)
		indices[sum] = i
		assets = append(assets, asset{sum, bytes.Clone(frame)})
		return i, nil
	}
	for _, s := range scenes {
		if !validDwell(s.DwellMinutes) {
			return nil, ErrInvalid
		}
		i, e := add(s.Frame)
		if e != nil {
			return nil, e
		}
		slots = append(slots, Slot{i, s.DwellMinutes})
	}
	f, e := add(fallback)
	if e != nil {
		return nil, e
	}
	bundle := encodeBundle(generation, assets)
	schedule := encodeSchedule(generation, anchor, f, slots, sha256.Sum256(bundle))
	return DecodePair(bundle, schedule)
}

func encodeBundle(g uint64, assets []asset) []byte {
	manifest := BundleHeaderBytes + len(assets)*AssetEntryBytes
	b := make([]byte, manifest+len(assets)*paperdesk.FrameWireSize)
	copy(b, "PDB1")
	binary.BigEndian.PutUint16(b[4:], Version)
	binary.BigEndian.PutUint16(b[6:], E1002Profile)
	binary.BigEndian.PutUint16(b[8:], paperdesk.CanvasWidth)
	binary.BigEndian.PutUint16(b[10:], paperdesk.CanvasHeight)
	b[12] = 6
	b[13] = 1 // palette size, PDK1 encoding
	binary.BigEndian.PutUint16(b[14:], uint16(len(assets)))
	binary.BigEndian.PutUint64(b[16:], g)
	binary.BigEndian.PutUint32(b[24:], uint32(len(b)))
	binary.BigEndian.PutUint32(b[28:], uint32(manifest))
	for i, a := range assets {
		entry := BundleHeaderBytes + i*AssetEntryBytes
		copy(b[entry:entry+sha256.Size], a.digest[:])
		binary.BigEndian.PutUint32(b[entry+sha256.Size:], paperdesk.FrameWireSize)
		copy(b[manifest+i*paperdesk.FrameWireSize:], a.frame)
	}
	return b
}

func encodeSchedule(g uint64, anchor int64, fallback int, slots []Slot, bundleSHA [sha256.Size]byte) []byte {
	s := make([]byte, ScheduleHeaderBytes+len(slots)*ScheduleSlotBytes+ScheduleDigestBytes)
	copy(s, "PDS1")
	binary.BigEndian.PutUint16(s[4:], Version)
	binary.BigEndian.PutUint16(s[6:], E1002Profile)
	binary.BigEndian.PutUint64(s[8:], g)
	copy(s[16:48], bundleSHA[:])
	binary.BigEndian.PutUint64(s[48:], uint64(anchor))
	binary.BigEndian.PutUint16(s[56:], uint16(len(slots)))
	binary.BigEndian.PutUint16(s[58:], uint16(fallback))
	binary.BigEndian.PutUint32(s[60:], uint32(len(s)))
	for i, slot := range slots {
		at := ScheduleHeaderBytes + i*ScheduleSlotBytes
		binary.BigEndian.PutUint16(s[at:], uint16(slot.AssetIndex))
		binary.BigEndian.PutUint16(s[at+2:], uint16(slot.DwellMinutes))
	}
	sum := sha256.Sum256(s[:len(s)-ScheduleDigestBytes])
	copy(s[len(s)-ScheduleDigestBytes:], sum[:])
	return s
}

// A recognizable record from a different version/profile cannot be safely
// retired by an older reader, even if its companion part is missing.
func unsupportedHeader(raw []byte, magic string) bool {
	return len(raw) >= 8 && string(raw[:3]) == magic[:3] &&
		(string(raw[:4]) != magic || binary.BigEndian.Uint16(raw[4:]) != Version || binary.BigEndian.Uint16(raw[6:]) != E1002Profile)
}

// DecodePair independently validates each bounded part, then their binding.
// It rejects unknown schema/profile, trailing data, duplicate assets, invalid
// PDK1 CRC/indices, schedule references and mismatched generation/digest.
func DecodePair(bundle, schedule []byte) (*Verified, error) {
	if unsupportedHeader(bundle, "PDB1") || unsupportedHeader(schedule, "PDS1") {
		return nil, ErrUnsupported
	}
	if len(bundle) > MaxBundleBytes || len(schedule) > MaxScheduleBytes {
		return nil, ErrBudget
	}
	if len(bundle) < BundleHeaderBytes || len(schedule) < ScheduleHeaderBytes+ScheduleDigestBytes {
		return nil, ErrInvalid
	}
	if string(bundle[:4]) != "PDB1" || binary.BigEndian.Uint16(bundle[4:]) != Version || binary.BigEndian.Uint16(bundle[6:]) != E1002Profile ||
		binary.BigEndian.Uint16(bundle[8:]) != paperdesk.CanvasWidth || binary.BigEndian.Uint16(bundle[10:]) != paperdesk.CanvasHeight || bundle[12] != 6 || bundle[13] != 1 {
		return nil, ErrInvalid
	}
	n := int(binary.BigEndian.Uint16(bundle[14:]))
	g := binary.BigEndian.Uint64(bundle[16:])
	if n < 1 || n > MaxAssets || !validGeneration(g) {
		return nil, ErrInvalid
	}
	manifest := BundleHeaderBytes + n*AssetEntryBytes
	if binary.BigEndian.Uint32(bundle[24:]) != uint32(len(bundle)) || binary.BigEndian.Uint32(bundle[28:]) != uint32(manifest) || len(bundle) != manifest+n*paperdesk.FrameWireSize {
		return nil, ErrInvalid
	}
	if string(schedule[:4]) != "PDS1" || binary.BigEndian.Uint16(schedule[4:]) != Version || binary.BigEndian.Uint16(schedule[6:]) != E1002Profile || binary.BigEndian.Uint64(schedule[8:]) != g {
		return nil, ErrInvalid
	}
	bundleSHA := sha256.Sum256(bundle)
	if !bytes.Equal(bundleSHA[:], schedule[16:48]) {
		return nil, ErrInvalid
	}
	anchor := int64(binary.BigEndian.Uint64(schedule[48:]))
	count := int(binary.BigEndian.Uint16(schedule[56:]))
	fallback := int(binary.BigEndian.Uint16(schedule[58:]))
	if !validUTC(anchor) || count < 1 || count > MaxSlots || fallback >= n || binary.BigEndian.Uint32(schedule[60:]) != uint32(len(schedule)) || len(schedule) != ScheduleHeaderBytes+count*ScheduleSlotBytes+ScheduleDigestBytes {
		return nil, ErrInvalid
	}
	scheduleSHA := sha256.Sum256(schedule[:len(schedule)-ScheduleDigestBytes])
	if !bytes.Equal(scheduleSHA[:], schedule[len(schedule)-ScheduleDigestBytes:]) {
		return nil, ErrInvalid
	}
	var slots []Slot
	for i := 0; i < count; i++ {
		at := ScheduleHeaderBytes + i*ScheduleSlotBytes
		index, dwell := int(binary.BigEndian.Uint16(schedule[at:])), int(binary.BigEndian.Uint16(schedule[at+2:]))
		if index >= n || !validDwell(dwell) {
			return nil, ErrInvalid
		}
		slots = append(slots, Slot{index, dwell})
	}
	// Retain a single owned bundle buffer; asset slices alias immutable storage.
	b := bytes.Clone(bundle)
	s := bytes.Clone(schedule)
	p := &Verified{generation: g, anchor: anchor, fallback: fallback, slots: slots, bundle: b, schedule: s}
	seen := map[[sha256.Size]byte]bool{}
	for i := 0; i < n; i++ {
		at := BundleHeaderBytes + i*AssetEntryBytes
		if binary.BigEndian.Uint32(b[at+sha256.Size:]) != paperdesk.FrameWireSize {
			return nil, ErrInvalid
		}
		frame := b[manifest+i*paperdesk.FrameWireSize : manifest+(i+1)*paperdesk.FrameWireSize]
		sum := sha256.Sum256(frame)
		if seen[sum] || !bytes.Equal(sum[:], b[at:at+sha256.Size]) || paperdesk.ValidateFrame(frame) != nil {
			return nil, ErrInvalid
		}
		seen[sum] = true
		p.assets = append(p.assets, asset{sum, frame})
	}
	return p, nil
}

// PackageBytes creates a bounded host transport envelope. On-device
// activation stores its two inner parts separately, not this outer envelope.
func (p *Verified) PackageBytes() []byte {
	out := make([]byte, PackageHeaderBytes+len(p.bundle)+len(p.schedule))
	copy(out, "PDP1")
	binary.BigEndian.PutUint32(out[4:], uint32(len(p.bundle)))
	binary.BigEndian.PutUint32(out[8:], uint32(len(p.schedule)))
	binary.BigEndian.PutUint32(out[12:], uint32(len(out)))
	copy(out[PackageHeaderBytes:], p.bundle)
	copy(out[PackageHeaderBytes+len(p.bundle):], p.schedule)
	return out
}
func DecodePackage(raw []byte) (*Verified, error) {
	if len(raw) > MaxPackageBytes {
		return nil, ErrBudget
	}
	if len(raw) < PackageHeaderBytes || string(raw[:4]) != "PDP1" {
		return nil, ErrInvalid
	}
	b, s := uint64(binary.BigEndian.Uint32(raw[4:])), uint64(binary.BigEndian.Uint32(raw[8:]))
	if b > MaxBundleBytes || s > MaxScheduleBytes {
		return nil, ErrBudget
	}
	if uint64(len(raw)) != PackageHeaderBytes+b+s || binary.BigEndian.Uint32(raw[12:]) != uint32(len(raw)) {
		return nil, ErrInvalid
	}
	return DecodePair(raw[PackageHeaderBytes:PackageHeaderBytes+int(b)], raw[PackageHeaderBytes+int(b):])
}
func (p *Verified) Receipt() Receipt {
	r := Receipt{Version: Version, Generation: p.generation, AssetCount: len(p.assets), SlotCount: len(p.slots),
		ManifestBytes: BundleHeaderBytes + len(p.assets)*AssetEntryBytes, FrameBytes: len(p.assets) * paperdesk.FrameWireSize,
		BundleBytes: len(p.bundle), ScheduleBytes: len(p.schedule), PackageBytes: PackageHeaderBytes + len(p.bundle) + len(p.schedule)}
	r.RequiredFreeBeforeStage = r.BundleBytes + r.ScheduleBytes + FreeReserveBytes
	r.TwoEqualGenerationsWithReserves = 2*(r.BundleBytes+r.ScheduleBytes) + ExistingCacheBytes + FutureDataReserveBytes + FreeReserveBytes
	r.BundleSHA256 = fmt.Sprintf("%x", sha256.Sum256(p.bundle))
	r.ScheduleSHA256 = fmt.Sprintf("%x", sha256.Sum256(p.schedule))
	r.PackageSHA256 = fmt.Sprintf("%x", sha256.Sum256(p.PackageBytes()))
	for _, a := range p.assets {
		r.Assets = append(r.Assets, Asset{hex.EncodeToString(a.digest[:]), len(a.frame)})
	}
	return r
}
