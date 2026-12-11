package paperdesk

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func syntheticPhoto(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 120; x++ {
			img.Set(x, y, color.RGBA{uint8(50 + x), uint8(70 + y), uint8(220 - x), 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, img); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func TestPhotoRenderBoundsPaletteAndFit(t *testing.T) {
	data := syntheticPhoto(t)
	for _, fit := range []string{"contain", "cover"} {
		for _, mode := range []string{"none", "ordered"} {
			out, e := RenderPhoto(data, fit, mode)
			if e != nil {
				t.Fatal(e)
			}
			again, e := RenderPhoto(data, fit, mode)
			if e != nil || !bytes.Equal(out, again) {
				t.Fatal("non-deterministic photo")
			}
			img, e := png.Decode(bytes.NewReader(out))
			if e != nil || img.Bounds() != image.Rect(0, 0, 800, 480) {
				t.Fatal("wrong image bounds", e)
			}
			for y := 0; y < 480; y++ {
				for x := 0; x < 800; x++ {
					c := color.RGBAModel.Convert(img.At(x, y))
					found := false
					for _, ink := range photoPalette {
						if c == ink {
							found = true
							break
						}
					}
					if !found {
						t.Fatal("non-palette pixel")
					}
				}
			}
			corner := color.RGBAModel.Convert(img.At(0, 0))
			if fit == "contain" && corner != photoPalette[1] {
				t.Fatal("contain did not letterbox")
			}
			if fit == "cover" && corner == photoPalette[1] {
				t.Fatal("cover left letterbox")
			}
		}
	}
}
func TestPhotoRejectsSizeDecodeAndIdentifier(t *testing.T) {
	data := syntheticPhoto(t)
	huge := append([]byte(nil), data...)
	binary.BigEndian.PutUint32(huge[16:20], 9000)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))
	if _, _, err := decodePhoto(huge); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatal("oversize config accepted", err)
	}
	for _, bad := range [][]byte{[]byte("not an image"), make([]byte, MaxPhotoBytes+1), nil} {
		if _, e := RenderPhoto(bad, "cover", "none"); e == nil {
			t.Fatal("bad photo accepted")
		}
	}
	if _, e := RenderPhoto(data, "stretch", "none"); e == nil {
		t.Fatal("bad fit accepted")
	}
	p := NewPhotoLibrary(t.TempDir())
	if _, e := p.Render("../calendar.json", "cover", "none"); e == nil {
		t.Fatal("bad ID accepted")
	}
}
func TestPhotoOrientationJPEG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 16; x++ {
			ink := photoPalette[2]
			if x >= 8 {
				ink = photoPalette[5]
			}
			img.Set(x, y, ink)
		}
	}
	var b bytes.Buffer
	if e := jpeg.Encode(&b, img, &jpeg.Options{Quality: 100}); e != nil {
		t.Fatal(e)
	}
	tiff := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	exif := append([]byte("Exif\x00\x00"), tiff...)
	marker := []byte{0xff, 0xe1, 0, byte(len(exif) + 2)}
	data := append([]byte{0xff, 0xd8}, marker...)
	data = append(data, exif...)
	data = append(data, b.Bytes()[2:]...)
	decoded, o, e := decodePhoto(data)
	if e != nil || o != 6 {
		t.Fatal(o, e)
	}
	w, h := orientedSize(decoded.Bounds().Dx(), decoded.Bounds().Dy(), o)
	if w != 8 || h != 16 {
		t.Fatal(w, h)
	}
	out, e := RenderPhoto(data, "contain", "none")
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(bytes.NewReader(out))
	if e != nil {
		t.Fatal(e)
	}
	top := color.RGBAModel.Convert(im.At(400, 75))
	bottom := color.RGBAModel.Convert(im.At(400, 405))
	if top != photoPalette[2] || bottom != photoPalette[5] {
		t.Fatal("orientation not applied", top, bottom)
	}
	for o := 1; o <= 8; o++ {
		w, h := orientedSize(3, 2, o)
		seen := map[[2]int]bool{}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				sx, sy := orientedPoint(x, y, 3, 2, o)
				if sx < 0 || sx >= 3 || sy < 0 || sy >= 2 || seen[[2]int{sx, sy}] {
					t.Fatal("bad transform", o, sx, sy)
				}
				seen[[2]int{sx, sy}] = true
			}
		}
	}
}
func ics(events string) []byte {
	return []byte("BEGIN:VCALENDAR\nVERSION:2.0\n" + events + "END:VCALENDAR\n")
}
func vevent(properties string) string { return "BEGIN:VEVENT\n" + properties + "\nEND:VEVENT\n" }
func dayIn(t *testing.T, date, zone string) time.Time {
	t.Helper()
	loc, e := time.LoadLocation(zone)
	if e != nil {
		t.Fatal(e)
	}
	day, e := time.ParseInLocation("2006-01-02", date, loc)
	if e != nil {
		t.Fatal(e)
	}
	return day
}
func TestCalendarAllDayUTCAndDST(t *testing.T) {
	data := ics(vevent("DTSTART;TZID=America/New_York:20260301T090000\nDURATION:PT30M\nRRULE:FREQ=WEEKLY;COUNT=3;BYDAY=SU\nSUMMARY:Weekly studio") + vevent("DTSTART;VALUE=DATE:20260308\nDTEND;VALUE=DATE:20260309\nSUMMARY:All day") + vevent("DTSTART:20260308T043000Z\nSUMMARY:Previous evening") + vevent("DTSTART:20260308T170000Z\nSUMMARY;ALTREP=\"https://example.invalid/summary\":Noon\\, folded\n text"))
	events, e := ParseICS(data, "America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	items, e := agendaItems(events, dayIn(t, "2026-03-08", "America/New_York"))
	if e != nil || len(items) != 3 {
		t.Fatalf("%+v %v", items, e)
	}
	if !items[0].AllDay || items[1].Start.Format("15:04 -0700") != "09:00 -0400" || items[2].Start.Format("15:04") != "13:00" || items[2].Title != "Noon, foldedtext" {
		t.Fatalf("wrong dates: %+v", items)
	}
	next, e := agendaItems(events, dayIn(t, "2026-03-09", "America/New_York"))
	if e != nil || len(next) != 0 {
		t.Fatal("all-day end not exclusive", next, e)
	}
	prev, e := agendaItems(events, dayIn(t, "2026-03-07", "America/New_York"))
	if e != nil || len(prev) != 1 || prev[0].Title != "Previous evening" {
		t.Fatal(prev, e)
	}
}
func TestCalendarRecurringExceptionsAndLimits(t *testing.T) {
	data := ics(vevent("DTSTART:20261206T090000\nDURATION:PT30M\nRRULE:FREQ=DAILY;UNTIL=20261209T090000\nEXDATE:20261208T090000\nSUMMARY:Daily") + vevent("DTSTART;TZID=America/New_York:20261207T100000\nRRULE:FREQ=WEEKLY;COUNT=3;BYDAY=MO,WE\nSUMMARY:Weekly"))
	events, e := ParseICS(data, "America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		day string
		n   int
	}{{"2026-12-07", 2}, {"2026-12-08", 0}, {"2026-12-09", 2}, {"2026-12-14", 1}, {"2026-12-16", 0}} {
		got, e := agendaItems(events, dayIn(t, tc.day, "America/New_York"))
		if e != nil || len(got) != tc.n {
			t.Fatalf("%s: %+v %v", tc.day, got, e)
		}
	}
	for _, p := range []string{"DTSTART:20261208T090000Z\nRRULE:FREQ=MONTHLY", "DTSTART;TZID=Invalid/Zone:20261208T090000", "DTSTART;TZID=America/New_York:20260308T023000", "DTSTART:20261208T090000Z\nRDATE:20261209T090000Z", "DTSTART:20261208T090000Z\nDURATION:PT999999999999999H"} {
		if _, e := ParseICS(ics(vevent(p)), "America/New_York"); e == nil {
			t.Fatalf("accepted %s", p)
		}
	}
	if _, e := ParseICS(make([]byte, MaxICSBytes+1), "UTC"); e == nil {
		t.Fatal("accepted oversized file")
	}
}
func TestCalendarManualImportRejectsEmbeddedCalendarComponents(t *testing.T) {
	valid := vevent("DTSTART:20261208T090000Z\nSUMMARY:Valid")
	for _, component := range []string{
		"BEGIN:VCALENDAR\nEND:VCALENDAR\n",
		"BEGIN:VALARM\nBEGIN:VCALENDAR\nEND:VCALENDAR\nEND:VALARM\n",
	} {
		if _, err := ParseICS(ics(component+valid), "UTC"); err == nil {
			t.Fatalf("ordinary import accepted an embedded VCALENDAR: %q", component)
		}
	}
}

func TestCalendarManualImportRejectsDuplicateEventUIDs(t *testing.T) {
	duplicate := vevent("UID:meeting-1\nDTSTART:20261208T090000Z\nSUMMARY:First") +
		vevent("UID:meeting-1\nDTSTART:20261209T090000Z\nSUMMARY:Second")
	if _, err := ParseICS(ics(duplicate), "UTC"); err == nil {
		t.Fatal("ordinary import accepted duplicate event UIDs")
	}
}

func TestCalendarSnapshotReadKeepsPreviouslyAcceptedDuplicateUIDs(t *testing.T) {
	duplicate := ics(vevent("UID:meeting-1\nDTSTART:20261208T090000Z\nSUMMARY:First") +
		vevent("UID:meeting-1\nDTSTART:20261209T090000Z\nSUMMARY:Second"))
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	encoded, err := json.Marshal(newCalendarSnapshot("UTC", now, duplicate))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "calendar.json")
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	status, err := NewCalendarStore(path).Status(now)
	if err != nil || !status.Available || status.Events != 2 {
		t.Fatalf("previously saved calendar became unreadable: %+v %v", status, err)
	}
}

