//go:build linux

package paperdesk

import (
	"syscall"
	"testing"
)

func makeSubscriptionFIFO(t *testing.T, path string) bool {
	t.Helper()
	if e := syscall.Mkfifo(path, 0600); e != nil {
		t.Fatal(e)
	}
	return true
}
