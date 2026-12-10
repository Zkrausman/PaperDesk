package standalone

import (
	"encoding/hex"
	"errors"
)

const (
	BootHoldSeconds       uint64 = 300
	RefreshGapSeconds     uint64 = 300
	RefreshTimeoutSeconds uint64 = 180
	MaintenanceSeconds    uint64 = 86400
)

var (
	ErrMonotonic        = errors.New("simulated monotonic time went backwards")
	ErrPanel            = errors.New("simulated panel operation unavailable")
	ErrHostDisconnected = errors.New("simulated host disconnected; provisioning unavailable")
)

// Clock explicitly models trusted RTC UTC or invalid/voltage-low/unknown
// time. The first slice is UTC interval rotation, not civil-time or DST rules.
type Clock struct {
	UTC     int64
	Trusted bool
}
type Selection struct {
	Index  int
	Reason string
}

func (p *Verified) Select(clock Clock) Selection {
	if !clock.Trusted || !validUTC(clock.UTC) {
		return Selection{p.fallback, "untrusted UTC; static fallback"}
	}
	if clock.UTC < p.anchor {
		return Selection{p.fallback, "before schedule anchor; static fallback"}
	}
	var period int64
	for _, s := range p.slots {
		period += int64(s.DwellMinutes) * 60
	}
	if period == 0 {
		return Selection{p.fallback, "invalid schedule; static fallback"}
	} // zero-value defensive guard
	within := (clock.UTC - p.anchor) % period
	for _, s := range p.slots {
		dwell := int64(s.DwellMinutes) * 60
		if within < dwell {
			return Selection{s.AssetIndex, "repeating UTC schedule"}
		}
		within -= dwell
	}
	return Selection{p.fallback, "schedule unavailable; static fallback"}
}

type Action string

const (
	Hold       Action = "hold"
	StartFull  Action = "start-full"
	Busy       Action = "busy"
	PanelFault Action = "panel-fault"
)

type Decision struct {
	Action      Action `json:"action"`
	Reason      string `json:"reason"`
	Generation  uint64 `json:"generation,omitempty"`
	AssetSHA256 string `json:"assetSHA256,omitempty"`
	Maintenance bool   `json:"maintenance,omitempty"`
}
type CycleStats struct {
	FullStarts             int  `json:"fullStarts"`
	FullCompletions        int  `json:"fullCompletions"`
	MaintenanceStarts      int  `json:"maintenanceStarts"`
	MaintenanceCompletions int  `json:"maintenanceCompletions"`
	Fault                  bool `json:"fault"`
}
type candidate struct {
	generation  uint64
	index       int
	digest      string
	maintenance bool
	reason      string
}

// Cycle is an independent deterministic model of the existing conservative
// Engine policy. It models the source/selection and panel boundary, not the
// target driver, actual waveform, LittleFS, RTC or low-power implementation.
// Only an explicit simulated successful completion confirms an asset.
type Cycle struct {
	pkg                                    *Verified
	boot, lastNow, lastCompletion, started uint64
	confirmed                              string
	inflight                               *candidate
	stats                                  CycleStats
}

func newCycle(p *Verified, now uint64) *Cycle { return &Cycle{pkg: p, boot: now, lastNow: now} }
func (c *Cycle) Stats() CycleStats            { return c.stats }
func (c *Cycle) InFlight() bool               { return c.inflight != nil }
func (c *Cycle) LastConfirmed() string        { return c.confirmed }

