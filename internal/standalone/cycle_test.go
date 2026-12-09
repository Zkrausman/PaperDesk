package standalone

import (
	"errors"
	"testing"
)

func trusted(delta int64) Clock { return Clock{UTC: fixtureAnchor + delta, Trusted: true} }
func tick(t *testing.T, s *Simulator, now uint64, clock Clock, want Action) Decision {
	t.Helper()
	d, e := s.Tick(now, clock)
	if e != nil || d.Action != want {
		t.Fatalf("at %d want %s got %+v err=%v", now, want, d, e)
	}
	return d
}
func complete(t *testing.T, s *Simulator, now uint64) {
	t.Helper()
	if e := s.Complete(now, true); e != nil {
		t.Fatal(e)
	}
}
func assetDigest(t *testing.T, p *Verified, index int) string {
	t.Helper()
	d, e := p.Digest(index)
	if e != nil {
		t.Fatal(e)
	}
	return d
}

func TestUTCSelectionExactDwellBoundariesAndFallback(t *testing.T) {
	p, e := Build(1, fixtureAnchor, []Scene{{fixtureFrame(1), 5}, {fixtureFrame(2), 10}}, fixtureFrame(3))
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		clock Clock
		want  int
	}{
		{trusted(-1), 2}, {trusted(0), 0}, {trusted(299), 0}, {trusted(300), 1}, {trusted(899), 1}, {trusted(900), 0}, {trusted(900*10000 + 300), 1},
		{Clock{UTC: fixtureAnchor, Trusted: false}, 2}, {Clock{UTC: maxUTC, Trusted: true}, 2}, {Clock{UTC: -1, Trusted: true}, 2},
	} {
		if s := p.Select(tc.clock); s.Index != tc.want {
			t.Fatalf("UTC selection %+v got %+v want %d", tc.clock, s, tc.want)
		}
	}
}

