//go:build windows

package paperdesk

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var kernel32PaperDesk = syscall.NewLazyDLL("kernel32.dll")
var moveFileExPaperDesk = kernel32PaperDesk.NewProc("MoveFileExW")

func winExtendedPath(path string) (string, error) {
	p, e := filepath.Abs(path)
	if e != nil {
		return "", e
	}
	if strings.HasPrefix(p, `\\?\`) {
		return p, nil
	}
	if strings.HasPrefix(p, `\\.\`) {
		return "", fmt.Errorf("device paths are not supported")
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + strings.TrimPrefix(p, `\\`), nil
	}
	return `\\?\` + p, nil
}

// Same-directory temp-file replacement; no COPY_ALLOWED or delay flags.
// https://learn.microsoft.com/windows/win32/api/winbase/nf-winbase-movefileexw
func replacePersistedFile(from, to string) error {
	a, e := winExtendedPath(from)
	if e != nil {
		return e
	}
	b, e := winExtendedPath(to)
	if e != nil {
		return e
	}
	src, e := syscall.UTF16PtrFromString(a)
	if e != nil {
		return e
	}
	dst, e := syscall.UTF16PtrFromString(b)
	if e != nil {
		return e
	}
	const replaceExisting = 0x1
	const writeThrough = 0x8
	r, _, callErr := moveFileExPaperDesk.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)), replaceExisting|writeThrough)
	runtime.KeepAlive(src)
	runtime.KeepAlive(dst)
	if r == 0 {
		if callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("Windows write-through replace failed")
	}
	return nil
}

// Windows directory handles do not provide Unix directory fsync semantics.
// The closed temporary file has already been FlushFileBuffers'd through
// os.File.Sync; MoveFileExW's write-through replacement is the commit step.
func syncPersistedDirectory(_ string) error { return nil }
