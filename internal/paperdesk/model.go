package paperdesk

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	CanvasWidth            = 800
	CanvasHeight           = 480
	MaxWidgets             = 3
	MaxTitleRunes          = 48
	MinPageIntervalMinutes = 5
	MaxPageIntervalMinutes = 24 * 60
)

type Ink struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

var inks = []Ink{
	{Name: "Black", Hex: "#20201E"},
	{Name: "White", Hex: "#F7F5EF"},
	{Name: "Red", Hex: "#D85045"},
	{Name: "Yellow", Hex: "#F0C84B"},
	{Name: "Green", Hex: "#588469"},
	{Name: "Blue", Hex: "#39769B"},
}

type Scene struct {
	ID                   string         `json:"id"`
	Kind                 string         `json:"kind"`
	ShowHeader           bool           `json:"showHeader,omitempty"`
	ArtFrame             *ArtFrame      `json:"artFrame,omitempty"`
	ShowFooter           bool           `json:"showFooter,omitempty"`
	Title                string         `json:"title"`
	Accent               string         `json:"accent"`
	Widgets              []string       `json:"widgets"`
	Template             string         `json:"template,omitempty"`
	PhotoIDs             []string       `json:"photoIds,omitempty"`
	PhotoFit             string         `json:"photoFit,omitempty"`
	PhotoDither          string         `json:"photoDither,omitempty"`
	PhotoIntervalMinutes int            `json:"photoIntervalMinutes,omitempty"`
	UseCalendar          bool           `json:"useCalendar,omitempty"`
	CalendarDate         string         `json:"calendarDate,omitempty"`
	WeatherUnit          string         `json:"weatherUnit,omitempty"`
	ArtDate              string         `json:"artDate,omitempty"`
	ArtStyle             string         `json:"artStyle,omitempty"`
	SkyLatitude          *float64       `json:"skyLatitude,omitempty"`
	SkyLongitude         *float64       `json:"skyLongitude,omitempty"`
	SkyZone              string         `json:"skyZone,omitempty"`
	SkyDate              string         `json:"skyDate,omitempty"`
	SkyView              string         `json:"skyView,omitempty"`
	SeasonalMode         string         `json:"seasonalMode,omitempty"`
	MuseumWork           string         `json:"museumWork,omitempty"`
	MuseumCollection     string         `json:"museumCollection,omitempty"`
	MuseumContext        bool           `json:"museumContext,omitempty"`
	MuseumCaption        bool           `json:"museumCaption,omitempty"`
	Composition          []CustomWidget `json:"composition,omitempty"`
	ThemeID              string         `json:"themeId,omitempty"`
	themeActive          bool
}

type DeviceProfile struct {
	Name                    string `json:"name"`
	Processor               string `json:"processor"`
	PSRAMMiB                int    `json:"psramMiB"`
	FlashMiB                int    `json:"flashMiB"`
	Width                   int    `json:"width"`
	Height                  int    `json:"height"`
	Palette                 []Ink  `json:"palette"`
	PartialRefreshSupported bool   `json:"partialRefreshSupported"`
	NominalFullRefreshSec   int    `json:"nominalFullRefreshSec"`
	DocumentedRefreshRange  string `json:"documentedRefreshRange"`
	ColdStartMayTakeSec     int    `json:"coldStartMayTakeSec"`
	PhysicalDeviceConnected bool   `json:"physicalDeviceConnected"`
}

type RotationModel struct {
	Adaptive               *AdaptiveSchedule `json:"adaptive,omitempty"`
	Enabled                bool              `json:"enabled"`
	PageIDs                []string          `json:"pageIds"`
	IntervalMinutes        int               `json:"intervalMinutes"`
	MinimumIntervalMinutes int               `json:"minimumIntervalMinutes"`
	FullRefreshOnly        bool              `json:"fullRefreshOnly"`
	PhysicalUpdatesEnabled bool              `json:"physicalUpdatesEnabled"`
	Advancement            string            `json:"advancement"`
}

type Config struct {
	Device   DeviceProfile `json:"device"`
	Scenes   []Scene       `json:"scenes"`
	Rotation RotationModel `json:"rotation"`
}

func Palette() []Ink {
	return append([]Ink(nil), inks...)
}

