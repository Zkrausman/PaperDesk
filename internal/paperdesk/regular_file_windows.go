//go:build windows

package paperdesk

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const safeRegularSubscriptionSupported = true

var ntdllPaperDesk = syscall.NewLazyDLL("ntdll.dll")
var ntCreateFilePaperDesk = ntdllPaperDesk.NewProc("NtCreateFile")
var ntStatusToErrorPaperDesk = ntdllPaperDesk.NewProc("RtlNtStatusToDosError")
var driveTypePaperDesk = kernel32PaperDesk.NewProc("GetDriveTypeW")
var finalPathPaperDesk = kernel32PaperDesk.NewProc("GetFinalPathNameByHandleW")

// Native structures for the documented user-mode NtCreateFile ABI.
// https://learn.microsoft.com/windows/win32/api/winternl/nf-winternl-ntcreatefile
type pdUnicodeString struct {
	Length, MaximumLength uint16
	Buffer                *uint16
}
type pdObjectAttributes struct {
	Length                          uint32
	RootDirectory                   syscall.Handle
	ObjectName                      *pdUnicodeString
	Attributes                      uint32
	SecurityDescriptor, SecurityQoS uintptr
}
type pdIOStatus struct {
	Status      uintptr
	Information uintptr
}

func validWindowsLeaf(name string) bool {
	if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.TrimRight(name, " .") != name || strings.ContainsAny(name, `<>:"/\|?*`) {
		return false
	}
	for _, r := range name {
		if r < 32 {
			return false
		}
	}
	stem := strings.ToUpper(strings.TrimSpace(strings.SplitN(name, ".", 2)[0]))
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$":
		return false
	}
	if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
		suffix := strings.TrimPrefix(strings.TrimPrefix(stem, "COM"), "LPT")
		if len([]rune(suffix)) == 1 && strings.Contains("123456789¹²³", suffix) {
			return false
		}
	}
	return true
}
func localWindowsVolume(path string) bool {
	// Reject UNC paths and raw device namespaces before any source open.
	if strings.HasPrefix(path, `\\?\`) {
		path = strings.TrimPrefix(path, `\\?\`)
	}
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(strings.ToUpper(path), `UNC\`) {
		return false
	}
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	p, e := syscall.UTF16PtrFromString(volume + `\`)
	if e != nil {
		return false
	}
	r, _, _ := driveTypePaperDesk.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	// DRIVE_REMOVABLE, DRIVE_FIXED, DRIVE_CDROM and DRIVE_RAMDISK.
	return r == 2 || r == 3 || r == 5 || r == 6
}
func validateSubscriptionPath(path string) error {
	if !localWindowsVolume(path) || !validWindowsLeaf(filepath.Base(path)) {
		return errors.New("select a regular ICS file on a local Windows drive")
	}
	return nil
}
func validateSubscriptionRoot(root *os.Root) error {
	dir, e := root.Open(".")
	if e != nil {
		return e
	}
	defer dir.Close()
	// Verify the resolved pinned parent is also on a local volume (not a
	// mapped network drive or a junction into a UNC location).
	buf := make([]uint16, 32768)
	n, _, _ := finalPathPaperDesk.Call(dir.Fd(), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0)
	runtime.KeepAlive(dir)
	if n == 0 || n >= uintptr(len(buf)) || !localWindowsVolume(syscall.UTF16ToString(buf[:int(n)])) {
		return errors.New("selected calendar parent is not a local Windows directory")
	}
	return nil
}
func openWindowsRegularAt(dir *os.File, name string) (*os.File, error) {
	utf, e := syscall.UTF16FromString(name)
	if e != nil || len(utf) > 32767 {
		return nil, errNotRegular
	}
	u := pdUnicodeString{Length: uint16((len(utf) - 1) * 2), MaximumLength: uint16(len(utf) * 2), Buffer: &utf[0]}
	a := pdObjectAttributes{RootDirectory: syscall.Handle(dir.Fd()), ObjectName: &u, Attributes: 0x40 /* OBJ_CASE_INSENSITIVE */}
	a.Length = uint32(unsafe.Sizeof(a))
	var h syscall.Handle
	var ios pdIOStatus
	const access = 0x00100081 // SYNCHRONIZE | FILE_READ_ATTRIBUTES | FILE_READ_DATA
	const fileOpen = 1
	const options = 0x00200000 | 0x40 | 0x20 // OPEN_REPARSE_POINT | NON_DIRECTORY_FILE | SYNCHRONOUS_IO_NONALERT
	status, _, _ := ntCreateFilePaperDesk.Call(uintptr(unsafe.Pointer(&h)), access, uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&ios)), 0, syscall.FILE_ATTRIBUTE_NORMAL, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, fileOpen, options, 0, 0)
	runtime.KeepAlive(dir)
	runtime.KeepAlive(utf)
	runtime.KeepAlive(u)
	runtime.KeepAlive(a)
	if int32(status) < 0 {
		code, _, _ := ntStatusToErrorPaperDesk.Call(uintptr(uint32(status)))
		return nil, syscall.Errno(code)
	}
	if h == 0 || h == syscall.InvalidHandle {
		return nil, errNotRegular
	}
	closeOnError := true
	defer func() {
		if closeOnError {
			_ = syscall.CloseHandle(h)
		}
	}()
	typ, e := syscall.GetFileType(h)
	if e != nil || typ != syscall.FILE_TYPE_DISK {
		return nil, errNotRegular
	}
	var info syscall.ByHandleFileInformation
	if e = syscall.GetFileInformationByHandle(h, &info); e != nil {
		return nil, e
	}
	// Reparse points, directories and devices are never read, even if the
	// selected entry changed between lstat and the relative open.
	if info.FileAttributes&(syscall.FILE_ATTRIBUTE_REPARSE_POINT|syscall.FILE_ATTRIBUTE_DIRECTORY|0x40 /* FILE_ATTRIBUTE_DEVICE */) != 0 {
		return nil, errNotRegular
	}
	f := os.NewFile(uintptr(h), name)
	if f == nil {
		return nil, errNotRegular
	}
	closeOnError = false
	return f, nil
}
func readRegularBounded(root *os.Root, name string, max int) ([]byte, error) {
	if !validWindowsLeaf(name) {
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
	dir, e := root.Open(".")
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	f, e := openWindowsRegularAt(dir, name)
	if e != nil {
		return nil, e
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
