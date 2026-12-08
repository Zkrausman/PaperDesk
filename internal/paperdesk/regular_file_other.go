//go:build !linux && !windows

package paperdesk

import (
	"errors"
	"os"
)

// Refuse this opt-in mode on platforms where the safe nonblocking/no-follow
// open has not been implemented. The rest of the editor/manual import works.
const safeRegularSubscriptionSupported = false

func readRegularBounded(_ *os.Root, _ string, _ int) ([]byte, error) {
	return nil, errors.New("safe local file reading is unavailable on this platform")
}

func validateSubscriptionPath(_ string) error   { return nil }
func validateSubscriptionRoot(_ *os.Root) error { return nil }
