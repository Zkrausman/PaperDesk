//go:build linux

package paperdesk

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const safeRegularSubscriptionSupported = true

// Pre/post checks guard regular-file type and source identity. O_NOFOLLOW
// rejects a terminal symlink; O_NONBLOCK prevents a replaced FIFO from
// blocking open before fstat. Root pins the owner-selected parent directory.
func readRegularBounded(root *os.Root, name string, max int) ([]byte, error) {
	if name == "." || name == ".." || name != filepath.Base(name) {
		return nil, errNotRegular
	}
	initial, e := root.Lstat(name)
	if e != nil {
		return nil, e
	}
	if !initial.Mode().IsRegular() {
		return nil, errNotRegular
	}
	if initial.Size() > int64(max) {
		return nil, errRegularLimit
	}
	// os.Root.OpenFile resolves safe in-root symlinks itself; use the
	// pinned directory's descriptor and openat for strict terminal no-follow.
	dir, e := root.Open(".")
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	fd, e := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), name)
	if f == nil {
		_ = syscall.Close(fd)
		return nil, errNotRegular
	}
	defer f.Close()
	before, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !before.Mode().IsRegular() {
		return nil, errNotRegular
	}
	if !os.SameFile(initial, before) {
		return nil, errSourceChanged
	}
	if before.Size() > int64(max) {
		return nil, errRegularLimit
	}
	data, e := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if e != nil {
		return nil, e
	}
	if len(data) > max {
		return nil, errRegularLimit
	}
	after, e := f.Stat()
	if e != nil {
		return nil, e
	}
	current, e := root.Lstat(name)
	if e != nil {
		return nil, errSourceChanged
	}
	if !current.Mode().IsRegular() || !os.SameFile(before, after) || !os.SameFile(before, current) || before.Size() != int64(len(data)) || before.Size() != after.Size() || after.Size() != current.Size() || !before.ModTime().Equal(after.ModTime()) || !after.ModTime().Equal(current.ModTime()) {
		return nil, errSourceChanged
	}
	return data, nil
}

func validateSubscriptionPath(_ string) error   { return nil }
func validateSubscriptionRoot(_ *os.Root) error { return nil }