func TestStandaloneOfflineRepeatingCycleAndReboot(t *testing.T) {
	m := newBank(t)
	s, e := NewSimulator(m, 0)
	if e != nil {
		t.Fatal(e)
	}
	p, e := Build(1, fixtureAnchor, []Scene{{fixtureFrame(1), 5}, {fixtureFrame(2), 5}, {fixtureFrame(3), 5}}, fixtureFrame(4))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Provision(p); e != nil {
		t.Fatal(e)
	}
	s.DisconnectHost()
	if e = s.Provision(fixturePackage(t, 2, 5)); !errors.Is(e, ErrHostDisconnected) {
		t.Fatal("disconnected provision accepted", e)
	}
	writes, retired := m.Writes(), m.Retires()
	tick(t, s, 299, trusted(-1), Hold)
	d := tick(t, s, 300, trusted(0), StartFull)
	if d.AssetSHA256 != assetDigest(t, p, 0) {
		t.Fatal("first page")
	}
	// Even if time changes while BUSY, the in-flight identity is immutable.
	d2 := tick(t, s, 310, trusted(300), Busy)
	if d2.AssetSHA256 != d.AssetSHA256 || s.Stats().FullStarts != 1 {
		t.Fatal("overlapping refresh")
	}
	complete(t, s, 330)
	if got, certain := s.PanelFrame(); !certain || got != d.AssetSHA256 {
		t.Fatal("first confirmed frame")
	}
	tick(t, s, 629, trusted(600), Hold)
	d = tick(t, s, 630, trusted(600), StartFull)
	if d.AssetSHA256 != assetDigest(t, p, 2) {
		t.Fatal("missed slot replay; expected latest")
	}
	complete(t, s, 660)
	// Invalid RTC chooses explicit static fallback, never invents date/location.
	d = tick(t, s, 960, Clock{}, StartFull)
	if d.AssetSHA256 != assetDigest(t, p, 3) {
		t.Fatal("fallback not selected")
	}
	complete(t, s, 990)
	// Host remains disconnected across reboot; no volatile schedule is needed.
	r := s.Reboot(0)
	if r.ActiveGeneration != 1 || r.ProvisioningBlocked {
		t.Fatal("offline reboot", r)
	}
	tick(t, s, 299, trusted(300), Hold)
	d = tick(t, s, 300, trusted(300), StartFull)
	if d.AssetSHA256 != assetDigest(t, p, 1) {
		t.Fatal("offline reboot did not load repeating schedule")
	}
	complete(t, s, 330)
	// Backward wall clock cannot defeat monotonic cooldown.
	tick(t, s, 629, trusted(0), Hold)
	d = tick(t, s, 630, trusted(0), StartFull)
	if d.AssetSHA256 != assetDigest(t, p, 0) {
		t.Fatal("wall correction selection")
	}
	complete(t, s, 660)
	if _, e = s.Tick(659, trusted(900)); !errors.Is(e, ErrMonotonic) {
		t.Fatal("monotonic regression not rejected")
	}
	if m.Writes() != writes || m.Retires() != retired {
		t.Fatal("routine rotation/reboot caused schedule or asset writes")
	}
}
func TestStandaloneDailyMaintenanceAndFault(t *testing.T) {
	m := newBank(t)
	s, e := NewSimulator(m, 0)
	if e != nil {
		t.Fatal(e)
	}
	p := fixturePackage(t, 1, 1)
	if e := s.Provision(p); e != nil {
		t.Fatal(e)
	}
	s.DisconnectHost()
	tick(t, s, 300, trusted(0), StartFull)
	complete(t, s, 330)
	tick(t, s, 330+MaintenanceSeconds-1, trusted(86400), Hold)
	d := tick(t, s, 330+MaintenanceSeconds, trusted(86400), StartFull)
	if !d.Maintenance || s.Stats().MaintenanceStarts != 1 {
		t.Fatal("maintenance boundary")
	}
	tick(t, s, 330+MaintenanceSeconds+30, trusted(86430), Busy)
	complete(t, s, 360+MaintenanceSeconds)
	tick(t, s, 360+MaintenanceSeconds+RefreshGapSeconds, trusted(86430), Hold)
	if s.Stats().MaintenanceCompletions != 1 || s.Stats().FullCompletions != 2 || m.Writes() != 2 {
		t.Fatal("maintenance wrote assets or counted incorrectly")
	}
	now := 360 + 2*MaintenanceSeconds
	tick(t, s, now, trusted(2*86400), StartFull)
	tick(t, s, now+RefreshTimeoutSeconds-1, trusted(2*86400), Busy)
	tick(t, s, now+RefreshTimeoutSeconds, trusted(2*86400), PanelFault)
	if e := s.Complete(now+RefreshTimeoutSeconds+1, true); !errors.Is(e, ErrPanel) {
		t.Fatal("late completion confirmed", e)
	}
	tick(t, s, now+RefreshTimeoutSeconds+300, trusted(2*86400), PanelFault)
	if s.Stats().FullCompletions != 2 || s.Stats().MaintenanceCompletions != 1 || m.Writes() != 2 {
		t.Fatal("timed out frame committed")
	}
	if _, certain := s.PanelFrame(); certain {
		t.Fatal("fault represented as certain panel state")
	}
	r := s.Reboot(0)
	if r.ActiveGeneration != 1 {
		t.Fatal(r)
	}
	tick(t, s, 0, trusted(2*86400), Hold)
	tick(t, s, 300, trusted(2*86400), StartFull)
}
func TestStandaloneActivationKeepsCooldownAndRecovery(t *testing.T) {
	m := newBank(t)
	s, e := NewSimulator(m, 0)
	if e != nil {
		t.Fatal(e)
	}
	a, b := fixturePackage(t, 1, 1), fixturePackage(t, 2, 2)
	if e := s.Provision(a); e != nil {
		t.Fatal(e)
	}
	tick(t, s, 300, trusted(0), StartFull)
	if e := s.Provision(b); !errors.Is(e, ErrPanel) {
		t.Fatal("admitted provisioning during refresh", e)
	}
	complete(t, s, 330)
	if e := s.Provision(b); e != nil {
		t.Fatal(e)
	}
	tick(t, s, 629, trusted(300), Hold)
	d := tick(t, s, 630, trusted(300), StartFull)
	if d.Generation != 2 {
		t.Fatal("new generation not selected")
	}
	complete(t, s, 660)
	// Simulated durable corruption of the active pair after completion.
	m.parts[1][SchedulePart] = m.parts[1][SchedulePart][:10]
	s.DisconnectHost()
	r := s.Reboot(0)
	if r.ActiveGeneration != 1 || r.Slots[1] != SlotInvalid {
		t.Fatal("fallback boot", r)
	}
	tick(t, s, 299, trusted(0), Hold)
	d = tick(t, s, 300, trusted(0), StartFull)
	if d.Generation != 1 || d.AssetSHA256 != assetDigest(t, a, 0) {
		t.Fatal("partial config used")
	}
	complete(t, s, 330)
	// Losing every verified generation never renders unknown bytes.
	m.parts[0][BundlePart] = nil
	r = s.Reboot(0)
	if r.ActiveGeneration != 0 {
		t.Fatal(r)
	}
	d = tick(t, s, 300, trusted(0), Hold)
	if d.AssetSHA256 != "" || s.Stats().FullStarts != 0 {
		t.Fatal("rendered unverified candidate")
	}
}
func TestStandaloneInterruptedSimulatedUpdateReboot(t *testing.T) {
	m := newBank(t)
	s, e := NewSimulator(m, 0)
	if e != nil {
		t.Fatal(e)
	}
	p := fixturePackage(t, 1, 1)
	if e := s.Provision(p); e != nil {
		t.Fatal(e)
	}
	tick(t, s, 300, trusted(0), StartFull)
	// A synthetic power interruption must not claim that the pending frame
	// was ever confirmed, even if its immutable asset remains verified.
	s.DisconnectHost()
	r := s.Reboot(0)
	if r.ActiveGeneration != 1 {
		t.Fatal(r)
	}
	if _, certain := s.PanelFrame(); certain {
		t.Fatal("interrupted frame reported as certain")
	}
	tick(t, s, 299, trusted(0), Hold)
	tick(t, s, 300, trusted(0), StartFull)
	complete(t, s, 330)
	if got, certain := s.PanelFrame(); !certain || got != assetDigest(t, p, 0) {
		t.Fatal("reboot failed to verify last frame")
	}
}
