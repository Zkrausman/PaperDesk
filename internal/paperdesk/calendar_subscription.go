package paperdesk

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const DefaultCalendarRefresh = 5 * time.Minute
const MinCalendarRefresh = time.Minute
const MaxCalendarRefresh = time.Hour

var ErrLocalSubscriptionActive = errors.New("local ICS subscription is selected at startup; restart without subscription to use manual imports")
var ErrNoVerifiedCalendar = errors.New("local ICS subscription has no verified snapshot")

// A subscription is fixed at startup. The directory handle is pinned and the
// caller's path is never accepted from, or returned to, an HTTP client.
type localCalendarSubscription struct {
	root                            *os.Root
	name, sourceKey, zone, diskPath string
	interval                        time.Duration
	snapshot                        *CalendarSnapshot
	events                          []event
	revision                        uint64
	lastAttempt, lastSuccess        time.Time
	successFromSaved                bool
	problem                         string
}
type subscriptionDisk struct {
	SourceKey string `json:"sourceKey"`
	Revision  uint64 `json:"revision"`
	CalendarSnapshot
}

// ConfigureSubscription selects a single local ICS file. A missing or invalid
// source is a refresh failure (not a startup failure); any matching durable
// snapshot remains available and stale. The manual snapshot stays separate.
func (s *CalendarStore) ConfigureSubscription(path, zone string, interval time.Duration, now time.Time) error {
	if !safeRegularSubscriptionSupported {
		return errors.New("safe local ICS subscriptions are unavailable on this platform")
	}
	if path == "" || strings.Contains(path, "://") || !strings.EqualFold(filepath.Ext(path), ".ics") {
		return errors.New("calendar subscription requires an explicitly selected .ics file")
	}
	if _, e := calendarZone(zone); e != nil {
		return errors.New("calendar subscription requires a valid explicit IANA timezone")
	}
	if interval < MinCalendarRefresh || interval > MaxCalendarRefresh {
		return errors.New("calendar refresh interval must be between 1 minute and 1 hour")
	}
	absolute, e := filepath.Abs(path)
	if e != nil {
		return errors.New("cannot resolve selected calendar path")
	}
	if e := validateSubscriptionPath(absolute); e != nil {
		return e
	}
	root, e := os.OpenRoot(filepath.Dir(absolute))
	if e != nil {
		return errors.New("cannot open selected calendar's parent directory")
	}
	if e := validateSubscriptionRoot(root); e != nil {
		_ = root.Close()
		return e
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(absolute+"\x00"+zone)))
	sub := &localCalendarSubscription{root: root, name: filepath.Base(absolute), sourceKey: key, zone: zone, diskPath: filepath.Join(filepath.Dir(s.path), "calendar-subscription.json"), interval: interval}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription != nil {
		_ = root.Close()
		return errors.New("calendar subscription already configured")
	}
	sub.loadSaved()
	s.subscription = sub
	sub.refresh(now)
	return nil
}
func (s *CalendarStore) SubscriptionEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.subscription != nil
}

// CloseSubscription releases the pinned directory after its refresh loop stops.
func (s *CalendarStore) CloseSubscription() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription == nil {
		return nil
	}
	err := s.subscription.root.Close()
	s.subscription = nil
	return err
}
func (s *CalendarStore) RefreshSubscription(now time.Time) (CalendarStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription == nil {
		return CalendarStatus{}, errors.New("no local ICS subscription configured")
	}
	s.subscription.refresh(now)
	return s.subscription.status(now), nil
}
func (s *CalendarStore) RunSubscription(ctx context.Context) {
	s.mu.Lock()
	sub := s.subscription
	s.mu.Unlock()
	if sub == nil {
		return
	}
	ticker := time.NewTicker(sub.interval)
	defer ticker.Stop()
	s.runSubscriptionTicks(ctx, ticker.C, time.Now)
}
func (s *CalendarStore) runSubscriptionTicks(ctx context.Context, ticks <-chan time.Time, now func() time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-ticks:
			if !ok || ctx.Err() != nil {
				return
			}
			_, _ = s.RefreshSubscription(now())
		}
	}
}

