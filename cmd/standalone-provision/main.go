// standalone-provision transfers an explicitly selected timeless PDP1 package
// over an owner-selected local serial port. No discovery, listener or network.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"

	"paperdesk/internal/paperdesk"
	"paperdesk/internal/provision"
	"paperdesk/internal/standalone"
)

type port interface {
	provision.Link
	Close() error
}
type opener func(string) (port, error)

func readKey(path string) (provision.Key, error) {
	var key provision.Key
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() < 64 || info.Size() > 66 || (runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0) {
		return key, provision.ErrKey
	}
	raw, e := paperdesk.ReadLocalDeviceArtifact(path, 66)
	if e != nil {
		return key, provision.ErrKey
	}
	defer clear(raw)
	n := len(raw)
	if n >= 1 && raw[n-1] == '\n' {
		n--
		if n >= 1 && raw[n-1] == '\r' {
			n--
		}
	}
	if n != 64 {
		return key, provision.ErrKey
	}
	if got, e := hex.Decode(key[:], raw[:n]); e != nil || got != 32 {
		clear(key[:])
		return key, provision.ErrKey
	}
	var nonzero byte
	for _, x := range key {
		nonzero |= x
	}
	if nonzero == 0 {
		return key, provision.ErrKey
	}
	return key, nil
}
func run(args []string, stdout, stderr io.Writer, open opener) error {
	fs := flag.NewFlagSet("standalone-provision", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	device := fs.String("port", "", "explicit local serial port (Linux /dev/ttyUSBn or /dev/ttyACMn; Windows COMn)")
	keyFile := fs.String("key-file", "", "private file containing exactly 64 hex characters")
	packageFile := fs.String("package", "", "explicit locally verified PDP1 package")
	inspect := fs.Bool("inspect", false, "authenticated status only; do not send or activate a package")
	confirm := fs.Bool("confirm", false, "approve this one local physical session")
	if e := fs.Parse(args); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			fs.SetOutput(stderr)
			fs.Usage()
			return e
		}
		return errors.New("invalid command flags; run with -help")
	}
	if fs.NArg() != 0 || *device == "" || *keyFile == "" || (*inspect == (*packageFile != "")) {
		return errors.New("select -port, -key-file, and exactly one of -package or -inspect")
	}
	if !*confirm {
		return provision.ErrApproval
	}
	key, e := readKey(*keyFile)
	if e != nil {
		return e
	}
	defer clear(key[:])
	var raw []byte
	if !*inspect {
		raw, e = paperdesk.ReadLocalDeviceArtifact(*packageFile, standalone.MaxPackageBytes)
		if e != nil {
			return provision.ErrInvalid
		}
		if _, e = standalone.DecodePackage(raw); e != nil {
			return provision.ErrInvalid
		}
	}
	conn, e := open(*device)
	if e != nil {
		return errors.New("could not open selected local serial port; check port, permissions and close other monitors")
	}
	defer conn.Close()
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if *inspect {
		status, e := provision.Inspect(conn, key, true)
		if e != nil {
			return e
		}
		return enc.Encode(status)
	}
	receipt, e := provision.Exchange(conn, key, raw, true)
	if e != nil {
		return e
	}
	return enc.Encode(struct {
		provision.Receipt
		Digest string `json:"packageSHA256"`
	}{receipt, hex.EncodeToString(receipt.PackageSHA256[:])})
}
func main() {
	if e := run(os.Args[1:], os.Stdout, os.Stderr, openPort); e != nil {
		if errors.Is(e, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "standalone-provision:", e)
		os.Exit(1)
	}
}