func TestCalendarDailyRecurrencesKeepWallTimeAcrossDST(t *testing.T) {
	cases := []struct {
		name, zone, event, date, want string
	}{
		{"spring gap DTSTART counts only valid local starts", "America/New_York", "DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Spring series", "2026-03-07", "2026-03-07 02:30 -0500"},
		{"spring gap is skipped without consuming COUNT", "America/New_York", "DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Spring series", "2026-03-08", ""},
		{"spring series retains wall time after offset change", "America/New_York", "DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Spring series", "2026-03-09", "2026-03-09 02:30 -0400"},
		{"spring series final counted start", "America/New_York", "DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Spring series", "2026-03-10", "2026-03-10 02:30 -0400"},
		{"spring series stops after COUNT", "America/New_York", "DTSTART;TZID=America/New_York:20260307T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Spring series", "2026-03-11", ""},
		{"fall repeated hour uses its first occurrence", "Europe/Berlin", "DTSTART;TZID=Europe/Berlin:20261024T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Fall series", "2026-10-25", "2026-10-25 02:30 +0200"},
		{"fall series retains wall time after offset change", "Europe/Berlin", "DTSTART;TZID=Europe/Berlin:20261024T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Fall series", "2026-10-26", "2026-10-26 02:30 +0100"},
		{"fall series stops after COUNT", "Europe/Berlin", "DTSTART;TZID=Europe/Berlin:20261024T023000\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Fall series", "2026-10-27", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			events, err := ParseICS(ics(vevent(tc.event)), tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			items, err := agendaItems(events, dayIn(t, tc.date, tc.zone))
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if len(items) != 0 {
					t.Fatalf("unexpected recurrence: %+v", items)
				}
				return
			}
			if len(items) != 1 || items[0].Start.Format("2006-01-02 15:04 -0700") != tc.want {
				t.Fatalf("recurrence = %+v, want %s", items, tc.want)
			}
		})
	}
}

