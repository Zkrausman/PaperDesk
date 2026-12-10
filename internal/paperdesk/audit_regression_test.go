package paperdesk

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func auditPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestAuditExact16BitFrameValidation(t *testing.T) {
	img := image.NewNRGBA64(image.Rect(0, 0, 800, 480))
	black64 := color.NRGBA64{R: 0x2020, G: 0x2020, B: 0x1e1e, A: 0xffff}
	for y := 0; y < 480; y++ {
		for x := 0; x < 800; x++ {
			img.SetNRGBA64(x, y, black64)
		}
	}
	if _, e := PackFramePNG(auditPNG(t, img)); e != nil {
		t.Fatal("exact opaque 16-bit inks rejected", e)
	}
	for _, pair := range []struct {
		name  string
		pixel color.NRGBA64
	}{{"off-palette", color.NRGBA64{R: 0x2021, G: 0x2020, B: 0x1e1e, A: 0xffff}}, {"near-opaque", color.NRGBA64{R: 0x2020, G: 0x2020, B: 0x1e1e, A: 0xfffe}}} {
		t.Run(pair.name, func(t *testing.T) {
			img.SetNRGBA64(0, 0, pair.pixel)
			if _, e := PackFramePNG(auditPNG(t, img)); e == nil {
				t.Fatal("non-exact pixel accepted")
			}
		})
	}
}
func TestAuditTransparentPhotoMat(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	im.SetNRGBA(1, 1, color.NRGBA{216, 80, 69, 255})
	im.SetNRGBA(2, 1, color.NRGBA{216, 80, 69, 255})
	im.SetNRGBA(1, 2, color.NRGBA{216, 80, 69, 255})
	im.SetNRGBA(2, 2, color.NRGBA{216, 80, 69, 255})
	data := auditPNG(t, im)
	for _, mode := range []string{"none", "ordered", "diffusion"} {
		t.Run(mode, func(t *testing.T) {
			b, e := renderPhotoAtMat(data, "contain", mode, 4, 4, 0)
			if e != nil {
				t.Fatal(e)
			}
			frame, e := png.Decode(bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			for y := 0; y < 4; y++ {
				for x := 0; x < 4; x++ {
					if x == 0 || x == 3 || y == 0 || y == 3 {
						if color.RGBAModel.Convert(frame.At(x, y)) != photoPalette[0] {
							t.Fatal("transparent pixel did not match black mat", x, y)
						}
					}
				}
			}
			if mode == "none" && color.RGBAModel.Convert(frame.At(1, 1)) != photoPalette[2] {
				t.Fatal("opaque art changed")
			}
		})
	}
}
func TestAuditMinificationPreservesPatternCoverage(t *testing.T) {
	for _, mode := range []string{"none", "ordered", "diffusion"} {
		t.Run(mode, func(t *testing.T) {
			var results [][]byte
			for _, phase := range []int{0, 2} {
				im := image.NewRGBA(image.Rect(0, 0, 32, 32))
				for y := 0; y < 32; y++ {
					for x := 0; x < 32; x++ {
						slot := (x + phase) % 4
						ink := photoPalette[0]
						if slot == 1 || slot == 2 {
							ink = photoPalette[1]
						}
						im.Set(x, y, ink)
					}
				}
				b, e := renderPhotoAtMat(auditPNG(t, im), "contain", mode, 8, 8, 1)
				if e != nil {
					t.Fatal(e)
				}
				results = append(results, b)
			}
			if !bytes.Equal(results[0], results[1]) {
				t.Fatal("equal half-coverage source footprints rendered differently")
			}
			im, e := png.Decode(bytes.NewReader(results[0]))
			if e != nil {
				t.Fatal(e)
			}
			got := color.RGBAModel.Convert(im.At(0, 0))
			if mode == "none" && (got == photoPalette[0] || got == photoPalette[1]) {
				t.Fatal("half-coverage footprint collapsed to solid black or white")
			}
		})
	}
}
func TestAuditSemitransparentPhotoChangesOnlyMatComposite(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	im.SetNRGBA(0, 0, color.NRGBA{216, 80, 69, 128})
	im.SetNRGBA(1, 0, color.NRGBA{216, 80, 69, 255})
	data := auditPNG(t, im)
	var pixels []color.Color
	for _, mat := range []uint8{0, 1} {
		b, e := renderPhotoAtMat(data, "contain", "none", 2, 1, mat)
		if e != nil {
			t.Fatal(e)
		}
		frame, e := png.Decode(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		pixels = append(pixels, color.RGBAModel.Convert(frame.At(0, 0)))
		if color.RGBAModel.Convert(frame.At(1, 0)) != photoPalette[2] {
			t.Fatal("opaque source recolored")
		}
	}
	if pixels[0] == pixels[1] {
		t.Fatal("semitransparent color ignored selected matte", pixels)
	}
}
func TestAuditMalformedComponentPreservesSubscription(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "calendar.ics")
	s := NewCalendarStore(filepath.Join(root, "data", "calendar.json"))
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	good := ics(vevent("UID:good\nDTSTART:20261208T090000Z\nSUMMARY:Retained"))
	replaceICS(t, source, good)
	if e := s.ConfigureSubscription(source, "UTC", 5*time.Minute, now); e != nil {
		t.Fatal(e)
	}
	defer s.CloseSubscription()
	initial := subStatus(t, s, now)
	disk := filepath.Join(root, "data", "calendar-subscription.json")
	before := readPrivate(t, disk)
	// Both malformed names have matching trailing space, so structural balance alone is insufficient.
	bad := []byte("BEGIN:VCALENDAR\nVERSION:2.0\nBEGIN:VEVENT \nUID:x\nDTSTART:20261208T090000Z\nSUMMARY:Malformed\nEND:VEVENT \nEND:VCALENDAR\n")
	replaceICS(t, source, bad)
	status := subRefresh(t, s, now.Add(5*time.Minute))
	if !status.Stale || status.RefreshProblem != "invalid-ics" || status.Revision != initial.Revision || !bytes.Equal(readPrivate(t, disk), before) {
		t.Fatal("malformed calendar replaced durable last-good snapshot", status)
	}
	view := subAgenda(t, s, "2026-12-08", now.Add(5*time.Minute))
	if len(view.Items) != 1 || view.Items[0].Title != "Retained" {
		t.Fatal(view)
	}
}
func TestAuditCalendarCivilDayBoundariesAndSkippedDate(t *testing.T) {
	s := NewCalendarStore(filepath.Join(t.TempDir(), "calendar.json"))
	now := time.Date(2018, 11, 4, 12, 0, 0, 0, time.UTC)
	events := vevent("DTSTART:20181104T025900Z\nSUMMARY:Previous") +
		vevent("DTSTART:20181104T030000Z\nSUMMARY:First valid minute") +
		vevent("DTSTART:20181105T020000Z\nSUMMARY:Following day") +
		vevent("DTSTART;VALUE=DATE:20181104\nSUMMARY:All day")
	if _, e := s.Import(ics(events), "America/Sao_Paulo", now); e != nil {
		t.Fatal(e)
	}
	view, e := s.Agenda("2018-11-04", now)
	if e != nil || len(view.Items) != 2 || !view.Items[0].AllDay || view.Items[1].Title != "First valid minute" {
		t.Fatal("wrong midnight-transition agenda", view, e)
	}
	if _, e := s.Import(ics(""), "Pacific/Apia", now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Agenda("2011-12-30", now); e == nil {
		t.Fatal("skipped civil date accepted")
	}
}
func TestAuditSkippedCivilRecurrenceDoesNotConsumeCount(t *testing.T) {
	s := NewCalendarStore(filepath.Join(t.TempDir(), "calendar.json"))
	now := time.Date(2011, 12, 28, 12, 0, 0, 0, time.UTC)
	raw := ics(vevent("DTSTART;TZID=Pacific/Apia:20111228T090000\nRRULE:FREQ=DAILY;COUNT=5\nSUMMARY:Daily"))
	if _, e := s.Import(raw, "Pacific/Apia", now); e != nil {
		t.Fatal(e)
	}
	for _, date := range []string{"2011-12-28", "2011-12-29", "2011-12-31", "2012-01-01", "2012-01-02"} {
		view, e := s.Agenda(date, now)
		if e != nil || len(view.Items) != 1 || view.Items[0].Start.Format("2006-01-02 15:04") != date+" 09:00" {
			t.Fatalf("%s: %+v %v", date, view, e)
		}
	}
	view, e := s.Agenda("2012-01-03", now)
	if e != nil || len(view.Items) != 0 {
		t.Fatal(view, e)
	}
}
func TestAuditRepeatedTimeUsesFirstOccurrence(t *testing.T) {
	events, e := ParseICS(ics(vevent("DTSTART;TZID=Europe/Berlin:20261025T023000\nSUMMARY:Repeated hour")), "UTC")
	if e != nil || len(events) != 1 {
		t.Fatal(events, e)
	}
	want := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	if !events[0].start.Equal(want) {
		t.Fatalf("repeated hour resolved to %v; expected first occurrence %v", events[0].start, want)
	}
	recurring, e := ParseICS(ics(vevent("DTSTART;TZID=Europe/Berlin:20261024T023000\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20261025T003000Z\nSUMMARY:Repeated hour")), "UTC")
	if e != nil {
		t.Fatal(e)
	}
	got, e := agendaItems(recurring, time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC))
	if e != nil || len(got) != 0 {
		t.Fatal("UTC exclusion failed", got, e)
	}
}
func TestAuditUTF8FoldBeforeValidation(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nDTSTART:20261208T090000Z\r\nSUMMARY:Caf\xc3\r\n \xa9\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	out, e := ParseICS(data, "UTC")
	if e != nil || len(out) != 1 || out[0].title != "Café" {
		t.Fatal(out, e)
	}
	invalid := bytes.ReplaceAll(data, []byte("\xa9"), []byte("\xff"))
	if _, e = ParseICS(invalid, "UTC"); e == nil || !strings.Contains(e.Error(), "UTF-8") {
		t.Fatal("invalid UTF-8 accepted", e)
	}
}

func TestAuditUTF8SplitFoldSurvivesPersistAndOfflineRestart(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:fold\r\nDTSTART:20261208T090000Z\r\nSUMMARY:Caf\xc3\r\n \xa9\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	root := t.TempDir()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	manual := filepath.Join(root, "manual", "calendar.json")
	s := NewCalendarStore(manual)
	if _, e := s.Import(data, "UTC", now); e != nil {
		t.Fatal(e)
	}
	var stored CalendarSnapshot
	raw, e := os.ReadFile(manual)
	if e != nil || json.Unmarshal(raw, &stored) != nil {
		t.Fatal("read persisted manual snapshot", e)
	}
	original, e := stored.rawICS()
	if e != nil || !bytes.Equal(original, data) {
		t.Fatal("original manual ICS bytes changed", e)
	}
	view, e := NewCalendarStore(manual).Agenda("2026-12-08", now)
	if e != nil || len(view.Items) != 1 || view.Items[0].Title != "Café" {
		t.Fatal("manual snapshot lost split UTF-8 bytes", view, e)
	}
	source := filepath.Join(root, "sub.ics")
	replaceICS(t, source, data)
	path := filepath.Join(root, "subdata", "calendar.json")
	sub := NewCalendarStore(path)
	if e = sub.ConfigureSubscription(source, "UTC", 5*time.Minute, now); e != nil {
		t.Fatal(e)
	}
	disk := filepath.Join(root, "subdata", "calendar-subscription.json")
	before, e := os.ReadFile(disk)
	if e != nil {
		t.Fatal(e)
	}
	var storedSub subscriptionDisk
	if e = json.Unmarshal(before, &storedSub); e != nil {
		t.Fatal(e)
	}
	original, e = storedSub.rawICS()
	if e != nil || !bytes.Equal(original, data) {
		t.Fatal("original subscribed ICS bytes changed", e)
	}
	if st := subRefresh(t, sub, now.Add(time.Minute)); st.Revision != 1 || st.Stale || !bytes.Equal(readPrivate(t, disk), before) {
		t.Fatal("unchanged split fold rewrote snapshot", st)
	}
	if e = sub.CloseSubscription(); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(source); e != nil {
		t.Fatal(e)
	}
	restarted := NewCalendarStore(path)
	if e = restarted.ConfigureSubscription(source, "UTC", 5*time.Minute, now.Add(5*time.Minute)); e != nil {
		t.Fatal(e)
	}
	defer restarted.CloseSubscription()
	view, e = restarted.Agenda("2026-12-08", now.Add(5*time.Minute))
	if e != nil || len(view.Items) != 1 || view.Items[0].Title != "Café" || !view.Stale {
		t.Fatal("subscription restart lost original folded bytes", view, e)
	}
}
