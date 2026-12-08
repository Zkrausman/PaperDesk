//go:build linux || windows

package paperdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

const subZone = "America/New_York"

var subTime = time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC)

func subFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("testdata", name))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func replaceICS(t *testing.T, path string, data []byte) {
	t.Helper()
	f, e := os.CreateTemp(filepath.Dir(path), ".synthetic-export-*")
	if e != nil {
		t.Fatal(e)
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	if e = replacePersistedFile(f.Name(), path); e != nil {
		t.Fatal(e)
	}
}
func subRefresh(t *testing.T, s *CalendarStore, at time.Time) CalendarStatus {
	t.Helper()
	status, e := s.RefreshSubscription(at)
	if e != nil {
		t.Fatal(e)
	}
	return status
}
func subStatus(t *testing.T, s *CalendarStore, at time.Time) CalendarStatus {
	t.Helper()
	status, e := s.Status(at)
	if e != nil {
		t.Fatal(e)
	}
	return status
}
func subAgenda(t *testing.T, s *CalendarStore, date string, at time.Time) AgendaView {
	t.Helper()
	view, e := s.Agenda(date, at)
	if e != nil {
		t.Fatal(e)
	}
	return view
}
func readPrivate(t *testing.T, path string) []byte {
	t.Helper()
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return data
}
func checkStatusTime(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || !got.Equal(want) {
		t.Fatalf("time=%v, want %s", got, want)
	}
}
func TestSubscriptionReplaceAndNoUnchangedWrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "owner-selected.ics")
	before := subFixture(t, "subscription-before.ics")
	after := subFixture(t, "subscription-after.ics")
	replaceICS(t, source, before)
	manual := filepath.Join(root, "private", "calendar.json")
	store := NewCalendarStore(manual)
	if _, e := store.Import(before, subZone, subTime); e != nil {
		t.Fatal(e)
	}
	manualBytes := readPrivate(t, manual)
	if e := store.ConfigureSubscription(source, subZone, 5*time.Minute, subTime); e != nil {
		t.Fatal(e)
	}
	defer store.CloseSubscription()
	status := subStatus(t, store, subTime)
	if status.Source != "subscription" || !status.Available || status.Stale || status.Revision != 1 || status.Events != 4 {
		t.Fatal(status)
	}
	checkStatusTime(t, status.LastSuccessfulRefresh, subTime)
	first := subAgenda(t, store, "2026-12-08", subTime)
	if len(first.Items) != 4 || first.Source != "subscription" || first.Items[1].Title != "Morning focus" || first.Items[1].Start.Format("15:04") != "09:00" || first.Items[3].Title != "Gallery planning" {
		t.Fatal(first)
	}
	disk := filepath.Join(filepath.Dir(manual), "calendar-subscription.json")
	initialBytes := readPrivate(t, disk)
	initialInfo, e := os.Stat(disk)
	if e != nil {
		t.Fatal(e)
	}
	if !privateTestMode(initialInfo) {
		t.Fatal("snapshot not private", initialInfo.Mode())
	}
	sourceInfo, e := os.Stat(source)
	if e != nil {
		t.Fatal(e)
	}
	checked := subTime.Add(5 * time.Minute)
	status = subRefresh(t, store, checked)
	checkStatusTime(t, status.LastSuccessfulRefresh, checked)
	checkStatusTime(t, status.LastAttempt, checked)
	if status.Revision != 1 || status.ImportedAt != subTime || status.Stale {
		t.Fatal(status)
	}
	nextInfo, e := os.Stat(disk)
	if e != nil || !os.SameFile(initialInfo, nextInfo) || !initialInfo.ModTime().Equal(nextInfo.ModTime()) || !bytes.Equal(initialBytes, readPrivate(t, disk)) {
		t.Fatal("unchanged refresh wrote snapshot")
	}
	afterSource, e := os.Stat(source)
	if e != nil || !os.SameFile(sourceInfo, afterSource) || !sourceInfo.ModTime().Equal(afterSource.ModTime()) || !bytes.Equal(before, readPrivate(t, source)) {
		t.Fatal("source modified by reader")
	}
	if subStatus(t, store, checked.Add(10*time.Minute-time.Nanosecond)).Stale {
		t.Fatal("stale early")
	}
	if !subStatus(t, store, checked.Add(10*time.Minute)).Stale || !subStatus(t, store, checked.Add(-time.Second)).Stale {
		t.Fatal("stale boundary not enforced")
	}
	replaceICS(t, source, after)
	changedAt := subTime.Add(10 * time.Minute)
	status = subRefresh(t, store, changedAt)
	if status.Revision != 2 || status.Stale || status.Events != 5 {
		t.Fatal(status)
	}
	checkStatusTime(t, status.LastSuccessfulRefresh, changedAt)
	view := subAgenda(t, store, "2026-12-08", changedAt)
	if len(view.Items) != 4 || view.Items[1].Title != "Morning focus (moved)" || view.Items[1].Start.Format("15:04") != "10:15" || view.Items[2].Title != "Design review (updated)" || view.Items[2].Start.Format("15:04") != "12:00" || view.Items[3].Title != "Collect prototypes" {
		t.Fatalf("updates/deletions/exclusion not applied: %+v", view)
	}
	next := subAgenda(t, store, "2026-12-09", changedAt)
	if len(next.Items) != 1 || next.Items[0].Title != "Morning focus" || next.Items[0].Start.Format("15:04") != "09:00" {
		t.Fatal(next)
	}
	// A valid empty calendar removes every old event; absence is not a merge.
	replaceICS(t, source, []byte("BEGIN:VCALENDAR\nVERSION:2.0\nEND:VCALENDAR\n"))
	emptyAt := changedAt.Add(5 * time.Minute)
	status = subRefresh(t, store, emptyAt)
	if !status.Available || status.Stale || status.Events != 0 || status.Revision != 3 || len(subAgenda(t, store, "2026-12-08", emptyAt).Items) != 0 {
		t.Fatal(status)
	}
	if _, e = store.Import(before, subZone, emptyAt); !errors.Is(e, ErrLocalSubscriptionActive) {
		t.Fatal("manual import allowed in subscription mode", e)
	}
	if !bytes.Equal(manualBytes, readPrivate(t, manual)) {
		t.Fatal("manual snapshot overwritten")
	}
	manualStore := NewCalendarStore(manual)
	if st := subStatus(t, manualStore, emptyAt); st.Source != "manual" || st.Events != 4 {
		t.Fatal(st)
	}
}
func TestSubscriptionFailuresRecoveryAndRestart(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "selected.ics")
	manual := filepath.Join(root, "data", "calendar.json")
	before := subFixture(t, "subscription-before.ics")
	replaceICS(t, source, before)
	s := NewCalendarStore(manual)
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, subTime); e != nil {
		t.Fatal(e)
	}
	check := subTime.Add(5 * time.Minute)
	subRefresh(t, s, check)
	disk := filepath.Join(filepath.Dir(manual), "calendar-subscription.json")
	goodBytes := readPrivate(t, disk)
	goodInfo, _ := os.Stat(disk)
	verifyFailure := func(problem string, at time.Time) {
		t.Helper()
		st := subRefresh(t, s, at)
		if !st.Available || !st.Stale || st.Revision != 1 || st.RefreshProblem != problem {
			t.Fatalf("expected %s: %+v", problem, st)
		}
		checkStatusTime(t, st.LastSuccessfulRefresh, check)
		if !subAgenda(t, s, "2026-12-08", at).Stale || !bytes.Equal(goodBytes, readPrivate(t, disk)) {
			t.Fatal("last good snapshot lost")
		}
	}
	badInputs := [][]byte{[]byte("BEGIN:VCALENDAR\nVERSION:2.0\n"), []byte("BEGIN:VCALENDAR\nEND:VCALENDAR\n"), ics(vevent("UID:x\nDTSTART:20261208T090000Z\nRECURRENCE-ID:20261208T100000Z")), ics(vevent("UID:x\nDTSTART:20261208T090000Z\nRRULE:FREQ=MONTHLY")), ics(vevent("UID:x\nDTSTART:20261208T090000Z") + vevent("UID:x\nDTSTART:20261208T100000Z"))}
	for i, bad := range badInputs {
		replaceICS(t, source, bad)
		verifyFailure("invalid-ics", check.Add(time.Duration(i+1)*5*time.Minute))
	}
	replaceICS(t, source, make([]byte, MaxICSBytes+1))
	verifyFailure("source-too-large", check.Add(30*time.Minute))
	if e := os.Remove(source); e != nil {
		t.Fatal(e)
	}
	verifyFailure("source-unavailable", check.Add(35*time.Minute))
	other := filepath.Join(root, "different-local.ics")
	replaceICS(t, other, before)
	if e := os.Symlink(other, source); e != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(e)
		}
		t.Log("terminal symlink test unavailable without Windows developer-mode/privilege")
	} else {
		verifyFailure("source-not-regular", check.Add(40*time.Minute))
		if e = os.Remove(source); e != nil {
			t.Fatal(e)
		}
	}
	if makeSubscriptionFIFO(t, source) {
		verifyFailure("source-not-regular", check.Add(45*time.Minute))
		if e := os.Remove(source); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Mkdir(source, 0700); e != nil {
		t.Fatal(e)
	}
	verifyFailure("source-not-regular", check.Add(50*time.Minute))
	if e := os.Remove(source); e != nil {
		t.Fatal(e)
	}
	if e := s.CloseSubscription(); e != nil {
		t.Fatal(e)
	}
	s = NewCalendarStore(manual)
	restartAt := check.Add(time.Hour)
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, restartAt); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	status := subStatus(t, s, restartAt)
	if !status.Available || !status.Stale || !status.LastSuccessFromSaved || status.RefreshProblem != "source-unavailable" {
		t.Fatal(status)
	}
	checkStatusTime(t, status.LastSuccessfulRefresh, subTime)
	replaceICS(t, source, before)
	recovered := restartAt.Add(5 * time.Minute)
	status = subRefresh(t, s, recovered)
	if status.Stale || status.LastSuccessFromSaved || status.Revision != 1 || status.RefreshProblem != "" {
		t.Fatal(status)
	}
	checkStatusTime(t, status.LastSuccessfulRefresh, recovered)
	nowInfo, _ := os.Stat(disk)
	if !os.SameFile(goodInfo, nowInfo) || !bytes.Equal(goodBytes, readPrivate(t, disk)) {
		t.Fatal("recovery rewrote unchanged content")
	}
	// A different selected path or timezone cannot silently inherit this cache.
	for _, tc := range []struct{ path, zone string }{{filepath.Join(root, "another.ics"), subZone}, {source, "UTC"}} {
		if tc.path == source {
			if e := os.Remove(source); e != nil {
				t.Fatal(e)
			}
		}
		otherStore := NewCalendarStore(manual)
		if e := otherStore.ConfigureSubscription(tc.path, tc.zone, 5*time.Minute, recovered); e != nil {
			t.Fatal(e)
		}
		st := subStatus(t, otherStore, recovered)
		if st.Available || !st.Stale || st.LastSuccessfulRefresh != nil {
			t.Fatal("unrelated source used cache", st)
		}
		if _, e := otherStore.Agenda("2026-12-08", recovered); !errors.Is(e, ErrNoVerifiedCalendar) {
			t.Fatal(e)
		}
		_ = otherStore.CloseSubscription()
	}
}
func TestSubscriptionDSTAllDayAndMovedOccurrence(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "dst.ics")
	store := NewCalendarStore(filepath.Join(root, "calendar.json"))
	master := "UID:weekly\nDTSTART;TZID=America/New_York:20260301T090000\nDURATION:PT45M\nRRULE:FREQ=WEEKLY;COUNT=3;BYDAY=SU\nSUMMARY:Weekly focus"
	allDay := vevent("UID:allday\nDTSTART;VALUE=DATE:20260308\nDTEND;VALUE=DATE:20260309\nSUMMARY:All day")
	early := vevent("UID:previous\nDTSTART:20260308T043000Z\nSUMMARY:Previous evening")
	replaceICS(t, source, ics(vevent(master)+allDay+early))
	at := time.Date(2026, 3, 8, 12, 0, 0, 0, time.UTC)
	if e := store.ConfigureSubscription(source, subZone, 5*time.Minute, at); e != nil {
		t.Fatal(e)
	}
	defer store.CloseSubscription()
	view := subAgenda(t, store, "2026-03-08", at)
	if len(view.Items) != 2 || !view.Items[0].AllDay || view.Items[1].Start.Format("15:04 -0700") != "09:00 -0400" {
		t.Fatal(view)
	}
	moved := vevent("UID:moved\nDTSTART;TZID=America/New_York:20260308T103000\nDURATION:PT45M\nSUMMARY:Moved focus")
	replaceICS(t, source, ics(vevent(master+"\nEXDATE;TZID=America/New_York:20260308T090000")+allDay+early+moved))
	at = at.Add(5 * time.Minute)
	if st := subRefresh(t, store, at); st.Stale {
		t.Fatal(st)
	}
	view = subAgenda(t, store, "2026-03-08", at)
	if len(view.Items) != 2 || !view.Items[0].AllDay || view.Items[1].Title != "Moved focus" || view.Items[1].Start.Format("15:04 -0700") != "10:30 -0400" {
		t.Fatal(view)
	}
	if view = subAgenda(t, store, "2026-03-09", at); len(view.Items) != 0 {
		t.Fatal("all-day exclusive end", view)
	}
	if view = subAgenda(t, store, "2026-03-15", at); len(view.Items) != 1 || view.Items[0].Start.Format("15:04 -0700") != "09:00 -0400" {
		t.Fatal("series shifted", view)
	}
	if view = subAgenda(t, store, "2026-03-07", at); len(view.Items) != 1 || view.Items[0].Title != "Previous evening" {
		t.Fatal(view)
	}
}
func TestSubscriptionPeriodicLoopAndPrivacyRoutes(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "PRIVATE_SUBSCRIPTION_PATH.ics")
	before := subFixture(t, "subscription-before.ics")
	after := subFixture(t, "subscription-after.ics")
	replaceICS(t, source, before)
	content := NewLocalContent(filepath.Join(root, "private"))
	now := subTime
	content.now = func() time.Time { return now }
	s := content.Calendar
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, now); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	workspace, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	handler := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, workspace, content)
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if method == "POST" {
			req.Header.Set("Content-Type", "application/octet-stream")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}
	private := []string{source, "PRIVATE_SUBSCRIPTION_PATH", "sourceKey", "SYNTHETIC_PRIVATE_DESCRIPTION", "SYNTHETIC_PRIVATE_LOCATION", "synthetic-review", "BEGIN:VCALENDAR"}
	for _, route := range []string{"/api/calendar/status", "/api/content"} {
		w := request("GET", route, nil)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		for _, secret := range private {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("metadata exposed private source or ICS property")
			}
		}
		if !strings.Contains(w.Body.String(), `"source":"subscription"`) {
			t.Fatal(w.Body.String())
		}
	}
	w := request("GET", "/api/agenda?date=2026-12-08", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Design review") {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, secret := range private {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatal("agenda exposed hidden ICS property")
		}
	}
	if w = request("POST", "/api/calendar?zone=UTC&path=/another.ics", after); w.Code != http.StatusConflict {
		t.Fatal("browser replaced configured source", w.Code)
	}
	replaceICS(t, source, after)
	now = now.Add(5 * time.Minute)
	ticks := make(chan time.Time, 1)
	ticks <- now
	close(ticks)
	s.runSubscriptionTicks(context.Background(), ticks, func() time.Time { return now })
	if st := subStatus(t, s, now); st.Revision != 2 || st.Stale {
		t.Fatal(st)
	}
	scene := LegacyConfig().Scenes[0]
	scene.UseCalendar = true
	scene.CalendarDate = "2026-12-08"
	scene.Template = "mirror"
	frame, kind, e := content.Render(scene, 0)
	if e != nil || !strings.Contains(kind, "image/svg+xml") || !bytes.Contains(frame, []byte("Design review (updated)")) || bytes.Contains(frame, []byte("Gallery planning")) {
		t.Fatal("render did not update", e)
	}
	replaceICS(t, source, []byte("malformed PRIVATE_MARKER"))
	now = now.Add(5 * time.Minute)
	subRefresh(t, s, now)
	frame, _, e = content.Render(scene, 0)
	if e != nil || !bytes.Contains(frame, []byte("STALE LOCAL ICS")) || !bytes.Contains(frame, []byte("Design review (updated)")) {
		t.Fatal("stale preview lost", e)
	}
	w = request("GET", "/api/calendar/status", nil)
	if strings.Contains(w.Body.String(), "PRIVATE_MARKER") || strings.Contains(w.Body.String(), source) {
		t.Fatal("error leaked data")
	}
	var status CalendarStatus
	if e = json.Unmarshal(w.Body.Bytes(), &status); e != nil || status.RefreshProblem != "invalid-ics" {
		t.Fatal(status, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ticks = make(chan time.Time, 1)
	ticks <- now.Add(time.Minute)
	close(ticks)
	s.runSubscriptionTicks(ctx, ticks, func() time.Time { return now.Add(time.Minute) })
	checkStatusTime(t, subStatus(t, s, now).LastAttempt, now)
}
func TestSubscriptionConfigurationValidation(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		path, zone string
		interval   time.Duration
	}{{"https://example.invalid/private.ics", subZone, 5 * time.Minute}, {filepath.Join(root, "file.ics"), "", 5 * time.Minute}, {filepath.Join(root, "file.ics"), subZone, time.Second}, {filepath.Join(root, "file.ics"), subZone, 2 * time.Hour}, {filepath.Join(root, "file.txt"), subZone, 5 * time.Minute}} {
		s := NewCalendarStore(filepath.Join(root, "calendar.json"))
		if e := s.ConfigureSubscription(tc.path, tc.zone, tc.interval, subTime); e == nil || s.SubscriptionEnabled() {
			t.Fatal("invalid subscription configured")
		}
	}
}

