package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"paperdesk/internal/paperdesk"
)

func TestFeedOfflineCheck(t *testing.T) {
	dir := t.TempDir()
	frame := filepath.Join(dir, "sample.pdk")
	tokenFile := filepath.Join(dir, "private-token-name")
	token := strings.Repeat("s", 32)
	if err := paperdesk.PublishFrame(frame, paperdesk.StorageClearFrame()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenFile, []byte(token+"\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
		fail bool
	}{
		{"loopback", []string{"-frame", frame}, "loopback only", false},
		{"LAN", []string{"-addr", "192.168.51.2:8081", "-frame", frame, "-token-file", tokenFile}, "no listener", false},
		{"missing token", []string{"-addr", "192.168.51.2:8081", "-frame", frame}, "-token-file", true},
		{"missing token file", []string{"-frame", frame, "-token-file", tokenFile + ".missing"}, "token file not found", true},
		{"directory token", []string{"-frame", frame, "-token-file", dir}, "regular", true},
		{"missing frame", []string{"-frame", frame + ".missing"}, "frame 1", true},
		{"second frame invalid", []string{"-frame", frame, "-frame", tokenFile}, "frame 2", true},
		{"invalid port", []string{"-addr", "192.168.51.2:0", "-frame", frame}, "port", true},
		{"invalid interval", []string{"-interval", "4", "-frame", frame}, "5–1440", true},
		{"malformed args", []string{"-interval", token}, "invalid command", true},
		{"unexpected positional", []string{token}, "unexpected positional", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := runFeed(append([]string{"-check"}, tc.args...), &out)
			if (err != nil) != tc.fail {
				t.Fatalf("error=%v; output=%s", err, out.String())
			}
			message := out.String()
			if err != nil {
				message += err.Error()
			}
			if !strings.Contains(message, tc.want) {
				t.Fatalf("wanted %q, got %q", tc.want, message)
			}
			for _, sensitive := range []string{token, tokenFile, frame, dir} {
				if strings.Contains(message, sensitive) {
					t.Fatal("private value leaked")
				}
			}
		})
	}
	if err := os.WriteFile(tokenFile, []byte(token+"!"), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := runFeed([]string{"-check", "-frame", frame, "-token-file", tokenFile}, &out)
	if err == nil || !strings.Contains(err.Error(), "32–128") || strings.Contains(err.Error(), token) {
		t.Fatal("invalid token not safely diagnosed")
	}
}
