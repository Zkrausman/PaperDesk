// Package provision is the local-only PDPV1 provisioning client protocol.
// No networking, device discovery, account data or implicit authorization.
package provision

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"paperdesk/internal/standalone"
)

const (
	helloBytes     = 36
	challengeBytes = 120
	requestBytes   = 48
	readyBytes     = 8
	resultBytes    = 48
	tagBytes       = sha256.Size
	minEnvelope    = 16 + 32 + 36 + 192020 + 100
	transferWindow = 8 * time.Minute
	messageWindow  = 15 * time.Second
)

var (
	ErrApproval       = errors.New("explicit owner approval required")
	ErrKey            = errors.New("invalid provisioning key")
	ErrAuthentication = errors.New("local device authentication failed")
	ErrUnavailable    = errors.New("device provisioning unavailable; check physical approval, storage and PSRAM")
	ErrBudget         = errors.New("device rejected package capacity")
	ErrGeneration     = errors.New("package generation must exceed device generation")
	ErrInvalid        = errors.New("device rejected package integrity or format")
	ErrInterrupted    = errors.New("local transfer interrupted before activation")
	ErrIndeterminate  = errors.New("activation result uncertain; inspect in a new physically approved session before retrying")
)

type Key [32]byte
type Link interface {
	ReadExact([]byte, time.Time) error
	WriteExact([]byte, time.Time) error
}
type Receipt struct {
	Protocol               string   `json:"protocol"`
	PackageSHA256          [32]byte `json:"-"`
	ActiveGeneration       uint64   `json:"activeGeneration"`
	PackageBytes           int      `json:"packageBytes"`
	AdvertisedFreeBytes    uint32   `json:"advertisedFreeBytes"`
	AdvertisedMaximumBytes uint32   `json:"advertisedMaximumBytes"`
}

type DeviceStatus struct {
	Protocol               string `json:"protocol"`
	ActiveGeneration       uint64 `json:"activeGeneration"`
	AdvertisedFreeBytes    uint32 `json:"advertisedFreeBytes"`
	AdvertisedMaximumBytes uint32 `json:"advertisedMaximumBytes"`
	AcceptingPackage       bool   `json:"acceptingPackage"`
	ActiveBundleSHA256     string `json:"activeBundleSHA256,omitempty"`
	ActiveScheduleSHA256   string `json:"activeScheduleSHA256,omitempty"`
}

func nonzero(b []byte) bool {
	var v byte
	for _, x := range b {
		v |= x
	}
	return v != 0
}
func mac(key Key, domain string, fragments ...[]byte) []byte {
	h := hmac.New(sha256.New, key[:])
	h.Write([]byte(domain))
	for _, f := range fragments {
		h.Write(f)
	}
	return h.Sum(nil)
}
func verify(key Key, domain string, got []byte, fragments ...[]byte) bool {
	return hmac.Equal(got, mac(key, domain, fragments...))
}
func status(code uint32) error {
	switch code {
	case 0:
		return nil
	case 1:
		return ErrInvalid
	case 2:
		return ErrBudget
	case 3:
		return ErrGeneration
	case 4:
		return ErrIndeterminate
	case 5:
		return ErrInterrupted
	default:
		return ErrAuthentication
	}
}

// Exchange accepts only a verified package and explicit approval, and sends
// data only after authenticating the device and its signed ready message.
// Caller must supply a local physical link with absolute deadline semantics.
func Exchange(link Link, key Key, raw []byte, approved bool) (Receipt, error) {
	return exchange(link, key, raw, approved, rand.Reader)
}
func exchange(link Link, key Key, raw []byte, approved bool, random io.Reader) (Receipt, error) {
	var receipt Receipt
	if !approved {
		return receipt, ErrApproval
	}
	if !nonzero(key[:]) {
		return receipt, ErrKey
	}
	if link == nil {
		return receipt, ErrUnavailable
	}
	verified, e := standalone.DecodePackage(raw)
	if e != nil {
		return receipt, ErrInvalid
	}
	// Copy a single immutable snapshot; the exact bytes validated and
	// hashed are the bytes transmitted, irrespective of caller mutation.
	payload := verified.PackageBytes()
	digest := sha256.Sum256(payload)
	hello, ch, device, e := handshake(link, key, random)
	if e != nil {
		return receipt, e
	}
	active, free, limit := device.ActiveGeneration, device.AdvertisedFreeBytes, device.AdvertisedMaximumBytes
	if !device.AcceptingPackage {
		return receipt, ErrUnavailable
	}
	if verified.Generation() <= active {
		return receipt, ErrGeneration
	}
	if uint64(len(payload)) > uint64(limit) || uint64(free) < uint64(len(payload)-16+standalone.FreeReserveBytes) {
		return receipt, ErrBudget
	}
	req := make([]byte, requestBytes+tagBytes)
	copy(req, "PDR1")
	binary.BigEndian.PutUint32(req[4:], uint32(len(payload)))
	binary.BigEndian.PutUint64(req[8:], verified.Generation())
	copy(req[16:48], digest[:])
	rq := req[:requestBytes]
	copy(req[requestBytes:], mac(key, "PaperDesk/PDPV1/request", hello, ch, rq))
	if e = link.WriteExact(req, time.Now().Add(messageWindow)); e != nil {
		return receipt, ErrInterrupted
	}
	ready := make([]byte, readyBytes+tagBytes)
	if e = link.ReadExact(ready, time.Now().Add(messageWindow)); e != nil {
		return receipt, ErrInterrupted
	}
	rd := ready[:readyBytes]
	if string(rd[:4]) != "PDY1" || !verify(key, "PaperDesk/PDPV1/ready", ready[readyBytes:], hello, ch, rq, rd) {
		return receipt, ErrAuthentication
	}
	if e = status(binary.BigEndian.Uint32(rd[4:])); e != nil {
		return receipt, e
	}
	// One absolute transfer deadline; local adapters also enforce bounded
	// I/O waits. No automatic retry after the authenticated ready.
	if e = link.WriteExact(payload, time.Now().Add(transferWindow)); e != nil {
		return receipt, ErrIndeterminate
	}
	result := make([]byte, resultBytes+tagBytes)
	// Full validation/checked flash staging may take longer than the UART
	// control exchange; no retry while the device may be committing.
	if e = link.ReadExact(result, time.Now().Add(90*time.Second)); e != nil {
		return receipt, ErrIndeterminate
	}
	rs := result[:resultBytes]
	if string(rs[:4]) != "PDF1" || !verify(key, "PaperDesk/PDPV1/result", result[resultBytes:], hello, ch, rq, rs) || !hmac.Equal(rs[16:48], digest[:]) {
		return receipt, ErrIndeterminate
	}
	if e = status(binary.BigEndian.Uint32(rs[4:])); e != nil {
		if errors.Is(e, ErrAuthentication) {
			return receipt, ErrIndeterminate
		}
		return receipt, e
	}
	if binary.BigEndian.Uint64(rs[8:]) != verified.Generation() {
		return receipt, ErrIndeterminate
	}
	return Receipt{"PDPV1", digest, verified.Generation(), len(payload), free, limit}, nil
}

