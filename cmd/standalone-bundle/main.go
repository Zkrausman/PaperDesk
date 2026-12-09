// standalone-bundle builds/inspects a host-only static E1002 package. It
// performs no provisioning, network or device operations.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"paperdesk/internal/paperdesk"
	"paperdesk/internal/standalone"
)

const grossModelBytes = 23986176

type paths []string

func (p *paths) String() string { return "local frames" }
func (p *paths) Set(v string) error {
	if v == "" || len(*p) >= standalone.MaxSlots {
		return errors.New("select 1–32 local PDK1 frames")
	}
	*p = append(*p, v)
	return nil
}

type simulationReceipt struct {
	Mode                string `json:"mode"`
	HostDisconnected    bool   `json:"hostDisconnected"`
	InitialGeneration   uint64 `json:"initialGeneration"`
	RebootGeneration    uint64 `json:"rebootGeneration"`
	FirstAssetSHA256    string `json:"firstAssetSHA256"`
	NextAssetSHA256     string `json:"nextAssetSHA256"`
	FallbackAssetSHA256 string `json:"fallbackAssetSHA256"`
	ProvisionWrites     int    `json:"provisionWrites"`
	RoutineWrites       int    `json:"routineWrites"`
	ModelFreeBytes      int    `json:"modelFreeBytes"`
}
type result struct {
	Operation  string             `json:"operation"`
	Package    standalone.Receipt `json:"package"`
	Simulation *simulationReceipt `json:"simulation,omitempty"`
}

func simulate(p *standalone.Verified, capacity, occupied int) (*simulationReceipt, error) {
	bank, e := standalone.NewMemoryBank(capacity, occupied)
	if e != nil {
		return nil, e
	}
	s, e := standalone.NewSimulator(bank, 0)
	if e != nil {
		return nil, e
	}
	if e = s.Provision(p); e != nil {
		return nil, e
	}
	writes := bank.Writes()
	s.DisconnectHost()
	anchor := p.AnchorUTC()
	first, e := s.Tick(standalone.BootHoldSeconds, standalone.Clock{UTC: anchor, Trusted: true})
	if e != nil || first.Action != standalone.StartFull {
		return nil, errors.New("model first refresh unavailable")
	}
	finish := standalone.BootHoldSeconds + 30 // illustrative completion, not measured latency
	if e = s.Complete(finish, true); e != nil {
		return nil, e
	}
	nextAt := standalone.BootHoldSeconds + uint64(p.Slots()[0].DwellMinutes)*60
	if nextAt < finish+standalone.RefreshGapSeconds {
		nextAt = finish + standalone.RefreshGapSeconds
	}
	next, e := s.Tick(nextAt, standalone.Clock{UTC: anchor + int64(nextAt-standalone.BootHoldSeconds), Trusted: true})
	if e != nil {
		return nil, e
	}
	if next.Action == standalone.StartFull {
		if e = s.Complete(nextAt+30, true); e != nil {
			return nil, e
		}
	} else if next.Action != standalone.Hold {
		return nil, errors.New("model next slot unavailable")
	}
	nextDigest, certain := s.PanelFrame()
	if !certain {
		return nil, errors.New("model next slot unconfirmed")
	}
	boot := s.Reboot(0)
	fallback, e := s.Tick(standalone.BootHoldSeconds, standalone.Clock{Trusted: false})
	if e != nil || fallback.Action != standalone.StartFull {
		return nil, errors.New("model fallback unavailable")
	}
	if e = s.Complete(standalone.BootHoldSeconds+30, true); e != nil {
		return nil, e
	}
	free, e := bank.FreeBytes()
	if e != nil {
		return nil, e
	}
	return &simulationReceipt{"host-only deterministic model; no device measured", true, p.Generation(), boot.ActiveGeneration, first.AssetSHA256, nextDigest, fallback.AssetSHA256, writes, bank.Writes() - writes, free}, nil
}

