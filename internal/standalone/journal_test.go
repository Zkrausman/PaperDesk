package standalone

import (
	"bytes"
	"errors"
	"math"
	"reflect"
	"testing"
)

const grossFlashBytes = 23986176

func newBank(t *testing.T) *MemoryBank {
	t.Helper()
	m, e := NewMemoryBank(grossFlashBytes, ExistingCacheBytes+FutureDataReserveBytes)
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func mustActivate(t *testing.T, j *Journal, p *Verified) {
	t.Helper()
	if e := j.Activate(p); e != nil {
		t.Fatal(e)
	}
}
func TestJournalActivationRollbackAndExactFreeBudget(t *testing.T) {
	bank := newBank(t)
	j, report := OpenJournal(bank)
	if report.ActiveGeneration != 0 || report.ProvisioningBlocked || report.Slots != ([2]SlotState{SlotMissing, SlotMissing}) {
		t.Fatal(report)
	}
	a, b := fixturePackage(t, 1, 1, 2), fixturePackage(t, 2, 3, 4)
	mustActivate(t, j, a)
	mustActivate(t, j, b)
	if bank.Writes() != 4 || bank.Retires() != 0 || !samePackage(j.Active(), b) {
		t.Fatal("wrong activation")
	}
	j, report = OpenJournal(bank)
	if report.ActiveGeneration != 2 || report.Slots != ([2]SlotState{SlotVerified, SlotVerified}) {
		t.Fatal(report)
	}
	if e := j.Activate(b); !errors.Is(e, ErrGeneration) {
		t.Fatal("replay accepted", e)
	}
	if e := j.Rollback(); e != nil {
		t.Fatal(e)
	}
	if j.Active().Generation() != 3 || bank.Writes() != 6 || bank.Retires() != 1 {
		t.Fatal("rollback did not use new generation")
	}
	got := j.Active().Receipt()
	old := a.Receipt()
	if !reflect.DeepEqual(got.Assets, old.Assets) || !reflect.DeepEqual(j.Active().Slots(), a.Slots()) {
		t.Fatal("rollback changed content")
	}
	j, report = OpenJournal(bank)
	if report.ActiveGeneration != 3 || j.Active().Generation() != 3 {
		t.Fatal("rollback failed reboot", report)
	}
	free, _ := bank.FreeBytes()
	expect := grossFlashBytes - ExistingCacheBytes - FutureDataReserveBytes - len(j.Active().bundle) - len(j.Active().schedule) - len(b.bundle) - len(b.schedule)
	if free != expect {
		t.Fatalf("modeled free bytes %d vs %d", free, expect)
	}
	// One byte too few before staging cannot retire or write even an empty slot.
	want := a.Receipt().RequiredFreeBeforeStage
	for _, delta := range []int{-1, 0} {
		m, e := NewMemoryBank(want+delta, 0)
		if e != nil {
			t.Fatal(e)
		}
		h, _ := OpenJournal(m)
		e = h.Activate(a)
		if delta < 0 {
			if !errors.Is(e, ErrBudget) || m.Writes() != 0 || m.Retires() != 0 {
				t.Fatal("insufficient free space mutated slots", e)
			}
		} else {
			if e != nil || h.Active().Generation() != 1 {
				t.Fatal("exact budget should pass", e)
			}
			remain, _ := m.FreeBytes()
			if remain != FreeReserveBytes {
				t.Fatal("reserve not retained")
			}
		}
	}
}

type faultBank struct {
	*MemoryBank
	failRead          bool
	readSlot          int
	readPart          Part
	failWrite         bool
	writePart         Part
	completeWrite     bool
	failRetire        bool
	afterBundleRead   bool
	afterScheduleRead bool
	staged            bool
}

func (f *faultBank) Read(slot int, part Part) ([]byte, error) {
	if f.failRead && slot == f.readSlot && part == f.readPart {
		return nil, ErrIndeterminate
	}
	if f.staged && slot == 1 && ((f.afterBundleRead && part == BundlePart) || (f.afterScheduleRead && part == SchedulePart)) {
		return nil, ErrIndeterminate
	}
	return f.MemoryBank.Read(slot, part)
}
func (f *faultBank) Retire(slot int) error {
	if f.failRetire {
		return ErrIndeterminate
	}
	return f.MemoryBank.Retire(slot)
}
func (f *faultBank) Write(slot int, part Part, raw []byte) error {
	if f.failWrite && part == f.writePart {
		n := len(raw) / 2
		if f.completeWrite {
			n = len(raw)
		}
		if e := f.MemoryBank.Write(slot, part, raw[:n]); e != nil {
			return e
		}
		return ErrIndeterminate
	}
	e := f.MemoryBank.Write(slot, part, raw)
	if (f.afterBundleRead && part == BundlePart) || (f.afterScheduleRead && part == SchedulePart) {
		f.staged = true
	}
	return e
}
func TestJournalInterruptionPreservesVerifiedActiveAndRebootsOnlyCompletePair(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault func(*MemoryBank) *faultBank
		boot  uint64
	}{
		{"retire failed", func(m *MemoryBank) *faultBank { return &faultBank{MemoryBank: m, failRetire: true} }, 1},
		{"torn bundle", func(m *MemoryBank) *faultBank {
			return &faultBank{MemoryBank: m, failWrite: true, writePart: BundlePart}
		}, 1},
		{"bundle sync failed after full write", func(m *MemoryBank) *faultBank {
			return &faultBank{MemoryBank: m, failWrite: true, writePart: BundlePart, completeWrite: true}
		}, 1},
		{"bundle readback failed", func(m *MemoryBank) *faultBank { return &faultBank{MemoryBank: m, afterBundleRead: true} }, 1},
		{"torn schedule commit", func(m *MemoryBank) *faultBank {
			return &faultBank{MemoryBank: m, failWrite: true, writePart: SchedulePart}
		}, 1},
		{"schedule sync failed after full write", func(m *MemoryBank) *faultBank {
			return &faultBank{MemoryBank: m, failWrite: true, writePart: SchedulePart, completeWrite: true}
		}, 2},
		{"committed schedule readback failed", func(m *MemoryBank) *faultBank { return &faultBank{MemoryBank: m, afterScheduleRead: true} }, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newBank(t)
			a, b := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2)
			j, _ := OpenJournal(m)
			mustActivate(t, j, a)
			oldBundle, _ := m.Read(0, BundlePart)
			oldSchedule, _ := m.Read(0, SchedulePart)
			f := tc.fault(m)
			j, _ = OpenJournal(f)
			if e := j.Activate(b); !errors.Is(e, ErrIndeterminate) || !j.Blocked() || !samePackage(j.Active(), a) {
				t.Fatal("failure incorrectly confirmed a new generation", e)
			}
			if e := j.Activate(b); !errors.Is(e, ErrIndeterminate) {
				t.Fatal("blind retry allowed", e)
			}
			gotBundle, _ := m.Read(0, BundlePart)
			gotSchedule, _ := m.Read(0, SchedulePart)
			if !bytes.Equal(oldBundle, gotBundle) || !bytes.Equal(oldSchedule, gotSchedule) {
				t.Fatal("active slot modified")
			}
			// Forget the injected transport failure (restart checking durable bytes).
			h, report := OpenJournal(m)
			if report.ActiveGeneration != tc.boot || h.Active() == nil || h.Active().Generation() != tc.boot || h.Blocked() {
				t.Fatal("wrong boot recovery", report)
			}
			if tc.boot == 1 {
				mustActivate(t, h, b)
			}
		})
	}
}
func TestJournalUncertainReadCorruptionAndGenerationLimits(t *testing.T) {
	m := newBank(t)
	a, b := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2)
	j, _ := OpenJournal(m)
	mustActivate(t, j, a)
	mustActivate(t, j, b)
	for _, slot := range []int{0, 1} {
		for _, part := range []Part{BundlePart, SchedulePart} {
			f := &faultBank{MemoryBank: m, failRead: true, readSlot: slot, readPart: part}
			x, r := OpenJournal(f)
			if !r.ProvisioningBlocked || x.Active() == nil || x.Active().Generation() != uint64(2-slot) {
				t.Fatal("readable fallback", r)
			}
			writes, retired := m.Writes(), m.Retires()
			if e := x.Activate(fixturePackage(t, 3, 3)); !errors.Is(e, ErrIndeterminate) || m.Writes() != writes || m.Retires() != retired {
				t.Fatal("uncertain slot overwritten", e)
			}
		}
	}
	// Known damaged newer generation falls back to complete old pair.
	m.parts[1][BundlePart][len(m.parts[1][BundlePart])-1] ^= 0x01
	h, r := OpenJournal(m)
	if r.ActiveGeneration != 1 || r.Slots[1] != SlotInvalid || h.Blocked() {
		t.Fatal("corrupt update not rolled back", r)
	}
	mustActivate(t, h, b)
	// Duplicate generation in both slots is not an orderable activation.
	m.parts[0][BundlePart] = b.BundleBytes()
	m.parts[0][SchedulePart] = b.ScheduleBytes()
	h, r = OpenJournal(m)
	if !r.ProvisioningBlocked || h.Active() != nil {
		t.Fatal("ambiguous generation accepted", r)
	}
	// Exhaustion is explicit; no wraparound.
	m = newBank(t)
	h, _ = OpenJournal(m)
	mustActivate(t, h, a)
	mustActivate(t, h, fixturePackage(t, math.MaxUint64, 2))
	if e := h.Rollback(); !errors.Is(e, ErrGeneration) {
		t.Fatal("generation wrapped", e)
	}
}

