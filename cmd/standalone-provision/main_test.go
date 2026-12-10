package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"paperdesk/internal/paperdesk"
	"paperdesk/internal/provision"
	"paperdesk/internal/standalone"
)

func TestCLIRequiresApprovalAndBoundedPreflightBeforePort(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "test-key")
	pkg := filepath.Join(dir, "fixture.pdp")
	// Synthetic key never for use on a physical device.
	if e := os.WriteFile(key, []byte(strings.Repeat("1a", 32)+"\n"), 0600); e != nil {
		t.Fatal(e)
	}
	frame := paperdesk.StorageClearFrame()
	p, e := standalone.Build(1, 1796774400, []standalone.Scene{{Frame: frame, DwellMinutes: 5}}, frame)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(pkg, p.PackageBytes(), 0600); e != nil {
		t.Fatal(e)
	}
	var output, stderr bytes.Buffer
	opens := 0
	open := func(string) (port, error) { opens++; return nil, errors.New("fixture never opens real hardware") }
	base := []string{"-port", "fixture", "-key-file", key, "-package", pkg}
	e = run(base, &output, &stderr, open)
	if !errors.Is(e, provision.ErrApproval) || opens != 0 {
		t.Fatal("approval bypass", e)
	}
	bad := filepath.Join(dir, "bad.pdp")
	if e = os.WriteFile(bad, []byte("bad"), 0600); e != nil {
		t.Fatal(e)
	}
	e = run([]string{"-port", "fixture", "-key-file", key, "-package", bad, "-confirm"}, &output, &stderr, open)
	if !errors.Is(e, provision.ErrInvalid) || opens != 0 {
		t.Fatal("invalid package reached port", e)
	}
	invalidKey := filepath.Join(dir, "bad-key")
	if e = os.WriteFile(invalidKey, []byte(strings.Repeat("00", 32)), 0600); e != nil {
		t.Fatal(e)
	}
	e = run([]string{"-port", "fixture", "-key-file", invalidKey, "-package", pkg, "-confirm"}, &output, &stderr, open)
	if !errors.Is(e, provision.ErrKey) || opens != 0 {
		t.Fatal("bad key reached port", e)
	}
	e = run(append(base, "-confirm"), &output, &stderr, open)
	if e == nil || opens != 1 || strings.Contains(e.Error(), dir) || output.Len() != 0 {
		t.Fatal("unexpected receipt or sensitive diagnostic", e)
	}
}
func TestPortNameRejectsNonLocalDevicePaths(t *testing.T) {
	for _, name := range []string{"http://localhost:9000", "/etc/passwd", "/dev/null", "../fixture", "\\\\.\\C:", "COM0", "COM1/evil"} {
		if p, e := openPort(name); e == nil || p != nil {
			t.Fatal("unexpected port accepted", name)
		}
	}
}