// Output is explicitly selected and never overwrites an existing file.
// A failed/interrupted export cannot be activated: the complete envelope is
// always validated by the reader. This is not a device activation operation.
func writeNew(path string, raw []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("could not create new output; choose an unused local file")
	}
	info, _ := f.Stat()
	n, writeErr := f.Write(raw)
	if writeErr == nil && n != len(raw) {
		writeErr = io.ErrShortWrite
	}
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil {
		// Clean up only if still the newly created file.
		if got, err := os.Lstat(path); err == nil && info != nil && os.SameFile(info, got) {
			_ = os.Remove(path)
		}
		return errors.New("could not flush complete output")
	}
	checked, e := paperdesk.ReadLocalDeviceArtifact(path, standalone.MaxPackageBytes)
	if e != nil {
		return errors.New("output written but readback unavailable; inspect before reuse")
	}
	if !bytes.Equal(checked, raw) {
		return errors.New("output changed during readback; do not use")
	}
	if _, e = standalone.DecodePackage(checked); e != nil {
		return errors.New("output written but validation failed; do not use")
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("standalone-bundle", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var frames paths
	fs.Var(&frames, "frame", "repeat for each explicit static PDK1 scene")
	fallback := fs.String("fallback", "", "explicit timeless fallback PDK1 file")
	anchor := fs.String("anchor", "", "whole-second RFC3339 UTC schedule anchor")
	generation := fs.Uint64("generation", 0, "positive generation")
	interval := fs.Int("interval", 30, "default dwell in minutes (5–1440)")
	dwells := fs.String("dwells", "", "optional comma-separated dwell minutes, one per frame")
	static := fs.Bool("repeat-static", false, "confirm all selected frames are suitable timeless repeating art")
	out := fs.String("out", "", "optional new package file (otherwise dry run)")
	inspect := fs.String("inspect", "", "inspect an existing standalone package")
	model := fs.Bool("simulate", false, "run host-disconnected deterministic simulation")
	capacity := fs.Int("model-capacity", grossModelBytes, "modeled capacity bytes, not measured device capacity")
	occupied := fs.Int("model-occupied", standalone.ExistingCacheBytes+standalone.FutureDataReserveBytes, "modeled other occupied bytes")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			fs.SetOutput(stderr)
			fs.Usage()
			return e
		}
		return errors.New("invalid command flags; run with -help")
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	var p *standalone.Verified
	var e error
	operation := "dry-run"
	if *inspect != "" {
		if len(frames) > 0 || *fallback != "" || *anchor != "" || *generation != 0 || *out != "" || *static || *dwells != "" {
			return errors.New("inspect is separate from new package creation")
		}
		raw, err := paperdesk.ReadLocalDeviceArtifact(*inspect, standalone.MaxPackageBytes)
		if err != nil {
			return errors.New("selected package could not be read as a bounded regular file")
		}
		p, e = standalone.DecodePackage(raw)
		operation = "inspect"
	} else {
		if !*static || len(frames) < 1 || *fallback == "" || *generation == 0 || *anchor == "" {
			return errors.New("select -repeat-static, -frame, -fallback, -anchor and -generation explicitly")
		}
		t, err := time.Parse(time.RFC3339, *anchor)
		_, offset := t.Zone()
		if err != nil || offset != 0 || t.Nanosecond() != 0 {
			return errors.New("anchor must be a whole-second RFC3339 UTC timestamp")
		}
		if *interval < 5 || *interval > 1440 {
			return errors.New("interval must be 5–1440 minutes")
		}
		durations := make([]int, len(frames))
		for i := range durations {
			durations[i] = *interval
		}
		if *dwells != "" {
			parts := strings.Split(*dwells, ",")
			if len(parts) != len(frames) {
				return errors.New("supply one dwell per frame")
			}
			for i, part := range parts {
				v, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil || v < 5 || v > 1440 {
					return errors.New("each dwell must be 5–1440 minutes")
				}
				durations[i] = v
			}
		}
		scenes := make([]standalone.Scene, 0, len(frames))
		for i, path := range frames {
			raw, err := paperdesk.LoadFrame(path)
			if err != nil {
				return errors.New("selected scene is not a valid local PDK1 file")
			}
			scenes = append(scenes, standalone.Scene{Frame: raw, DwellMinutes: durations[i]})
		}
		f, err := paperdesk.LoadFrame(*fallback)
		if err != nil {
			return errors.New("selected fallback is not a valid local PDK1 file")
		}
		p, e = standalone.Build(*generation, t.Unix(), scenes, f)
	}
	if e != nil {
		return e
	}
	r := result{Operation: operation, Package: p.Receipt()}
	if *model {
		r.Simulation, e = simulate(p, *capacity, *occupied)
		if e != nil {
			return e
		}
	}
	if *out != "" {
		if e = writeNew(*out, p.PackageBytes()); e != nil {
			return e
		}
		r.Operation = "written"
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func main() {
	if e := run(os.Args[1:], os.Stdout, os.Stderr); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "standalone-bundle:", e)
		os.Exit(1)
	}
}
