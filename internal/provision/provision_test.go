package provision

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"paperdesk/internal/paperdesk"
	"paperdesk/internal/standalone"
)

func fixture(t *testing.T, g uint64) []byte {
	t.Helper()
	f := paperdesk.StorageClearFrame()
	p, e := standalone.Build(g, 1796774400, []standalone.Scene{{Frame: f, DwellMinutes: 10}, {Frame: f, DwellMinutes: 10}}, f)
	if e != nil {
		t.Fatal(e)
	}
	return p.PackageBytes()
}
func testKey() Key {
	var key Key
	for i := range key {
		key[i] = byte(i + 1)
	}
	return key
}

type scripted struct {
	t              *testing.T
	key            Key
	payload        []byte
	active         uint64
	free, limit    uint32
	flags          uint32
	fault          string
	hello, ch, req []byte
	writes, reads  int
	transmitted    bool
}

func newScript(t *testing.T, payload []byte) *scripted {
	return &scripted{t: t, key: testKey(), payload: payload, free: 16 << 20, limit: standalone.MaxPackageBytes, flags: 1}
}
func (s *scripted) WriteExact(b []byte, d time.Time) error {
	s.t.Helper()
	if !d.After(time.Now()) {
		s.t.Fatal("no deadline")
	}
	s.writes++
	switch s.writes {
	case 1:
		if len(b) != helloBytes || string(b[:4]) != "PDH1" {
			s.t.Fatal("bad hello")
		}
		s.hello = bytes.Clone(b)
	case 2:
		if len(b) != requestBytes+tagBytes || !verify(s.key, "PaperDesk/PDPV1/request", b[requestBytes:], s.hello, s.ch, b[:requestBytes]) {
			s.t.Fatal("wrong request tag")
		}
		s.req = bytes.Clone(b[:requestBytes])
		if string(b[:4]) == "PDI1" {
			if nonzero(b[4:requestBytes]) {
				s.t.Fatal("inspect fields")
			}
			return nil
		}
		if string(b[:4]) != "PDR1" || int(binary.BigEndian.Uint32(b[4:])) != len(s.payload) {
			s.t.Fatal("bad request")
		}
		digest := sha256.Sum256(s.payload)
		if !bytes.Equal(b[16:48], digest[:]) {
			s.t.Fatal("wrong payload digest")
		}
	case 3:
		if !bytes.Equal(b, s.payload) {
			s.t.Fatal("payload was not immutable verified bytes")
		}
		s.transmitted = true
		if s.fault == "write interrupted" {
			return errors.New("fixture disconnect")
		}
	default:
		s.t.Fatal("unexpected retry")
	}
	return nil
}
func (s *scripted) ReadExact(b []byte, d time.Time) error {
	s.t.Helper()
	if !d.After(time.Now()) {
		s.t.Fatal("no deadline")
	}
	s.reads++
	switch s.reads {
	case 1:
		ch := make([]byte, challengeBytes)
		copy(ch, "PDA1")
		for i := 4; i < 36; i++ {
			ch[i] = byte(i + 90)
		}
		binary.BigEndian.PutUint64(ch[36:], s.active)
		binary.BigEndian.PutUint32(ch[44:], s.free)
		binary.BigEndian.PutUint32(ch[48:], s.limit)
		binary.BigEndian.PutUint32(ch[52:], s.flags)
		if s.active != 0 {
			for i := 56; i < 120; i++ {
				ch[i] = byte(i)
			}
		}
		s.ch = ch
		copy(b, ch)
		copy(b[challengeBytes:], mac(s.key, "PaperDesk/PDPV1/challenge", s.hello, ch))
		if s.fault == "wrong challenge" {
			b[len(b)-1] ^= 1
		}
	case 2:
		r := make([]byte, readyBytes)
		copy(r, "PDY1")
		if s.fault == "budget ready" {
			binary.BigEndian.PutUint32(r[4:], 2)
		}
		copy(b, r)
		copy(b[readyBytes:], mac(s.key, "PaperDesk/PDPV1/ready", s.hello, s.ch, s.req, r))
		if s.fault == "wrong ready" {
			b[len(b)-1] ^= 1
		}
	case 3:
		if !s.transmitted {
			s.t.Fatal("result before body")
		}
		if s.fault == "lost result" {
			return errors.New("fixture disconnect")
		}
		r := make([]byte, resultBytes)
		copy(r, "PDF1")
		gen := binary.BigEndian.Uint64(s.req[8:])
		if s.fault == "wrong generation" {
			gen++
		}
		binary.BigEndian.PutUint64(r[8:], gen)
		copy(r[16:], s.req[16:48])
		if s.fault == "wrong digest" {
			r[16] ^= 1
		}
		if s.fault == "ambiguous commit" {
			binary.BigEndian.PutUint32(r[4:], 4)
		}
		copy(b, r)
		copy(b[resultBytes:], mac(s.key, "PaperDesk/PDPV1/result", s.hello, s.ch, s.req, r))
		if s.fault == "bad result tag" {
			b[len(b)-1] ^= 1
		}
	default:
		s.t.Fatal("unexpected retry")
	}
	return nil
}
func TestProtocolApprovalAuthenticationBudgetAndReceipt(t *testing.T) {
	raw := fixture(t, 2)
	for _, tc := range []struct {
		name string
		edit func(*scripted)
		want error
		sent bool
	}{
		{"success", func(s *scripted) { s.active = 1 }, nil, true},
		{"wrong challenge", func(s *scripted) { s.fault = "wrong challenge" }, ErrAuthentication, false},
		{"blocked", func(s *scripted) { s.limit = 0; s.flags = 0 }, ErrUnavailable, false},
		{"capacity", func(s *scripted) { s.limit = uint32(len(raw) - 1) }, ErrBudget, false},
		{"free reserve", func(s *scripted) { s.free = uint32(len(raw) - 16 + standalone.FreeReserveBytes - 1) }, ErrBudget, false},
		{"generation", func(s *scripted) { s.active = 2 }, ErrGeneration, false},
		{"ready refusal", func(s *scripted) { s.fault = "budget ready" }, ErrBudget, false},
		{"wrong ready", func(s *scripted) { s.fault = "wrong ready" }, ErrAuthentication, false},
		{"write interruption", func(s *scripted) { s.fault = "write interrupted" }, ErrIndeterminate, true},
		{"lost result", func(s *scripted) { s.fault = "lost result" }, ErrIndeterminate, true},
		{"bad result tag", func(s *scripted) { s.fault = "bad result tag" }, ErrIndeterminate, true},
		{"wrong generation", func(s *scripted) { s.fault = "wrong generation" }, ErrIndeterminate, true},
		{"wrong digest", func(s *scripted) { s.fault = "wrong digest" }, ErrIndeterminate, true},
		{"ambiguous commit", func(s *scripted) { s.fault = "ambiguous commit" }, ErrIndeterminate, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t, raw)
			tc.edit(s)
			r, e := exchange(s, testKey(), raw, true, bytes.NewReader(bytes.Repeat([]byte{9}, 32)))
			if !errors.Is(e, tc.want) || s.transmitted != tc.sent {
				t.Fatalf("got %v transmitted=%v", e, s.transmitted)
			}
			if e == nil && (r.ActiveGeneration != 2 || r.PackageSHA256 != sha256.Sum256(raw) || r.PackageBytes != len(raw)) {
				t.Fatal("bad receipt")
			}
		})
	}
	s := newScript(t, raw)
	for _, tc := range []struct {
		approved bool
		key      Key
		raw      []byte
		want     error
	}{{false, testKey(), raw, ErrApproval}, {true, Key{}, raw, ErrKey}, {true, testKey(), []byte("bad"), ErrInvalid}} {
		_, e := Exchange(s, tc.key, tc.raw, tc.approved)
		if !errors.Is(e, tc.want) || s.writes != 0 {
			t.Fatal("preflight touched local link", e)
		}
	}
}
func TestAuthenticatedInspectNoPayload(t *testing.T) {
	for _, blocked := range []bool{false, true} {
		s := newScript(t, nil)
		s.active = 7
		if blocked {
			s.flags = 0
			s.limit = 0
		}
		r, e := Inspect(s, testKey(), true)
		if e != nil || r.ActiveGeneration != 7 || r.AcceptingPackage == blocked || len(r.ActiveBundleSHA256) != 64 || len(r.ActiveScheduleSHA256) != 64 || s.transmitted {
			t.Fatal(r, e)
		}
		if blocked && s.writes != 1 || !blocked && s.writes != 2 {
			t.Fatal("wrong status session sequence")
		}
	}
}
