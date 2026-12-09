package paperdesk

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func cycleProfile(zone string, lat, lon float64) OfficeProfile {
	return OfficeProfile{Version: 1, Configured: true, City: "Example locality", Zone: zone, Latitude: lat, Longitude: lon, WeatherProvider: "manual"}
}
func TestThemeCycleSunriseSunsetDSTAndPolar(t *testing.T) {
	p := cycleProfile("America/New_York", 40.71, -74.0)
	loc, e := time.LoadLocation(p.Zone)
	if e != nil {
		t.Fatal(e)
	}
	for _, day := range []time.Time{
		time.Date(2026, 3, 7, 12, 0, 0, 0, loc), time.Date(2026, 3, 8, 12, 0, 0, 0, loc),
		time.Date(2026, 11, 1, 12, 0, 0, 0, loc), time.Date(2026, 12, 8, 12, 0, 0, 0, loc),
	} {
		st := ResolveThemeCycle(p, day)
		if st.Phase != "day" || st.Zone != p.Zone || st.Date != day.Format("2006-01-02") || st.Sunrise == nil || st.Sunset == nil || !st.Sunrise.Before(*st.Sunset) {
			t.Fatal(st)
		}
		for _, v := range []struct {
			when  time.Time
			phase string
		}{{st.Sunrise.Add(-2 * time.Second), "night"}, {st.Sunrise.Add(2 * time.Second), "day"}, {st.Sunset.Add(-2 * time.Second), "day"}, {st.Sunset.Add(2 * time.Second), "night"}} {
			actual, _, _ := themePhase(p, v.when)
			if actual != v.phase {
				t.Fatal(st.Date, v.when, actual, v.phase)
			}
		}
		_, offset := day.Zone()
		_, rOff := st.Sunrise.Zone()
		_, sOff := st.Sunset.Zone()
		if rOff != offset || sOff != offset {
			t.Fatal("local DST offset", st)
		}
	}
	p = cycleProfile("Europe/Oslo", 80, 15)
	for _, v := range []struct {
		date          time.Time
		phase, reason string
	}{{time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC), "day", "above horizon"}, {time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC), "night", "below horizon"}} {
		st := ResolveThemeCycle(p, v.date)
		if st.Phase != v.phase || !strings.Contains(st.Reason, v.reason) || st.Sunrise != nil || st.Sunset != nil {
			t.Fatal(st)
		}
	}
	for _, p := range []OfficeProfile{{}, cycleProfile("Invalid/Zone", 40, -70)} {
		st := ResolveThemeCycle(p, time.Date(2026, 12, 8, 5, 0, 0, 0, time.UTC))
		if st.Phase != "day" || !strings.Contains(st.Reason, "fallback") || st.Zone != "UTC" {
			t.Fatal(st)
		}
	}
}
func TestThemeCyclePersistenceAndOverride(t *testing.T) {
	root := t.TempDir()
	store, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	doc := store.Get()
	doc.ThemeDefault = "museum-linen"
	doc.ThemeSchedule = &ThemeSchedule{Enabled: true, DayTheme: "newspaper", NightTheme: "midnight"}
	if _, e = store.Save(doc); e != nil {
		t.Fatal(e)
	}
	doc.ThemeSchedule.DayTheme = "invalid"
	reopened, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	w := reopened.Get()
	if w.ThemeSchedule.DayTheme != "newspaper" {
		t.Fatal(w.ThemeSchedule)
	}
	p := cycleProfile("UTC", 45, 0)
	day := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	night := day.Add(12 * time.Hour)
	for _, v := range []struct {
		p   OfficeProfile
		now time.Time
		id  string
	}{{p, day, "newspaper"}, {p, night, "midnight"}, {OfficeProfile{}, night, "newspaper"}} {
		theme, e := ResolveThemeAt(w, w.Scenes[0], v.p, v.now)
		if e != nil || theme.ID != v.id {
			t.Fatal(theme, e)
		}
	}
	sc := w.Scenes[0]
	sc.ThemeID = "bauhaus"
	theme, e := ResolveThemeAt(w, sc, p, night)
	if e != nil || theme.ID != "bauhaus" {
		t.Fatal(theme, e)
	}
	sc.ThemeID = OriginalTheme
	theme, e = ResolveThemeAt(w, sc, p, night)
	if e != nil || theme != nil {
		t.Fatal(theme, e)
	}
	sc.ThemeID = ""
	w.ThemeSchedule.Enabled = false
	theme, e = ResolveThemeAt(w, sc, p, night)
	if e != nil || theme.ID != "museum-linen" || w.ThemeSchedule.NightTheme != "midnight" {
		t.Fatal("disabled cycle did not preserve preferences", theme, e)
	}
	if _, e := reopened.Save(w); e != nil {
		t.Fatal(e)
	}
	disabled, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	if saved := disabled.Get().ThemeSchedule; saved == nil || saved.Enabled || saved.DayTheme != "newspaper" || saved.NightTheme != "midnight" {
		t.Fatal("disabled choices not persisted", saved)
	}
	w.ThemeSchedule.NightTheme = "missing"
	if ValidateWorkspace(w) == nil {
		t.Fatal("unvalidated theme ID accepted")
	}
	// Old workspaces retain the existing base theme and explicit custom mats.
	old := DefaultWorkspace()
	old.Version = 14
	old.ThemeDefault = "museum-linen"
	s := SeasonalArtScene()
	s.ArtFrame.ThemeInks = false
	old.Scenes = append(old.Scenes, s)
	custom := SeasonalArtScene()
	custom.ID = "seasonal-2"
	custom.ArtFrame = &ArtFrame{Mat: 28, Border: 2, MatInk: yellow, BorderInk: black, Fit: "contain"}
	old.Scenes = append(old.Scenes, custom)
	old.Rotation.PageIDs = append(old.Rotation.PageIDs, s.ID, custom.ID)
	raw, _ := json.Marshal(old)
	migrated, e := DecodeWorkspace(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	if migrated.ThemeSchedule != nil || migrated.ThemeDefault != "museum-linen" || !migrated.Scenes[len(old.Scenes)-2].ArtFrame.ThemeInks || migrated.Scenes[len(old.Scenes)-1].ArtFrame.ThemeInks {
		t.Fatal("migration lost old preferences")
	}
}
func TestThemeCycleNativeAllPagesAndMat(t *testing.T) {
	c := NewLocalContent(t.TempDir())
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	light, dark := ThemePresets()[0], ThemePresets()[1]
	photo, e := c.Photos.Import(syntheticPhoto(t))
	if e != nil {
		t.Fatal(e)
	}
	gallery := LegacyConfig().Scenes[1]
	gallery.PhotoIDs = []string{photo.ID}
	gallery.PhotoFit = "contain"
	gallery.PhotoDither = "ordered"
	gallery.PhotoIntervalMinutes = 30
	gallery.ArtFrame = DefaultArtFrame()
	gallery.ArtFrame.Mat = 24
	gallery.ArtFrame.Border = 6
	seasonal := SeasonalArtScene()
	seasonal.SeasonalMode = "winter"
	seasonal.ArtFrame.Mat = 24
	seasonal.ArtFrame.Border = 6
	all := append(append(DefaultConfig().Scenes, LegacyConfig().Scenes...), CustomSampleScene(), seasonal, gallery)
	approx := DefaultConfig().Scenes[3]
	approx.SkyView = "approximate"
	all = append(all, approx)
	for _, sc := range all {
		a, ka, e := c.RenderWithTheme(sc, 0, &light)
		if e != nil {
			t.Fatal(sc.Kind, e)
		}
		b, kb, e := c.RenderWithTheme(sc, 0, &dark)
		if e != nil || ka != kb || bytes.Equal(a, b) {
			t.Fatal("no alternate theme", sc.Kind, e)
		}
		if ka == "image/png" {
			for _, raw := range [][]byte{a, b} {
				im, e := png.Decode(bytes.NewReader(raw))
				if e != nil || im.Bounds() != image.Rect(0, 0, 800, 480) {
					t.Fatal(sc.Kind, e)
				}
				allowed := map[color.Color]bool{}
				for _, ink := range photoPalette {
					allowed[color.RGBAModel.Convert(ink)] = true
				}
				for y := 0; y < 480; y++ {
					for x := 0; x < 800; x++ {
						if !allowed[color.RGBAModel.Convert(im.At(x, y))] {
							t.Fatal("non-device pixel", sc.Kind, x, y)
						}
					}
				}

			}
		} else {
			inspectThemedSVG(t, a)
			inspectThemedSVG(t, b)
		}
	}
	// A custom, themed frame follows the surrounding palette; all source art
	// and the whole painting/print remain unchanged.
	a, _, e := c.RenderWithTheme(gallery, 0, &light)
	if e != nil {
		t.Fatal(e)
	}
	b, _, e := c.RenderWithTheme(gallery, 0, &dark)
	if e != nil {
		t.Fatal(e)
	}
	assertThemedContain(t, a, b, image.Rect(30, 30, 770, 450), syntheticPhoto(t), light.Background, dark.Background)
	for _, v := range []struct {
		raw   []byte
		theme Theme
	}{{a, light}, {b, dark}} {
		im, _ := png.Decode(bytes.NewReader(v.raw))
		for _, p := range []struct {
			x, y int
			ink  string
		}{{0, 0, v.theme.Background}, {25, 25, v.theme.Text}} {
			if color.RGBAModel.Convert(im.At(p.x, p.y)) != color.RGBAModel.Convert(photoPalette[inkIndex(p.ink)]) {
				t.Fatal("wrong mat or frame ink")
			}
		}
	}
	// Seasonal artwork uses the same source-covered pixels in both modes.
	sa, _, e := c.RenderWithTheme(seasonal, 0, &light)
	if e != nil {
		t.Fatal(e)
	}
	sb, _, e := c.RenderWithTheme(seasonal, 0, &dark)
	if e != nil {
		t.Fatal(e)
	}
	selected, e := seasonalCandidates(ResolveSeasonal(now, OfficeProfile{}, "winter"))
	if e != nil {
		t.Fatal(e)
	}
	_, source, e := museumSource(selected[0])
	if e != nil {
		t.Fatal(e)
	}
	assertThemedContain(t, sa, sb, image.Rect(30, 30, 770, 450), source, light.Background, dark.Background)
	// Fixed mats remain intentional overrides.
	gallery.ArtFrame.ThemeInks = false
	gallery.ArtFrame.MatInk = yellow
	a, _, e = c.RenderWithTheme(gallery, 0, &light)
	if e != nil {
		t.Fatal(e)
	}
	b, _, e = c.RenderWithTheme(gallery, 0, &dark)
	if e != nil || !bytes.Equal(a, b) {
		t.Fatal("fixed full-area mat changed", e)
	}
}
func TestThemeCycleActualRenderEntryPoint(t *testing.T) {
	root := t.TempDir()
	store, e := OpenWorkspace(filepath.Join(root, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	c := NewLocalContent(root)
	p := cycleProfile("UTC", 45, 0)
	if _, e = c.Office.Set(p); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	h := NewContentHandler(fstest.MapFS{"web/index.html": {Data: []byte("test")}}, store, c)
	w := store.Get()
	w.ThemeSchedule = &ThemeSchedule{Enabled: true, DayTheme: "newspaper", NightTheme: "midnight"}
	if _, e = store.Save(w); e != nil {
		t.Fatal(e)
	}
	sc := w.Scenes[0]
	for _, phase := range []string{"day", "night"} {
		if phase == "night" {
			now = now.Add(12 * time.Hour)
		}
		stateResponse := httptest.NewRecorder()
		h.ServeHTTP(stateResponse, httptest.NewRequest("GET", "/api/theme-cycle", nil))
		var state ThemeCycleState
		if stateResponse.Code != 200 || json.Unmarshal(stateResponse.Body.Bytes(), &state) != nil || state.Phase != phase || state.Zone != "UTC" {
			t.Fatal(phase, stateResponse.Code, state)
		}
		raw, _ := json.Marshal(map[string]any{"scene": sc, "photoIndex": 0})
		r := postJSON(h, "/api/render-content", raw)
		th, e := ResolveThemeAt(w, sc, p, now)
		if e != nil {
			t.Fatal(e)
		}
		want, mime, e := c.RenderWithTheme(sc, 0, th)
		if e != nil || r.Code != 200 || r.Header().Get("Content-Type") != mime || !bytes.Equal(want, r.Body.Bytes()) {
			t.Fatal(phase, e, r.Code)
		}
	}
}
