//go:build windows

package paperdesk

import "testing"

// Unix filesystem FIFOs do not exist on Windows. Directory, terminal reparse
// point, reserved device name and NTFS stream rejection have Windows tests.
func makeSubscriptionFIFO(_ *testing.T, _ string) bool { return false }
