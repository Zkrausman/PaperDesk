//go:build linux

package main

import (
	"errors"
	"regexp"
	"syscall"
	"time"
	"unsafe"
)

var serialPath = regexp.MustCompile(`^/dev/tty(USB|ACM)[0-9]{1,4}$`)
var errPort = errors.New("local serial I/O unavailable")

type linuxPort struct {
	fd       int
	previous syscall.Termios
}

func ioctl(fd int, op uintptr, arg unsafe.Pointer) error {
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), op, uintptr(arg))
	if e != 0 {
		return e
	}
	return nil
}
func openPort(path string) (port, error) {
	if !serialPath.MatchString(path) {
		return nil, errPort
	}
	fd, e := syscall.Open(path, syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if e != nil {
		return nil, errPort
	}
	ok := false
	defer func() {
		if !ok {
			syscall.Close(fd)
		}
	}()
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) != nil || st.Mode&syscall.S_IFMT != syscall.S_IFCHR {
		return nil, errPort
	}
	if ioctl(fd, syscall.TIOCEXCL, nil) != nil {
		return nil, errPort
	}
	var previous syscall.Termios
	if ioctl(fd, syscall.TCGETS, unsafe.Pointer(&previous)) != nil {
		return nil, errPort
	}
	mode := previous
	mode.Iflag = 0
	mode.Oflag = 0
	mode.Lflag = 0
	mode.Cflag = syscall.B115200 | syscall.CS8 | syscall.CREAD | syscall.CLOCAL
	mode.Cc[syscall.VMIN] = 0
	mode.Cc[syscall.VTIME] = 0
	if ioctl(fd, syscall.TCSETS, unsafe.Pointer(&mode)) != nil {
		return nil, errPort
	}
	// Linux tty TCFLSH, TCIFLUSH: discard only pending receive noise
	// on this explicitly selected exclusive port, not external files.
	if ioctl(fd, 0x540b, nil) != nil {
		_ = ioctl(fd, syscall.TCSETS, unsafe.Pointer(&previous))
		return nil, errPort
	}
	ok = true
	return &linuxPort{fd, previous}, nil
}
func (p *linuxPort) Close() error {
	_ = ioctl(p.fd, syscall.TCSETS, unsafe.Pointer(&p.previous))
	_ = ioctl(p.fd, syscall.TIOCNXCL, nil)
	return syscall.Close(p.fd)
}
func (p *linuxPort) transfer(b []byte, deadline time.Time, write bool) error {
	last := time.Now()
	for len(b) > 0 {
		if !time.Now().Before(deadline) || (write && time.Since(last) >= 15*time.Second) {
			return errPort
		}
		chunk := b
		if write && len(chunk) > 1024 {
			chunk = chunk[:1024]
		}
		var n int
		var e error
		if write {
			n, e = syscall.Write(p.fd, chunk)
		} else {
			n, e = syscall.Read(p.fd, chunk)
		}
		if n > 0 {
			b = b[n:]
			last = time.Now()
		}
		if e != nil && e != syscall.EAGAIN && e != syscall.EWOULDBLOCK && e != syscall.EINTR {
			return errPort
		}
		if n <= 0 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	return nil
}
func (p *linuxPort) ReadExact(b []byte, d time.Time) error  { return p.transfer(b, d, false) }
func (p *linuxPort) WriteExact(b []byte, d time.Time) error { return p.transfer(b, d, true) }
