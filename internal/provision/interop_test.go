package provision

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

type fixturePipe struct {
	r io.Reader
	w io.Writer
}

func (p fixturePipe) ReadExact(b []byte, _ time.Time) error { _, e := io.ReadFull(p.r, b); return e }
func (p fixturePipe) WriteExact(b []byte, _ time.Time) error {
	n, e := p.w.Write(b)
	if e == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return e
}

// The fixture bridge uses the real C++ protocol/journal and actual Go client
// over child pipes, with a synthetic key and finite overall process deadline.
func TestActualGoClientPortableCPP(t *testing.T) {
	binary := os.Getenv("PAPERDESK_PROVISION_CPP_TEST")
	if binary == "" {
		t.Skip("run firmware/tools/standalone-host-tests.sh for actual C++ interop")
	}
	for _, inspect := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := exec.CommandContext(ctx, binary, "--stdio-provision")
		root, e := filepath.Abs("../..")
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		cmd.Dir = root
		cmd.Stderr = os.Stderr
		in, e := cmd.StdinPipe()
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		out, e := cmd.StdoutPipe()
		if e != nil {
			cancel()
			t.Fatal(e)
		}
		if e = cmd.Start(); e != nil {
			cancel()
			t.Fatal(e)
		}
		link := fixturePipe{out, in}
		var resultErr error
		if inspect {
			status, e := Inspect(link, testKey(), true)
			resultErr = e
			if e == nil && (status.ActiveGeneration != 0 || !status.AcceptingPackage) {
				t.Error("invalid fixture status", status)
			}
		} else {
			receipt, e := Exchange(link, testKey(), fixture(t, 1), true)
			resultErr = e
			if e == nil && receipt.ActiveGeneration != 1 {
				t.Error("invalid activation receipt", receipt)
			}
		}
		_ = in.Close()
		waitErr := cmd.Wait()
		cancel()
		if resultErr != nil || waitErr != nil {
			t.Fatalf("CPP interop status %v: %v / %v", inspect, resultErr, waitErr)
		}
	}
}