// LegacyConfig retains the original synthetic examples for existing exports.
func LegacyConfig() Config {
	return Config{
		Device: DeviceProfile{
			Name:                    "Seeed reTerminal E1002",
			Processor:               "ESP32-S3",
			PSRAMMiB:                8,
			FlashMiB:                32,
			Width:                   CanvasWidth,
			Height:                  CanvasHeight,
			Palette:                 Palette(),
			PartialRefreshSupported: false,
			NominalFullRefreshSec:   30,
			DocumentedRefreshRange:  "15–45 seconds depending on color mode; Seeed product page currently says approximately 25–30 seconds",
			ColdStartMayTakeSec:     120,
			PhysicalDeviceConnected: false,
		},
		Scenes: []Scene{
			{
				ID: "agenda", Kind: "agenda", Title: "A calmer Monday", Accent: "#D85045",
				Widgets: []string{"agenda", "calendar", "gallery"},
			},
			{
				ID: "gallery", Kind: "gallery", Title: "Scenes to return to", Accent: "#39769B",
				Widgets: []string{"gallery"},
			},
		},
		Rotation: RotationModel{
			PageIDs:                []string{"agenda", "gallery"},
			IntervalMinutes:        30,
			MinimumIntervalMinutes: MinPageIntervalMinutes,
			FullRefreshOnly:        true,
			PhysicalUpdatesEnabled: false,
			Advancement:            "browser-only timed preview when enabled; no clock widget or device timer",
		},
	}
}

func DefaultConfig() Config {
	c := LegacyConfig()
	c.Scenes = []Scene{
		{ID: "weather", Kind: "weather", Title: "The week ahead", Accent: blue, Widgets: []string{"weather"}, WeatherUnit: "F"},
		{ID: "ambient", Kind: "ambient", Title: "Quiet horizon", Accent: green, Widgets: []string{"ambient"}, ArtStyle: "horizon"},
		{ID: "generative", Kind: "generative", Title: "Edition of the day", Accent: red, Widgets: []string{"generative"}, ArtStyle: "geometry"},
		{ID: "astronomy", Kind: "astronomy", Title: "Tonight’s sky", Accent: blue, Widgets: []string{"astronomy"}, SkyView: "tonight"},
		{ID: "museum", Kind: "museum", Title: "Personal museum", Accent: green, Widgets: []string{"museum"}, MuseumWork: "daily", MuseumCaption: true},
	}
	c.Rotation.PageIDs = []string{"weather", "ambient", "generative", "astronomy", "museum"}
	c.Rotation.IntervalMinutes = 60
	return c
}

