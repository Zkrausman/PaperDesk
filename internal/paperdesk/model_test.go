package paperdesk

import (
	"strings"
	"testing"
	"time"
)

func TestDeviceProfileMatchesE1002PreviewBounds(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Device.Width != 800 || cfg.Device.Height != 480 || cfg.Device.Processor != "ESP32-S3" || cfg.Device.PSRAMMiB != 8 || cfg.Device.FlashMiB != 32 {
		t.Fatalf("E1002 profile = %#v", cfg.Device)
	}
	if cfg.Device.PartialRefreshSupported {
		t.Fatal("E1002 full-color profile must not claim partial refresh")
	}
	if len(cfg.Device.Palette) != 6 {
		t.Fatalf("palette has %d inks, want 6", len(cfg.Device.Palette))
	}
	for _, scene := range cfg.Scenes {
		if err := ValidateScene(scene); err != nil {
			t.Errorf("default scene %q is invalid: %v", scene.ID, err)
		}
	}
}

func TestValidateSceneRejectsInvalidOrOversizedInputs(t *testing.T) {
	valid := DefaultConfig().Scenes[0]
	tests := []struct {
		name string
		edit func(*Scene)
		want string
	}{
		{"empty title", func(s *Scene) { s.Title = "  " }, "title cannot be empty"},
		{"control in title", func(s *Scene) { s.Title = "line one\nline two" }, "control characters"},
		{"overlong title", func(s *Scene) { s.Title = strings.Repeat("x", MaxTitleRunes+1) }, "48 characters or fewer"},
		{"invalid accent", func(s *Scene) { s.Accent = "#123456" }, "device palette"},
		{"black accent", func(s *Scene) { s.Accent = "#20201e" }, "red, yellow, green, or blue"},
		{"unknown widget", func(s *Scene) { s.Widgets = []string{"weather"} }, "unsupported widget"},
		{"duplicate widget", func(s *Scene) { s.Widgets = []string{"agenda", "agenda"} }, "duplicated"},
		{"no widgets", func(s *Scene) { s.Widgets = nil }, "choose between 1 and 3"},
		{"wrong page kind", func(s *Scene) { s.Kind = "gallery" }, "kind must match"},
		{"agenda widget on gallery", func(s *Scene) { s.ID = "gallery"; s.Kind = "gallery"; s.Widgets = []string{"gallery", "agenda"} }, "only the gallery widget"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scene := valid
			scene.Widgets = append([]string(nil), valid.Widgets...)
			tt.edit(&scene)
			if err := ValidateScene(scene); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateScene() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestValidateRotationEnforcesSafeFullRefreshSchedule(t *testing.T) {
	cfg := DefaultConfig()
	if err := ValidateRotation(cfg.Rotation, cfg.Scenes); err != nil {
		t.Fatalf("default rotation: %v", err)
	}
	bad := cfg.Rotation
	bad.IntervalMinutes = MinPageIntervalMinutes - 1
	if err := ValidateRotation(bad, cfg.Scenes); err == nil {
		t.Fatal("rotation under the five-minute floor was accepted")
	}
	bad = cfg.Rotation
	bad.FullRefreshOnly = false
	if err := ValidateRotation(bad, cfg.Scenes); err == nil {
		t.Fatal("partial-refresh rotation was accepted")
	}
	bad = cfg.Rotation
	bad.PhysicalUpdatesEnabled = true
	if err := ValidateRotation(bad, cfg.Scenes); err == nil {
		t.Fatal("physical updates were enabled without hardware")
	}
	bad = cfg.Rotation
	bad.PageIDs = []string{"agenda", "missing"}
	if err := ValidateRotation(bad, cfg.Scenes); err == nil {
		t.Fatal("rotation with an unknown page was accepted")
	}
}

func TestRefreshGateSerializesAndCoalescesFullFrames(t *testing.T) {
	start := time.Unix(1_000, 0)
	gate := NewRefreshGate(30 * time.Second)
	if got := gate.Request(start); got != RefreshStarted {
		t.Fatalf("first Request() = %q", got)
	}
	if got := gate.Request(start.Add(time.Second)); got != RefreshCoalesced {
		t.Fatalf("busy Request() = %q", got)
	}
	if got := gate.Request(start.Add(2 * time.Second)); got != RefreshCoalesced {
		t.Fatalf("second busy Request() = %q", got)
	}
	if pending := gate.Complete(start.Add(3 * time.Second)); !pending {
		t.Fatal("completion lost the pending latest frame")
	}
	if gate.StartQueued(start.Add(32 * time.Second)) {
		t.Fatal("pending full frame started before the cooldown elapsed")
	}
	if !gate.StartQueued(start.Add(33 * time.Second)) {
		t.Fatal("pending full frame did not start after the cooldown")
	}
	if gate.Complete(start.Add(34 * time.Second)) {
		t.Fatal("unexpected extra frame remained queued")
	}
}