func (c *Cycle) time(now uint64) error {
	if now < c.lastNow {
		return ErrMonotonic
	}
	c.lastNow = now
	return nil
}
func (c *Cycle) decision(action Action, reason string, x *candidate) Decision {
	d := Decision{Action: action, Reason: reason}
	if x != nil {
		d.Generation = x.generation
		d.AssetSHA256 = x.digest
		d.Maintenance = x.maintenance
	}
	return d
}
func (c *Cycle) Tick(now uint64, clock Clock) (Decision, error) {
	if e := c.time(now); e != nil {
		return Decision{Action: Hold, Reason: "invalid monotonic input"}, e
	}
	if c.stats.Fault {
		return c.decision(PanelFault, "latched simulated panel fault", c.inflight), nil
	}
	if c.inflight != nil {
		if now-c.started >= RefreshTimeoutSeconds {
			c.stats.Fault = true
			return c.decision(PanelFault, "BUSY timeout; no forced reset", c.inflight), nil
		}
		return c.decision(Busy, "full update in progress", c.inflight), nil
	}
	if c.pkg == nil {
		return Decision{Action: Hold, Reason: "no verified generation; leave panel untouched"}, nil
	}
	if now-c.boot < BootHoldSeconds {
		return Decision{Action: Hold, Reason: "conservative boot hold"}, nil
	}
	if c.confirmed != "" && now-c.lastCompletion < RefreshGapSeconds {
		return Decision{Action: Hold, Reason: "conservative full-refresh cooldown"}, nil
	}
	selection := c.pkg.Select(clock)
	if selection.Index < 0 || selection.Index >= len(c.pkg.assets) {
		return Decision{Action: Hold, Reason: "no verified candidate"}, nil
	}
	digest := hex.EncodeToString(c.pkg.assets[selection.Index].digest[:])
	maintenance := false
	if digest == c.confirmed {
		if now-c.lastCompletion < MaintenanceSeconds {
			return Decision{Action: Hold, Reason: "unchanged verified asset"}, nil
		}
		maintenance = true
	}
	x := &candidate{generation: c.pkg.generation, index: selection.Index, digest: digest, maintenance: maintenance, reason: selection.Reason}
	if maintenance {
		x.reason = "daily full maintenance"
	}
	c.inflight = x
	c.started = now
	c.stats.FullStarts++
	if maintenance {
		c.stats.MaintenanceStarts++
	}
	return c.decision(StartFull, x.reason, x), nil
}
func (c *Cycle) Complete(now uint64, success bool) error {
	if e := c.time(now); e != nil {
		return e
	}
	if c.inflight == nil {
		return ErrPanel
	}
	if c.stats.Fault || !success || now-c.started >= RefreshTimeoutSeconds {
		c.stats.Fault = true
		// No late confirmation and no new refresh until simulated reboot.
		return ErrPanel
	}
	c.confirmed = c.inflight.digest
	c.lastCompletion = now
	c.stats.FullCompletions++
	if c.inflight.maintenance {
		c.stats.MaintenanceCompletions++
	}
	c.inflight = nil
	return nil
}

// Simulator retains durable modeled slots across host disconnection and
// simulated reboot, and current last-confirmed panel identity for observation.
// It performs no hardware, network, filesystem or credential operations.
type Simulator struct {
	bank           *MemoryBank
	journal        *Journal
	cycle          *Cycle
	hostConnected  bool
	lastPanelFrame string
	panelCertain   bool
}

func NewSimulator(bank *MemoryBank, now uint64) (*Simulator, error) {
	if bank == nil {
		return nil, ErrIndeterminate
	}
	j, _ := OpenJournal(bank)
	return &Simulator{bank: bank, journal: j, cycle: newCycle(j.Active(), now), hostConnected: true}, nil
}
func (s *Simulator) DisconnectHost() { s.hostConnected = false }
func (s *Simulator) ConnectHost()    { s.hostConnected = true }
func (s *Simulator) ActiveGeneration() uint64 {
	if s.journal.Active() == nil {
		return 0
	}
	return s.journal.Active().Generation()
}
func (s *Simulator) Stats() CycleStats          { return s.cycle.Stats() }
func (s *Simulator) PanelFrame() (string, bool) { return s.lastPanelFrame, s.panelCertain }
func (s *Simulator) canProvision() error {
	if !s.hostConnected {
		return ErrHostDisconnected
	}
	if s.cycle.InFlight() || s.cycle.stats.Fault {
		return ErrPanel
	}
	return nil
}
func (s *Simulator) Provision(p *Verified) error {
	if e := s.canProvision(); e != nil {
		return e
	}
	if e := s.journal.Activate(p); e != nil {
		return e
	}
	s.cycle.pkg = s.journal.Active()
	return nil
}
func (s *Simulator) Rollback() error {
	if e := s.canProvision(); e != nil {
		return e
	}
	if e := s.journal.Rollback(); e != nil {
		return e
	}
	s.cycle.pkg = s.journal.Active()
	return nil
}
func (s *Simulator) Reboot(now uint64) BootReport {
	// Only simulation may model an interruption. No physical power-cycle
	// guidance: the real panel must be idle before any authorized reboot.
	if s.cycle.InFlight() || s.cycle.stats.Fault {
		s.panelCertain = false
	}
	j, report := OpenJournal(s.bank)
	s.journal = j
	s.cycle = newCycle(j.Active(), now)
	return report
}
func (s *Simulator) Tick(now uint64, clock Clock) (Decision, error) {
	d, e := s.cycle.Tick(now, clock)
	if d.Action == StartFull || d.Action == PanelFault {
		s.panelCertain = false
	}
	return d, e
}
func (s *Simulator) Complete(now uint64, success bool) error {
	e := s.cycle.Complete(now, success)
	if e == nil {
		s.lastPanelFrame = s.cycle.LastConfirmed()
		s.panelCertain = true
	}
	return e
}
