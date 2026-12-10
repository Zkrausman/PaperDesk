//go:build windows

package main

import (
	"errors"
	"regexp"
	"syscall"
	"time"
	"unsafe"
)

var serialPath = regexp.MustCompile(`^COM[1-9][0-9]{0,3}$`)
var errPort = errors.New("local serial I/O unavailable")
var kernel = syscall.NewLazyDLL("kernel32.dll")
var getCommState = kernel.NewProc("GetCommState")
var setCommState = kernel.NewProc("SetCommState")
var getCommTimeouts = kernel.NewProc("GetCommTimeouts")
var setCommTimeouts = kernel.NewProc("SetCommTimeouts")
var purgeComm = kernel.NewProc("PurgeComm")

// Win32 DCB and COMMTIMEOUTS fixed ABI (Windows x64 target).
type dcb struct {
	Length, Baud, Flags                            uint32
	Reserved, XonLimit, XoffLimit                  uint16
	ByteSize, Parity, StopBits                     uint8
	XonChar, XoffChar, ErrorChar, EofChar, EvtChar int8
	Reserved1                                      uint16
}
type timeouts struct{ ReadInterval, ReadMultiplier, ReadConstant, WriteMultiplier, WriteConstant uint32 }
type windowsPort struct {
	h           syscall.Handle
	previous    dcb
	oldTimeouts timeouts
}

func call(proc *syscall.LazyProc, h syscall.Handle, arg unsafe.Pointer) bool {
	r, _, _ := proc.Call(uintptr(h), uintptr(arg))
	return r != 0
}
func purgeRX(h syscall.Handle) bool { r, _, _ := purgeComm.Call(uintptr(h), 8); return r != 0 }
func openPort(name string) (port, error) {
	if !serialPath.MatchString(name) {
		return nil, errPort
	}
	path, e := syscall.UTF16PtrFromString(`\\.\` + name)
	if e != nil {
		return nil, errPort
	}
	h, e := syscall.CreateFile(path, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_EXISTING, 0, 0)
	if e != nil {
		return nil, errPort
	}
	ok := false
	defer func() {
		if !ok {
			syscall.CloseHandle(h)
		}
	}()
	old := dcb{Length: uint32(unsafe.Sizeof(dcb{}))}
	var oldTimes timeouts
	if old.Length != 28 || !call(getCommState, h, unsafe.Pointer(&old)) || !call(getCommTimeouts, h, unsafe.Pointer(&oldTimes)) {
		return nil, errPort
	}
	mode := old
	mode.Baud = 115200
	mode.Flags = 1
	mode.ByteSize = 8
	mode.Parity = 0
	mode.StopBits = 0
	// Synchronous calls are bounded by the OS's 250 ms timeouts.
	times := timeouts{ReadInterval: 50, ReadConstant: 250, WriteConstant: 250}
	if !call(setCommState, h, unsafe.Pointer(&mode)) {
		return nil, errPort
	}
	if !call(setCommTimeouts, h, unsafe.Pointer(&times)) || !purgeRX(h) {
		_ = call(setCommState, h, unsafe.Pointer(&old))
		_ = call(setCommTimeouts, h, unsafe.Pointer(&oldTimes))
		return nil, errPort
	}
	ok = true
	return &windowsPort{h, old, oldTimes}, nil
}
func (p *windowsPort) Close() error {
	_ = call(setCommState, p.h, unsafe.Pointer(&p.previous))
	_ = call(setCommTimeouts, p.h, unsafe.Pointer(&p.oldTimeouts))
	return syscall.CloseHandle(p.h)
}
func (p *windowsPort) transfer(b []byte, deadline time.Time, write bool) error {
	last := time.Now()
	for len(b) > 0 {
		if !time.Now().Before(deadline) || (write && time.Since(last) >= 15*time.Second) {
			return errPort
		}
		chunk := b
		if len(chunk) > 1024 {
			chunk = chunk[:1024]
		}
		var n uint32
		var e error
		if write {
			e = syscall.WriteFile(p.h, chunk, &n, nil)
		} else {
			e = syscall.ReadFile(p.h, chunk, &n, nil)
		}
		if e != nil || n > uint32(len(chunk)) {
			return errPort
		}
		if n > 0 {
			b = b[n:]
			last = time.Now()
		} else {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return nil
}
func (p *windowsPort) ReadExact(b []byte, d time.Time) error  { return p.transfer(b, d, false) }
func (p *windowsPort) WriteExact(b []byte, d time.Time) error { return p.transfer(b, d, true) }
