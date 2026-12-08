package paperdesk

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestAdaptivePriorityOvernightAndDST(t *testing.T) {
	ids := []string{"breakfast", "quiet", "fallback"}
	a := AdaptiveSchedule{Zone: "America/New_York", Fallback: "fallback", Rules: []SceneRule{
		{PageID: "breakfast", Mode: "time", Days: 1 << 5, Start: 22 * 60, End: 6 * 60},
		{PageID: "quiet", Mode: "time", Days: 127, Start: 0, End: 360},
	}}
	for _, tc := range []struct{ value, want string }{
		{"2026-12-04T22:00:00-05:00", "breakfast"},
		{"2026-12-05T05:59:00-05:00", "breakfast"},
		{"2026-12-05T06:00:00-05:00", "fallback"},
		{"2026-12-06T04:00:00-05:00", "quiet"},
		{"2026-11-01T01:30:00-04:00", "quiet"},
		{"2026-11-01T01:30:00-05:00", "quiet"},
	} {
		at, e := time.Parse(time.RFC3339, tc.value)
		if e != nil {
			t.Fatal(e)
		}
		got, e := SelectAdaptive(a, ids, OfficeProfile{}, at)
		if e != nil || got.PageID != tc.want {
			t.Errorf("%s: %+v %v", tc.value, got, e)
		}
	}
}
func TestAdaptiveDaylightPolarAndFallback(t *testing.T) {
	ids := []string{"day", "night", "fallback"}
	a := AdaptiveSchedule{Zone: "office", Fallback: "fallback", Rules: []SceneRule{{PageID: "day", Mode: "daylight", Days: 127}, {PageID: "night", Mode: "dark", Days: 127}}}
	p := OfficeProfile{Version: 1, Configured: true, City: "Generic test point", Latitude: 78, Longitude: 15, Zone: "UTC", WeatherProvider: "manual"}
	for _, tc := range []struct {
		when string
		want string
	}{{"2026-06-21T00:00:00Z", "day"}, {"2026-12-21T12:00:00Z", "night"}} {
		at, _ := time.Parse(time.RFC3339, tc.when)
		got, e := SelectAdaptive(a, ids, p, at)
		if e != nil || got.PageID != tc.want {
			t.Fatalf("%+v %v", got, e)
		}
	}
	got, e := SelectAdaptive(a, ids, OfficeProfile{}, time.Now())
	if e != nil || got.PageID != "fallback" || got.Daylight != "unknown" || got.Reason != "office-location-required" {
		t.Fatalf("%+v %v", got, e)
	}
	a.Zone = "UTC"
	got, e = SelectAdaptive(a, ids, OfficeProfile{}, time.Now())
	if e != nil || got.PageID != "fallback" {
		t.Fatalf("%+v %v", got, e)
	}
	a.Rules[0].Days = 0
	if _, e = SelectAdaptive(a, ids, p, time.Now()); e == nil {
		t.Fatal("zero days accepted")
	}
}
func TestAdaptiveMigrationAndStoreIsolation(t *testing.T) {
	s, e := OpenWorkspace(filepath.Join(t.TempDir(), "w.json"))
	if e != nil {
		t.Fatal(e)
	}
	w := s.Get()
	w.Version = 6
	b, _ := json.Marshal(w)
	old, e := DecodeWorkspace(bytes.NewReader(b))
	if e != nil || old.Rotation.Adaptive != nil || old.Version != WorkspaceVersion {
		t.Fatalf("migration %v", e)
	}
	w.Version = WorkspaceVersion
	w.Rotation.Adaptive = &AdaptiveSchedule{Zone: "UTC", Fallback: w.Rotation.PageIDs[0], Rules: []SceneRule{{PageID: w.Rotation.PageIDs[1], Mode: "time", Days: 127, Start: 480, End: 720}}}
	saved, e := s.Save(w)
	if e != nil {
		t.Fatal(e)
	}
	saved.Rotation.Adaptive.Rules[0].PageID = "mutated"
	if s.Get().Rotation.Adaptive.Rules[0].PageID != w.Rotation.PageIDs[1] {
		t.Fatal("adaptive model aliased")
	}
	w.Rotation.Adaptive.Fallback = "unknown"
	if ValidateWorkspace(w) == nil {
		t.Fatal("unknown fallback accepted")
	}
}
