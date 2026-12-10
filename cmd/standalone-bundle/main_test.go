package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"paperdesk/internal/paperdesk"
	"paperdesk/internal/standalone"
)

func syntheticInputs(t *testing.T) (string, string, []string) {
	t.Helper()
	root := t.TempDir()
	a := filepath.Join(root, "private-fixture-a.pdk")
	b := filepath.Join(root, "private-fixture-b.pdk")
	white := paperdesk.StorageClearFrame()
	if e := os.WriteFile(a, white, 0600); e != nil {
		t.Fatal(e)
	}
	second := bytes.Clone(white)
	second[20] = 0x33
	binary.BigEndian.PutUint32(second[16:], crc32.ChecksumIEEE(second[20:]))
	if e := os.WriteFile(b, second, 0600); e != nil {
		t.Fatal(e)
	}
	args := []string{"-repeat-static", "-frame", a, "-frame", b, "-frame", a, "-fallback", b, "-anchor", "2026-12-09T00:00:00Z", "-generation", "7", "-dwells", "5,30,1440"}
	return root, a, args
}
func invoke(t *testing.T, args ...string) (result, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	e := run(args, &stdout, &stderr)
	var r result
	if e == nil && json.Unmarshal(stdout.Bytes(), &r) != nil {
		t.Fatalf("invalid receipt: %s", stdout.String())
	}
	return r, stdout.String() + stderr.String(), e
}
func TestCLIStaticPackageDryRunInspectAndOfflineModel(t *testing.T) {
	root, _, args := syntheticInputs(t)
	r, log, e := invoke(t, append(args, "-simulate")...)
	if e != nil {
		t.Fatal(e)
	}
	if r.Operation != "dry-run" || r.Package.AssetCount != 2 || r.Package.SlotCount != 3 || r.Package.PackageBytes != 384268 || r.Simulation == nil {
		t.Fatal("wrong receipt", r)
	}
	if r.Simulation.InitialGeneration != 7 || r.Simulation.RebootGeneration != 7 || !r.Simulation.HostDisconnected || r.Simulation.ProvisionWrites != 2 || r.Simulation.RoutineWrites != 0 || r.Simulation.FallbackAssetSHA256 != r.Package.Assets[1].SHA256 {
		t.Fatal("simulation receipt", r.Simulation)
	}
	if strings.Contains(log, root) || strings.Contains(log, "private-fixture") || strings.Contains(log, "2026-12-09") {
		t.Fatal("receipt disclosed path or configured time")
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 2 {
		t.Fatal("dry-run created files")
	}
	path := filepath.Join(root, "new-package.pdp")
	written, _, e := invoke(t, append(args, "-out", path)...)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(path)
	if e != nil || len(raw) != r.Package.PackageBytes {
		t.Fatal("wrong actual package size", e)
	}
	p, e := standalone.DecodePackage(raw)
	if e != nil || !reflect.DeepEqual(p.Receipt(), r.Package) {
		t.Fatal("output mismatch", e)
	}
	inspected, _, e := invoke(t, "-inspect", path, "-simulate")
	if e != nil || inspected.Operation != "inspect" || !reflect.DeepEqual(inspected.Package, r.Package) || !reflect.DeepEqual(inspected.Simulation, r.Simulation) {
		t.Fatal("inspection mismatch", e)
	}
	if written.Operation != "written" {
		t.Fatal(written.Operation)
	}
}
func TestCLIBoundsAndNoOverwrite(t *testing.T) {
	root, _, args := syntheticInputs(t)
	out := filepath.Join(root, "output.pdp")
	old := []byte("existing synthetic file")
	if e := os.WriteFile(out, old, 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := invoke(t, append(args, "-out", out)...); e == nil {
		t.Fatal("overwrote existing artifact")
	}
	got, _ := os.ReadFile(out)
	if !bytes.Equal(got, old) {
		t.Fatal("existing artifact changed")
	}
	noStatic := append([]string(nil), args[1:]...)
	noOut := filepath.Join(root, "must-not-create.pdp")
	if _, _, e := invoke(t, append(noStatic, "-out", noOut)...); e == nil {
		t.Fatal("missing static acknowledgement accepted")
	}
	if _, _, e := invoke(t, append(args, "-simulate", "-model-capacity", "1", "-out", noOut)...); e == nil {
		t.Fatal("modeled capacity ignored")
	}
	if _, e := os.Stat(noOut); !os.IsNotExist(e) {
		t.Fatal("failed output left new artifact", e)
	}
	if _, _, e := invoke(t, "-inspect", out); e == nil {
		t.Fatal("invalid envelope accepted")
	}
	if _, log, e := invoke(t, "-frame", "private-fixture-a.pdk", "-unknown"); e == nil || strings.Contains(log, "private-fixture") {
		t.Fatal("bad flag leaked selected path")
	}
}