func (sub *localCalendarSubscription) loadSaved() {
	// The stored snapshot is private application data, but use the same bounded
	// regular-file reader to avoid blocking or following a replaced file here.
	root, e := os.OpenRoot(filepath.Dir(sub.diskPath))
	if e != nil {
		return
	}
	defer root.Close()
	data, e := readRegularBounded(root, filepath.Base(sub.diskPath), MaxICSBytes*6+2048)
	if e != nil {
		return
	}
	var saved subscriptionDisk
	if json.Unmarshal(data, &saved) != nil || saved.SourceKey != sub.sourceKey || saved.Zone != sub.zone || saved.ImportedAt.IsZero() || saved.Revision == 0 {
		return
	}
	raw, e := saved.rawICS()
	if e != nil {
		return
	}
	events, e := parseICS(raw, saved.Zone, true)
	if e != nil {
		return
	}
	snap := saved.CalendarSnapshot
	sub.snapshot = &snap
	sub.events = events
	sub.revision = saved.Revision
	sub.lastSuccess = snap.ImportedAt
	sub.successFromSaved = true
}
func (sub *localCalendarSubscription) refresh(now time.Time) {
	sub.lastAttempt = now.UTC()
	data, e := readRegularBounded(sub.root, sub.name, MaxICSBytes)
	if e != nil {
		sub.problem = sourceProblem(e)
		return
	}
	var previous []byte
	if sub.snapshot != nil {
		previous, _ = sub.snapshot.rawICS()
	}
	if previous != nil && bytes.Equal(data, previous) {
		// Successful verification of unchanged bytes renews freshness in memory,
		// without rewriting the snapshot or changing its content revision.
		sub.lastSuccess = now.UTC()
		sub.successFromSaved = false
		sub.problem = ""
		return
	}
	events, e := parseICS(data, sub.zone, true)
	if e != nil {
		sub.problem = "invalid-ics"
		return
	}
	if sub.revision == ^uint64(0) {
		sub.problem = "snapshot-save-failed"
		return
	}
	snap := newCalendarSnapshot(sub.zone, now, data)
	saved := subscriptionDisk{SourceKey: sub.sourceKey, Revision: sub.revision + 1, CalendarSnapshot: snap}
	encoded, e := json.Marshal(saved)
	if e != nil || atomicData(sub.diskPath, encoded) != nil {
		sub.problem = "snapshot-save-failed"
		return
	}
	// Publish in memory only after successful atomic replacement. Entire file
	// replacement means absent/deleted events do not linger.
	sub.snapshot = &snap
	sub.events = events
	sub.revision = saved.Revision
	sub.lastSuccess = now.UTC()
	sub.successFromSaved = false
	sub.problem = ""
}
func sourceProblem(e error) string {
	switch {
	case errors.Is(e, errRegularLimit):
		return "source-too-large"
	case errors.Is(e, errNotRegular):
		return "source-not-regular"
	case errors.Is(e, errSourceChanged):
		return "source-changed-during-read"
	default:
		return "source-unavailable"
	}
}
func timePointer(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
func (sub *localCalendarSubscription) status(now time.Time) CalendarStatus {
	status := CalendarStatus{Source: "subscription", Zone: sub.zone, Available: sub.snapshot != nil, Events: len(sub.events), Revision: sub.revision, LastSuccessfulRefresh: timePointer(sub.lastSuccess), LastAttempt: timePointer(sub.lastAttempt), LastSuccessFromSaved: sub.successFromSaved, RefreshProblem: sub.problem, RefreshIntervalSeconds: int(sub.interval / time.Second)}
	if sub.snapshot != nil {
		status.ImportedAt = sub.snapshot.ImportedAt
	}
	status.Stale = !status.Available || sub.problem != "" || sub.lastSuccess.IsZero() || now.Before(sub.lastSuccess) || now.Sub(sub.lastSuccess) >= 2*sub.interval
	return status
}
