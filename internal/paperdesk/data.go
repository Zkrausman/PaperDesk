package paperdesk

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

func readBounded(path string, max int) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if e != nil {
		return nil, e
	}
	if len(data) > max {
		return nil, errors.New("stored file exceeds size limit")
	}
	return data, nil
}
func atomicData(path string, data []byte) error {
	_, e := atomicWrite(path, data, ".import-*")
	return e
}

// atomicWrite creates and flushes a same-directory temporary file, closes
// it, then replaces the destination. The bool reports the commit point so
// callers can keep memory consistent even if a post-replace sync fails.
func atomicWrite(path string, data []byte, pattern string) (bool, error) {
	dir := filepath.Dir(path)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return false, e
	}
	f, e := os.CreateTemp(dir, pattern)
	if e != nil {
		return false, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(data); e != nil {
		return false, e
	}
	if e = f.Sync(); e != nil {
		return false, e
	}
	if e = f.Close(); e != nil {
		return false, e
	}
	if e = replacePersistedFile(f.Name(), path); e != nil {
		return false, e
	}
	return true, syncPersistedDirectory(dir)
}