func ValidateScene(scene Scene) error {
	if scene.ThemeID != "" && !themeIDPattern.MatchString(scene.ThemeID) {
		return errors.New("invalid page theme ID")
	}
	if scene.ID == "" || len(scene.ID) > 48 {
		return errors.New("page id must contain 1–48 characters")
	}
	for _, c := range scene.ID {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return errors.New("page id must use lowercase letters, numbers or hyphens")
		}
	}
	if scene.Kind != "agenda" && scene.Kind != "gallery" && scene.Kind != "weather" && scene.Kind != "ambient" && scene.Kind != "generative" && scene.Kind != "astronomy" && scene.Kind != "museum" && scene.Kind != "custom" && scene.Kind != "seasonal" {
		return errors.New("unsupported page kind")
	}
	if (scene.ID == "landscape" && scene.Kind != "seasonal") || (scene.ID == "agenda" || scene.ID == "gallery" || scene.ID == "weather" || scene.ID == "ambient" || scene.ID == "generative" || scene.ID == "astronomy" || scene.ID == "museum" || scene.ID == "custom" || scene.ID == "seasonal") && scene.Kind != scene.ID {
		return errors.New("kind must match the selected page id")
	}
	if scene.Template != "" {
		if scene.Kind != "agenda" {
			return errors.New("widget templates require an agenda page")
		}
		if _, err := LayoutSlots(scene.Template, len(scene.Widgets)); err != nil {
			return err
		}
	}
	if !utf8.ValidString(scene.Title) {
		return errors.New("title must be valid UTF-8")
	}
	title := strings.TrimSpace(scene.Title)
	if title == "" {
		return errors.New("title cannot be empty")
	}
	for _, char := range scene.Title {
		if unicode.IsControl(char) || char == 0xfffe || char == 0xffff {
			return errors.New("title cannot contain control characters")
		}
	}
	if utf8.RuneCountInString(scene.Title) > MaxTitleRunes {
		return fmt.Errorf("title must be %d characters or fewer", MaxTitleRunes)
	}
	accent := strings.ToUpper(scene.Accent)
	if !isInk(scene.Accent) || accent == inks[0].Hex || accent == inks[1].Hex {
		return errors.New("accent must be red, yellow, green, or blue from the device palette")
	}
	if len(scene.Widgets) == 0 || len(scene.Widgets) > MaxWidgets {
		return fmt.Errorf("choose between 1 and %d widgets", MaxWidgets)
	}
	seen := make(map[string]bool, len(scene.Widgets))
	for _, widget := range scene.Widgets {
		if widget != "agenda" && widget != "calendar" && widget != "gallery" && !(scene.Kind == "weather" && widget == "weather") && !(scene.Kind == "ambient" && widget == "ambient") && !(scene.Kind == "generative" && widget == "generative") && !(scene.Kind == "astronomy" && widget == "astronomy") && !(scene.Kind == "museum" && widget == "museum") && !(scene.Kind == "custom" && widget == "custom") && !(scene.Kind == "seasonal" && widget == "seasonal") {
			return fmt.Errorf("unsupported widget %q", widget)
		}
		if seen[widget] {
			return fmt.Errorf("widget %q is duplicated", widget)
		}
		seen[widget] = true
	}
	if scene.Kind == "gallery" && (len(scene.Widgets) != 1 || !seen["gallery"]) {
		return errors.New("gallery page must contain only the gallery widget")
	}
	if (scene.Kind == "weather" || scene.Kind == "ambient" || scene.Kind == "generative" || scene.Kind == "astronomy" || scene.Kind == "museum" || scene.Kind == "custom" || scene.Kind == "seasonal") && (len(scene.Widgets) != 1 || !seen[scene.Kind]) {
		return errors.New("office page must contain only its matching widget")
	}
	if scene.Kind == "weather" {
		if scene.WeatherUnit != "C" && scene.WeatherUnit != "F" {
			return errors.New("weather unit must be C or F")
		}
	} else if scene.WeatherUnit != "" {
		return errors.New("weather settings require a weather page")
	}
	if scene.Kind == "ambient" {
		if scene.ArtStyle != "horizon" && scene.ArtStyle != "grove" {
			return errors.New("unknown ambient art style")
		}
	} else if scene.Kind == "generative" {
		if scene.ArtStyle != "geometry" && scene.ArtStyle != "woodblock" {
			return errors.New("unknown generative art style")
		}
	} else if scene.ArtStyle != "" {
		return errors.New("art style requires an art page")
	}
	if scene.ArtDate != "" {
		d, e := time.Parse("2006-01-02", scene.ArtDate)
		if scene.Kind != "generative" || e != nil || d.Year() < 1970 || d.Year() > 2100 {
			return errors.New("art edition date must be YYYY-MM-DD in 1970–2100 on a generative page")
		}
	}
	if scene.Kind == "museum" {
		if !museumCollectionKnown(scene.MuseumCollection) {
			return errors.New("unknown museum collection")
		}
		if scene.MuseumWork != "daily" && !museumWorkKnown(scene.MuseumWork) {
			return errors.New("unknown museum artwork")
		}
	} else if scene.MuseumWork != "" || (scene.MuseumCaption && scene.Kind != "seasonal") || scene.MuseumCollection != "" || scene.MuseumContext {
		return errors.New("museum settings require a museum page")
	}
	if (scene.Kind == "seasonal" && !validSeasonalMode(scene.SeasonalMode)) || (scene.Kind != "seasonal" && scene.SeasonalMode != "") {
		return errors.New("season selection requires a seasonal art page")
	}
	if e := validateArtFrame(scene); e != nil {
		return e
	}
	if e := validateCustom(scene); e != nil {
		return e
	}
	if e := validateSky(scene); e != nil {
		return e
	}
	if len(scene.PhotoIDs) > MaxPhotos {
		return errors.New("gallery supports up to 32 photos")
	}
	if len(scene.PhotoIDs) > 0 || scene.PhotoFit != "" || scene.PhotoDither != "" || scene.PhotoIntervalMinutes != 0 {
		if scene.Kind != "gallery" {
			return errors.New("photo settings require a gallery page")
		}
		if scene.PhotoFit != "contain" && scene.PhotoFit != "cover" && scene.PhotoFit != "smart" {
			return errors.New("photo fit must be contain, cover or smart")
		}
		if scene.PhotoDither != "none" && scene.PhotoDither != "ordered" && scene.PhotoDither != "diffusion" {
			return errors.New("photo dither must be none, ordered or diffusion")
		}
		if scene.PhotoIntervalMinutes < MinPageIntervalMinutes || scene.PhotoIntervalMinutes > MaxPageIntervalMinutes {
			return errors.New("photo rotation interval must be 5–1440 minutes")
		}
		seenPhotos := map[string]bool{}
		for _, id := range scene.PhotoIDs {
			if !validPhotoID(id) || seenPhotos[id] {
				return errors.New("invalid or duplicate photo ID")
			}
			seenPhotos[id] = true
		}
	}
	if scene.UseCalendar || scene.CalendarDate != "" {
		if scene.Kind != "agenda" {
			return errors.New("calendar settings require an agenda page")
		}
		if scene.CalendarDate != "" {
			d, e := time.Parse("2006-01-02", scene.CalendarDate)
			if e != nil || d.Year() < 1970 || d.Year() > 2100 {
				return errors.New("calendar date must be YYYY-MM-DD in 1970–2100")
			}
		}
	}
	return nil
}

