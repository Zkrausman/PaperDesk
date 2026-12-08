//go:build windows

package paperdesk

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsLocalLeafValidation(t *testing.T) {
	for _, name := range []string{"calendar winter 雪.ics", "normal.ics", "COM10.ics"} {
		if !validWindowsLeaf(name) {
			t.Fatal("rejected valid name", name)
		}
	}
	for _, name := range []string{"..", "NUL.ics", "CON.ics", "COM1.ics", "LPT².ics", "file.ics:stream", "a/b.ics", "a\\b.ics", "with-space.ics ", "trailing.ics.", "file?.ics"} {
		if validWindowsLeaf(name) {
			t.Fatal("accepted nonregular device/stream path", name)
		}
	}
	if validateSubscriptionPath(`\\example.invalid\share\selected.ics`) == nil {
		t.Fatal("accepted UNC")
	}
}
func TestWindowsRegularReadNoFollowAndBound(t *testing.T) {
	dir := t.TempDir()
	name := "calendar winter 雪.ics"
	path := filepath.Join(dir, name)
	if e := os.WriteFile(path, []byte("calendar"), 0600); e != nil {
		t.Fatal(e)
	}
	r, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	if e = validateSubscriptionRoot(r); e != nil {
		t.Fatal(e)
	}
	b, e := readRegularBounded(r, name, 8)
	if e != nil || !bytes.Equal(b, []byte("calendar")) {
		t.Fatal(b, e)
	}
	if _, e = readRegularBounded(r, name, 7); !errors.Is(e, errRegularLimit) {
		t.Fatal(e)
	}
	sub := filepath.Join(dir, "folder.ics")
	if e = os.Mkdir(sub, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = readRegularBounded(r, "folder.ics", 100); !errors.Is(e, errNotRegular) {
		t.Fatal(e)
	}
	link := filepath.Join(dir, "link.ics")
	if e = os.Symlink(path, link); e == nil {
		if _, e = readRegularBounded(r, "link.ics", 100); !errors.Is(e, errNotRegular) {
			t.Fatal("terminal reparse point not rejected", e)
		}
	} else {
		t.Log("Windows symbolic link privilege unavailable; static device/stream and directory checks still exercised")
	}
}