func TestCalendarDailyRecurrenceHandlesLordHoweHalfHourFold(t *testing.T) {
	const zone = "Australia/Lord_Howe"
	raw := ics(vevent("DTSTART;TZID=Australia/Lord_Howe:20240406T014500\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:Half-hour fold"))
	events, err := ParseICS(raw, zone)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		date, want string
	}{
		{"2024-04-07", "2024-04-07 01:45 +1100"},
		{"2024-04-08", "2024-04-08 01:45 +1030"},
	} {
		items, err := agendaItems(events, dayIn(t, tc.date, zone))
		if err != nil || len(items) != 1 || items[0].Start.Format("2006-01-02 15:04 -0700") != tc.want {
			t.Fatalf("%s recurrence = %+v, want %s (err %v)", tc.date, items, tc.want, err)
		}
	}
	items, err := agendaItems(events, dayIn(t, "2024-04-09", zone))
	if err != nil || len(items) != 0 {
		t.Fatalf("series continued past COUNT: %+v (err %v)", items, err)
	}
}

func TestContentRoutesAndDurability(t *testing.T) {
	root := t.TempDir()
	store, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	content := NewLocalContent(filepath.Join(root, "imports"))
	now := time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC)
	content.now = func() time.Time { return now }
	handler := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("PaperDesk")}}, store, content)
	request := func(method, path, kind string, body []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if kind != "" {
			req.Header.Set("Content-Type", kind)
		}
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, req)
		return r
	}
	photo := syntheticPhoto(t)
	r := request("POST", "/api/photos", "application/octet-stream", photo)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	var info PhotoInfo
	if e := json.Unmarshal(r.Body.Bytes(), &info); e != nil {
		t.Fatal(e)
	}
	r = request("POST", "/api/photos", "application/octet-stream", photo)
	if r.Code != 200 {
		t.Fatal("duplicate import failed")
	}
	list, e := NewLocalContent(filepath.Join(root, "imports")).Photos.List()
	if e != nil || len(list) != 1 || list[0].ID != info.ID {
		t.Fatal(list, e)
	}
	r = request("GET", "/api/photos/"+info.ID+"/thumbnail", "", nil)
	im, e := png.Decode(r.Body)
	if r.Code != 200 || e != nil || im.Bounds() != image.Rect(0, 0, 160, 96) {
		t.Fatal("bad thumbnail", r.Code, e)
	}
	fixture, e := os.ReadFile("testdata/synthetic.ics")
	if e != nil {
		t.Fatal(e)
	}
	r = request("POST", "/api/calendar?zone=America%2FNew_York", "application/octet-stream", fixture)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = request("POST", "/api/calendar?zone=America%2FNew_York", "application/octet-stream", []byte("invalid"))
	if r.Code != 422 {
		t.Fatal(r.Code)
	}
	r = request("GET", "/api/agenda?date=2026-12-08", "", nil)
	var view AgendaView
	if e = json.Unmarshal(r.Body.Bytes(), &view); r.Code != 200 || e != nil || len(view.Items) != 4 || view.Stale {
		t.Fatal(view, r.Code, e)
	}
	config := LegacyConfig()
	gallery := config.Scenes[1]
	gallery.PhotoIDs = []string{info.ID}
	gallery.PhotoFit = "cover"
	gallery.PhotoDither = "ordered"
	gallery.PhotoIntervalMinutes = 15
	render := func(scene Scene, index int) *httptest.ResponseRecorder {
		data, _ := json.Marshal(map[string]any{"scene": scene, "photoIndex": index})
		return request("POST", "/api/render-content", "application/json", data)
	}
	r = render(gallery, 0)
	im, e = png.Decode(r.Body)
	if r.Code != 200 || e != nil || im.Bounds() != image.Rect(0, 0, 800, 480) {
		t.Fatal(r.Code, e)
	}
	if r = render(gallery, 1); r.Code != 422 {
		t.Fatal("invalid index accepted")
	}
	agenda := config.Scenes[0]
	agenda.UseCalendar = true
	agenda.CalendarDate = "2026-12-08"
	agenda.Template = "columns"
	r = render(agenda, 0)
	body, _ := io.ReadAll(r.Body)
	if r.Code != 200 || !bytes.Contains(body, []byte("Studio open day")) || bytes.Contains(body, []byte("SYNTHETIC DEMO")) {
		t.Fatal("bad calendar preview", r.Code, string(body))
	}
	now = now.Add(24 * time.Hour)
	r = render(agenda, 0)
	if r.Code != 200 || !strings.Contains(r.Body.String(), "STALE ICS SNAPSHOT") {
		t.Fatal("stale state not rendered")
	}
	setup, _ := json.Marshal(map[string]any{"sceneId": agenda.ID, "scene": agenda})
	if r = request("POST", "/api/setup-simulation", "application/json", setup); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"physicalFlashAttempted":false`) {
		t.Fatal("setup failed", r.Code)
	}
	w := store.Get()
	w.Scenes = []Scene{agenda, gallery}
	w.Rotation = config.Rotation
	if _, e = store.Save(w); e != nil {
		t.Fatal(e)
	}
	restart, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil || !restart.Get().Scenes[0].UseCalendar || restart.Get().Scenes[1].PhotoIDs[0] != info.ID {
		t.Fatal("settings not persisted", e)
	}
}

func TestPNGOrientationAndAlpha(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			if x < 2 {
				img.SetNRGBA(x, y, color.NRGBA{216, 80, 69, 255})
			}
		}
	}
	var raw bytes.Buffer
	if e := png.Encode(&raw, img); e != nil {
		t.Fatal(e)
	}
	tiff := []byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 8, 0, 0, 0, 0, 0, 0}
	chunk := make([]byte, len(tiff)+12)
	binary.BigEndian.PutUint32(chunk[:4], uint32(len(tiff)))
	copy(chunk[4:8], "eXIf")
	copy(chunk[8:], tiff)
	binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
	data := append([]byte(nil), raw.Bytes()[:33]...)
	data = append(data, chunk...)
	data = append(data, raw.Bytes()[33:]...)
	_, o, e := decodePhoto(data)
	if e != nil || o != 8 {
		t.Fatal(o, e)
	}
	out, e := RenderPhoto(data, "contain", "none")
	if e != nil {
		t.Fatal(e)
	}
	result, e := png.Decode(bytes.NewReader(out))
	if e != nil {
		t.Fatal(e)
	}
	top := color.RGBAModel.Convert(result.At(400, 60))
	bottom := color.RGBAModel.Convert(result.At(400, 420))
	if top != photoPalette[1] || bottom != photoPalette[2] {
		t.Fatal("PNG EXIF or transparent-paper compositing failed", top, bottom)
	}
}
func TestNominalDayDurationThroughDST(t *testing.T) {
	events, e := ParseICS(ics(vevent("DTSTART;TZID=America/New_York:20260307T120000\nDURATION:P1D\nRRULE:FREQ=DAILY;COUNT=2\nSUMMARY:Nominal day")), "America/New_York")
	if e != nil {
		t.Fatal(e)
	}
	items, e := agendaItems(events, dayIn(t, "2026-03-08", "America/New_York"))
	if e != nil || len(items) != 2 {
		t.Fatal(items, e)
	}
	if items[0].End.Format("15:04 -0700") != "12:00 -0400" || items[0].End.Sub(items[0].Start) != 23*time.Hour {
		t.Fatal("nominal day shifted across DST", items[0])
	}
}