func ValidateRotation(model RotationModel, scenes []Scene) error {
	if !model.FullRefreshOnly {
		return errors.New("E1002 rotation must use full-screen refreshes")
	}
	if model.PhysicalUpdatesEnabled {
		return errors.New("physical updates are disabled until hardware is available")
	}
	if model.IntervalMinutes < MinPageIntervalMinutes || model.IntervalMinutes > MaxPageIntervalMinutes {
		return fmt.Errorf("page interval must be between %d and %d minutes", MinPageIntervalMinutes, MaxPageIntervalMinutes)
	}
	if len(model.PageIDs) < 1 || len(model.PageIDs) > 8 {
		return errors.New("rotation must contain between 1 and 8 pages")
	}
	known := make(map[string]bool, len(scenes))
	for _, scene := range scenes {
		known[scene.ID] = true
	}
	seen := make(map[string]bool, len(model.PageIDs))
	for _, id := range model.PageIDs {
		if !known[id] {
			return fmt.Errorf("rotation references unknown page %q", id)
		}
		if seen[id] {
			return fmt.Errorf("rotation page %q is duplicated", id)
		}
		seen[id] = true
	}
	return validateAdaptive(model.Adaptive, model.PageIDs)
}

// RefreshGate is the future device-side commit boundary. It allows only one
// full refresh at a time and collapses any number of busy-time requests into
// one latest-frame request. It is not connected to hardware in M1.
type RefreshGate struct {
	busy         bool
	queued       bool
	lastFinished time.Time
	minimumGap   time.Duration
}

type RefreshDecision string

const (
	RefreshStarted   RefreshDecision = "started-full-refresh"
	RefreshCoalesced RefreshDecision = "coalesced-latest-frame"
	RefreshDeferred  RefreshDecision = "deferred-until-safe"
)

func NewRefreshGate(minimumGap time.Duration) *RefreshGate {
	if minimumGap < 30*time.Second {
		minimumGap = 30 * time.Second
	}
	return &RefreshGate{minimumGap: minimumGap}
}

func (g *RefreshGate) Request(now time.Time) RefreshDecision {
	if g.busy {
		g.queued = true
		return RefreshCoalesced
	}
	if !g.lastFinished.IsZero() && now.Sub(g.lastFinished) < g.minimumGap {
		g.queued = true
		return RefreshDeferred
	}
	g.queued = false
	g.busy = true
	return RefreshStarted
}

// Complete ends a full refresh and reports whether a coalesced frame remains.
func (g *RefreshGate) Complete(now time.Time) bool {
	g.busy = false
	g.lastFinished = now
	return g.queued
}

// StartQueued begins the one pending full refresh after the cooldown. More
// requests while waiting continue to replace that same pending frame.
func (g *RefreshGate) StartQueued(now time.Time) bool {
	if g.busy || !g.queued || now.Sub(g.lastFinished) < g.minimumGap {
		return false
	}
	g.queued = false
	g.busy = true
	return true
}

func isInk(hex string) bool {
	for _, ink := range inks {
		if strings.EqualFold(hex, ink.Hex) {
			return true
		}
	}
	return false
}