func TestSubscriptionSaveFailureRetainsVerifiedData(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "selected.ics")
	before := subFixture(t, "subscription-before.ics")
	after := subFixture(t, "subscription-after.ics")
	replaceICS(t, source, before)
	s := NewCalendarStore(filepath.Join(root, "data", "calendar.json"))
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, subTime); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	disk := s.subscription.diskPath
	good := readPrivate(t, disk)
	blocked := filepath.Join(root, "destination-is-directory")
	if e := os.Mkdir(blocked, 0700); e != nil {
		t.Fatal(e)
	}
	s.subscription.diskPath = blocked
	replaceICS(t, source, after)
	at := subTime.Add(5 * time.Minute)
	st := subRefresh(t, s, at)
	if !st.Stale || st.Revision != 1 || st.RefreshProblem != "snapshot-save-failed" || !bytes.Equal(good, readPrivate(t, disk)) {
		t.Fatal(st)
	}
	if subAgenda(t, s, "2026-12-08", at).Items[3].Title != "Gallery planning" {
		t.Fatal("valid old frame was replaced")
	}
	s.subscription.diskPath = disk
	st = subRefresh(t, s, at.Add(5*time.Minute))
	if st.Stale || st.Revision != 2 || subAgenda(t, s, "2026-12-08", at.Add(5*time.Minute)).Items[3].Title != "Collect prototypes" {
		t.Fatal(st)
	}
}
func TestSubscriptionPinsSelectedParent(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "selected-parent")
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	source := filepath.Join(parent, "source.ics")
	replaceICS(t, source, subFixture(t, "subscription-before.ics"))
	s := NewCalendarStore(filepath.Join(root, "data", "calendar.json"))
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, subTime); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	if e := os.Rename(parent, filepath.Join(root, "old-parent")); e != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(e)
		}
		// Filesystems may reject moving a live directory handle; this prevents
		// redirection rather than weakening the pinned-root contract.
		if st := subRefresh(t, s, subTime.Add(5*time.Minute)); st.Revision != 1 || st.Stale {
			t.Fatal(st)
		}
		t.Log("Windows filesystem refused rename of pinned parent; no redirection occurred")
		return
	}
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	replaceICS(t, source, subFixture(t, "subscription-after.ics"))
	st := subRefresh(t, s, subTime.Add(5*time.Minute))
	if st.Revision != 1 || st.Stale {
		t.Fatal("did not stay on owner-selected directory handle", st)
	}
}