func handshake(link Link, key Key, random io.Reader) ([]byte, []byte, DeviceStatus, error) {
	var device DeviceStatus
	hello := make([]byte, helloBytes)
	copy(hello, "PDH1")
	if _, e := io.ReadFull(random, hello[4:]); e != nil || !nonzero(hello[4:]) {
		return nil, nil, device, ErrAuthentication
	}
	if e := link.WriteExact(hello, time.Now().Add(messageWindow)); e != nil {
		return nil, nil, device, ErrInterrupted
	}
	challenge := make([]byte, challengeBytes+tagBytes)
	if e := link.ReadExact(challenge, time.Now().Add(messageWindow)); e != nil {
		return nil, nil, device, ErrInterrupted
	}
	ch := challenge[:challengeBytes]
	if string(ch[:4]) != "PDA1" || !nonzero(ch[4:36]) || !verify(key, "PaperDesk/PDPV1/challenge", challenge[challengeBytes:], hello, ch) {
		return nil, nil, device, ErrAuthentication
	}
	active := binary.BigEndian.Uint64(ch[36:])
	free := binary.BigEndian.Uint32(ch[44:])
	limit := binary.BigEndian.Uint32(ch[48:])
	flags := binary.BigEndian.Uint32(ch[52:])
	if flags > 1 || (flags == 0 && limit != 0) || (flags == 1 && (limit < minEnvelope || limit > standalone.MaxPackageBytes)) {
		return nil, nil, device, ErrAuthentication
	}
	device = DeviceStatus{Protocol: "PDPV1", ActiveGeneration: active, AdvertisedFreeBytes: free, AdvertisedMaximumBytes: limit, AcceptingPackage: flags == 1}
	if active == 0 {
		if nonzero(ch[56:120]) {
			return nil, nil, DeviceStatus{}, ErrAuthentication
		}
	} else {
		if !nonzero(ch[56:88]) || !nonzero(ch[88:120]) {
			return nil, nil, DeviceStatus{}, ErrAuthentication
		}
		device.ActiveBundleSHA256 = hex.EncodeToString(ch[56:88])
		device.ActiveScheduleSHA256 = hex.EncodeToString(ch[88:120])
	}
	return hello, ch, device, nil
}

// Inspect is a new physically approved authenticated status-only session.
// It never transmits package bytes or changes journal storage.
func Inspect(link Link, key Key, approved bool) (DeviceStatus, error) {
	if !approved {
		return DeviceStatus{}, ErrApproval
	}
	if !nonzero(key[:]) {
		return DeviceStatus{}, ErrKey
	}
	if link == nil {
		return DeviceStatus{}, ErrUnavailable
	}
	hello, ch, device, e := handshake(link, key, rand.Reader)
	if e != nil {
		return DeviceStatus{}, e
	}
	if !device.AcceptingPackage {
		return device, nil
	}
	req := make([]byte, requestBytes+tagBytes)
	copy(req, "PDI1")
	rq := req[:requestBytes]
	copy(req[requestBytes:], mac(key, "PaperDesk/PDPV1/request", hello, ch, rq))
	if e = link.WriteExact(req, time.Now().Add(messageWindow)); e != nil {
		return DeviceStatus{}, ErrInterrupted
	}
	ready := make([]byte, readyBytes+tagBytes)
	if e = link.ReadExact(ready, time.Now().Add(messageWindow)); e != nil {
		return DeviceStatus{}, ErrInterrupted
	}
	rd := ready[:readyBytes]
	if string(rd[:4]) != "PDY1" || binary.BigEndian.Uint32(rd[4:]) != 0 || !verify(key, "PaperDesk/PDPV1/ready", ready[readyBytes:], hello, ch, rq, rd) {
		return DeviceStatus{}, ErrAuthentication
	}
	return device, nil
}
