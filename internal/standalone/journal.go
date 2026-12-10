package standalone

import (
	"bytes"
	"errors"
	"fmt"
	"math"
)

var (
	ErrMissing       = errors.New("standalone slot part absent")
	ErrIndeterminate = errors.New("standalone storage state indeterminate; reopen before provisioning")
	ErrGeneration    = errors.New("standalone generation must increase")
	ErrNoRollback    = errors.New("no verified previous generation")
)

type Part uint8

const (
	BundlePart Part = iota
	SchedulePart
)

// Backend abstracts the two bounded durable generations. A successful Write
// denotes checked sync/close; a failure may leave any incomplete record or
// even a fully written record. Read must distinguish certain absence from I/O
// uncertainty. Implementations must not write anywhere except the named slot.
// This slice supplies a deterministic in-memory durable-state model only.
type Backend interface {
	Read(slot int, part Part) ([]byte, error)
	FreeBytes() (int, error)
	Retire(slot int) error
	Write(slot int, part Part, raw []byte) error
}

type SlotState string

const (
	SlotMissing       SlotState = "missing"
	SlotInvalid       SlotState = "invalid"
	SlotVerified      SlotState = "verified"
	SlotIndeterminate SlotState = "indeterminate"
	SlotUnsupported   SlotState = "unsupported"
)

type slotView struct {
	state SlotState
	pkg   *Verified
}
type scanResult struct {
	slots   [2]slotView
	active  int
	blocked bool
}

func readSlot(b Backend, slot int) slotView {
	bundle, be := b.Read(slot, BundlePart)
	schedule, se := b.Read(slot, SchedulePart)
	if be != nil && !errors.Is(be, ErrMissing) || se != nil && !errors.Is(se, ErrMissing) {
		return slotView{state: SlotIndeterminate}
	}
	if unsupportedHeader(bundle, "PDB1") || unsupportedHeader(schedule, "PDS1") {
		return slotView{state: SlotUnsupported}
	}
	if errors.Is(be, ErrMissing) && errors.Is(se, ErrMissing) {
		return slotView{state: SlotMissing}
	}
	if be != nil || se != nil {
		return slotView{state: SlotInvalid}
	}
	p, e := DecodePair(bundle, schedule)
	if e != nil {
		return slotView{state: SlotInvalid}
	}
	return slotView{state: SlotVerified, pkg: p}
}
func scan(b Backend) scanResult {
	r := scanResult{active: -1}
	for i := 0; i < 2; i++ {
		v := readSlot(b, i)
		r.slots[i] = v
		if v.state == SlotIndeterminate || v.state == SlotUnsupported {
			r.blocked = true
		}
		if v.state == SlotVerified {
			if r.active < 0 || v.pkg.generation > r.slots[r.active].pkg.generation {
				r.active = i
			}
		}
	}
	// A generation uniquely selects one manifest/config pair. Conflicting
	// equal generations are not safely orderable (even if contents match).
	if r.slots[0].state == SlotVerified && r.slots[1].state == SlotVerified && r.slots[0].pkg.generation == r.slots[1].pkg.generation {
		r.blocked = true
		r.active = -1
	}
	return r
}

type BootReport struct {
	Slots               [2]SlotState `json:"slots"`
	ActiveGeneration    uint64       `json:"activeGeneration"`
	ProvisioningBlocked bool         `json:"provisioningBlocked"`
}

type Journal struct {
	b       Backend
	active  *Verified
	slot    int
	blocked bool
}

func OpenJournal(b Backend) (*Journal, BootReport) {
	j := &Journal{b: b, slot: -1}
	if b == nil {
		j.blocked = true
		return j, BootReport{Slots: [2]SlotState{SlotIndeterminate, SlotIndeterminate}, ProvisioningBlocked: true}
	}
	result := scan(b)
	j.slot = result.active
	j.blocked = result.blocked
	if result.active >= 0 {
		j.active = result.slots[result.active].pkg
	}
	report := BootReport{Slots: [2]SlotState{result.slots[0].state, result.slots[1].state}, ProvisioningBlocked: j.blocked}
	if j.active != nil {
		report.ActiveGeneration = j.active.generation
	}
	return j, report
}
func (j *Journal) Active() *Verified { return j.active }
func (j *Journal) Blocked() bool     { return j.blocked }

func samePackage(a, b *Verified) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.generation == b.generation && bytes.Equal(a.bundle, b.bundle) && bytes.Equal(a.schedule, b.schedule)
}
func (j *Journal) currentScan() (scanResult, error) {
	if j.blocked {
		return scanResult{}, ErrIndeterminate
	}
	r := scan(j.b)
	var current *Verified
	if r.active >= 0 {
		current = r.slots[r.active].pkg
	}
	if r.blocked || r.active != j.slot || !samePackage(current, j.active) {
		j.blocked = true
		return r, ErrIndeterminate
	}
	return r, nil
}