func TestSubscriptionConcurrentViewsAreComplete(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "selected.ics")
	replaceICS(t, source, subFixture(t, "subscription-before.ics"))
	s := NewCalendarStore(filepath.Join(root, "data", "calendar.json"))
	if e := s.ConfigureSubscription(source, subZone, 5*time.Minute, subTime); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	replaceICS(t, source, subFixture(t, "subscription-after.ics"))
	now := subTime.Add(5 * time.Minute)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < 20; i++ {
				v, e := s.Agenda("2026-12-08", now)
				if e != nil || len(v.Items) != 4 {
					t.Errorf("incomplete agenda %v %v", v, e)
					return
				}
				old := v.Items[1].Title == "Morning focus" && v.Items[2].Title == "Design review" && v.Items[3].Title == "Gallery planning"
				updated := v.Items[1].Title == "Morning focus (moved)" && v.Items[2].Title == "Design review (updated)" && v.Items[3].Title == "Collect prototypes"
				if !old && !updated {
					t.Errorf("mixed snapshot: %v", v)
					return
				}
				st, e := s.Status(now)
				if e != nil || !st.Available || (st.Revision != 1 && st.Revision != 2) {
					t.Errorf("invalid status %v %v", st, e)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		ticks := make(chan time.Time, 1)
		ticks <- now
		close(ticks)
		s.runSubscriptionTicks(context.Background(), ticks, func() time.Time { return now })
	}()
	close(start)
	wg.Wait()
	if st := subStatus(t, s, now); st.Revision != 2 || st.Stale {
		t.Fatal(st)
	}
}
