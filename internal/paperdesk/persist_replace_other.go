//go:build !windows

package paperdesk

import "os"

func replacePersistedFile(from, to string) error { return os.Rename(from, to) }
func syncPersistedDirectory(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