func TestJournalEqualGenerationDifferentSchedulesBlock(t *testing.T) {
	left := fixturePackage(t, 2, 1, 2)
	right, e := Build(2, fixtureAnchor, []Scene{{fixtureFrame(1), 10}, {fixtureFrame(2), 15}}, fixtureFrame(1))
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(left.BundleBytes(), right.BundleBytes()) || bytes.Equal(left.ScheduleBytes(), right.ScheduleBytes()) {
		t.Fatal("fixtures must share a generation manifest and carry conflicting schedules")
	}
	if _, e := DecodePair(left.BundleBytes(), left.ScheduleBytes()); e != nil {
		t.Fatal("left package is not independently valid", e)
	}
	if _, e := DecodePair(right.BundleBytes(), right.ScheduleBytes()); e != nil {
		t.Fatal("right package is not independently valid", e)
	}

	m := newBank(t)
	m.parts[0][BundlePart] = left.BundleBytes()
	m.parts[0][SchedulePart] = left.ScheduleBytes()
	m.parts[1][BundlePart] = right.BundleBytes()
	m.parts[1][SchedulePart] = right.ScheduleBytes()
	j, report := OpenJournal(m)
	if report.Slots != [2]SlotState{SlotVerified, SlotVerified} || !report.ProvisioningBlocked || j.Active() != nil {
		t.Fatalf("conflicting schedules for the same generation were orderable: %+v", report)
	}
	if m.Writes() != 0 || m.Retires() != 0 {
		t.Fatal("opening an ambiguous schedule pair modified storage")
	}
}