// Activate never alters the currently verified generation. It first validates
// the supplied pair and simulated free-space budget, retires only the known
// inactive slot, writes/read-verifies the bundle, then writes the schedule
// commit record last. Failed writes latch a rescan requirement; a successful
// read after an explicitly failed sync does not promote the candidate now.
// On a new boot the highest fully verified pair wins, never a partial pair.
func (j *Journal) Activate(p *Verified) error {
	if p == nil {
		return ErrInvalid
	}
	verified, e := DecodePair(p.bundle, p.schedule)
	if e != nil {
		return e
	}
	if _, e = j.currentScan(); e != nil {
		return e
	}
	if j.active != nil && verified.generation <= j.active.generation {
		return ErrGeneration
	}
	free, e := j.b.FreeBytes()
	if e != nil {
		j.blocked = true
		return ErrIndeterminate
	}
	// Reserve based on free bytes *before* retiring inactive data. Do not
	// assume reclaim, compression, existing occupied bytes or gross capacity.
	if free < len(verified.bundle)+len(verified.schedule)+FreeReserveBytes {
		return ErrBudget
	}
	target := 0
	if j.slot == 0 {
		target = 1
	}
	// Any failed operation from here leaves the verified active slot intact;
	// require an explicit new boot/scan before another write.
	fail := func(stage string) error { j.blocked = true; return fmt.Errorf("%w: %s", ErrIndeterminate, stage) }
	if e = j.b.Retire(target); e != nil {
		return fail("retire inactive")
	}
	if e = j.b.Write(target, BundlePart, verified.bundle); e != nil {
		return fail("bundle sync")
	}
	staged, e := j.b.Read(target, BundlePart)
	if e != nil || !bytes.Equal(staged, verified.bundle) {
		return fail("bundle readback")
	}
	if _, e = DecodePair(staged, verified.schedule); e != nil {
		return fail("bundle validation")
	}
	if e = j.b.Write(target, SchedulePart, verified.schedule); e != nil {
		return fail("schedule commit sync")
	}
	readback := readSlot(j.b, target)
	if readback.state != SlotVerified || !samePackage(readback.pkg, verified) {
		return fail("schedule readback")
	}
	j.slot = target
	j.active = readback.pkg
	return nil
}

// Rollback is an explicit new generation containing the verified previous
// schedule/assets. It never rewinds the sequence counter or overwrites the
// current slot. A failed rollback leaves current active or requires reopen
// when the result is uncertain, just like a normal activation.
func (j *Journal) Rollback() error {
	r, e := j.currentScan()
	if e != nil {
		return e
	}
	if j.slot < 0 || j.active == nil || r.slots[1-j.slot].state != SlotVerified {
		return ErrNoRollback
	}
	if j.active.generation == math.MaxUint64 {
		return ErrGeneration
	}
	p := r.slots[1-j.slot].pkg
	scenes := make([]Scene, 0, len(p.slots))
	for _, s := range p.slots {
		scenes = append(scenes, Scene{p.assets[s.AssetIndex].frame, s.DwellMinutes})
	}
	next, e := Build(j.active.generation+1, p.anchor, scenes, p.assets[p.fallback].frame)
	if e != nil {
		return e
	}
	return j.Activate(next)
}

// MemoryBank models two durable slots, measured free bytes and the number of
// write/retire operations. Reopening a Journal retains these exact bytes.
// It is single-threaded and intended solely for simulation and fixture tests.
type MemoryBank struct {
	capacity, occupied      int
	parts                   [2][2][]byte
	writeCount, retireCount int
}

func NewMemoryBank(capacity, occupied int) (*MemoryBank, error) {
	if capacity < 0 || occupied < 0 || occupied > capacity {
		return nil, ErrBudget
	}
	return &MemoryBank{capacity: capacity, occupied: occupied}, nil
}
func (m *MemoryBank) valid(slot int, part Part) bool {
	return slot >= 0 && slot < 2 && (part == BundlePart || part == SchedulePart)
}
func (m *MemoryBank) Read(slot int, part Part) ([]byte, error) {
	if !m.valid(slot, part) {
		return nil, ErrIndeterminate
	}
	p := m.parts[slot][part]
	if p == nil {
		return nil, ErrMissing
	}
	return bytes.Clone(p), nil
}
func (m *MemoryBank) FreeBytes() (int, error) {
	left := m.capacity - m.occupied
	for _, s := range m.parts {
		for _, p := range s {
			left -= len(p)
		}
	}
	if left < 0 {
		return 0, ErrBudget
	}
	return left, nil
}
func (m *MemoryBank) Retire(slot int) error {
	if slot < 0 || slot >= 2 {
		return ErrIndeterminate
	}
	if m.parts[slot][0] != nil || m.parts[slot][1] != nil {
		m.retireCount++
	}
	m.parts[slot] = [2][]byte{}
	return nil
}
func (m *MemoryBank) Write(slot int, part Part, raw []byte) error {
	if !m.valid(slot, part) {
		return ErrIndeterminate
	}
	max := MaxBundleBytes
	if part == SchedulePart {
		max = MaxScheduleBytes
	}
	if len(raw) == 0 || len(raw) > max {
		return ErrBudget
	}
	remaining, e := m.FreeBytes()
	if e != nil {
		return e
	}
	if len(raw) > remaining+len(m.parts[slot][part]) {
		return ErrBudget
	}
	m.parts[slot][part] = bytes.Clone(raw)
	m.writeCount++
	return nil
}
func (m *MemoryBank) Writes() int  { return m.writeCount }
func (m *MemoryBank) Retires() int { return m.retireCount }