func TestJournalBudgetFailureRetainsBothGenerations(t *testing.T) {
	a, b, c := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2), fixturePackage(t, 3, 3)
	reserve := c.Receipt().RequiredFreeBeforeStage
	m, e := NewMemoryBank(reserve+len(a.bundle)+len(a.schedule), 0)
	if e != nil {
		t.Fatal(e)
	}
	j, _ := OpenJournal(m)
	mustActivate(t, j, a)
	mustActivate(t, j, b)
	oldA, oldB := bytes.Clone(m.parts[0][BundlePart]), bytes.Clone(m.parts[1][BundlePart])
	if e := j.Activate(c); !errors.Is(e, ErrBudget) {
		t.Fatal("insufficient free should fail", e)
	}
	if m.Writes() != 4 || m.Retires() != 0 || !bytes.Equal(oldA, m.parts[0][BundlePart]) || !bytes.Equal(oldB, m.parts[1][BundlePart]) {
		t.Fatal("budget failure consumed rollback")
	}
}

func TestJournalUnsupportedRecordBlocksDowngradeOverwrite(t *testing.T) {
	m := newBank(t)
	a, b := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2)
	j, _ := OpenJournal(m)
	mustActivate(t, j, a)
	mustActivate(t, j, b)
	// An intact but newer format is not proof the other slot is expendable.
	// The older reader may use its verified fallback but must not retire it.
	m.parts[1][BundlePart][5] = 2
	m.parts[1][SchedulePart][5] = 2
	bindSchedule(m.parts[1][BundlePart], m.parts[1][SchedulePart])
	x, r := OpenJournal(m)
	if !r.ProvisioningBlocked || r.Slots[1] != SlotUnsupported || x.Active() == nil || x.Active().Generation() != 1 {
		t.Fatalf("future record did not block older writer: %+v", r)
	}
	writes, retired := m.Writes(), m.Retires()
	if e := x.Activate(fixturePackage(t, 3, 3)); !errors.Is(e, ErrIndeterminate) || m.Writes() != writes || m.Retires() != retired {
		t.Fatal("unsupported record overwritten", e)
	}
}

func TestJournalStaleWriterMustReopenAndUnsupportedOrphanBlocks(t *testing.T) {
	m := newBank(t)
	a, b, c := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2), fixturePackage(t, 3, 3)
	stale, _ := OpenJournal(m)
	mustActivate(t, stale, a)
	current, _ := OpenJournal(m)
	mustActivate(t, current, b)
	if e := stale.Activate(c); !errors.Is(e, ErrIndeterminate) || !stale.Blocked() || m.Writes() != 4 || m.Retires() != 0 {
		t.Fatal("stale writer overwrote a verified generation", e)
	}
	// A recognizable newer-format bundle without its commit record still
	// cannot be erased by this older reader. The other generation is usable.
	m.parts[0][BundlePart][3] = '2'
	m.parts[0][SchedulePart] = nil
	boot, r := OpenJournal(m)
	if !r.ProvisioningBlocked || r.Slots[0] != SlotUnsupported || boot.Active() == nil || boot.Active().Generation() != 2 {
		t.Fatal("unsupported orphan not retained", r)
	}
}
