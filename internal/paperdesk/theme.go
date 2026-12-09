package paperdesk

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const OriginalTheme = "original"
const MaxCustomThemes = 12
const MaxThemeBytes = 4096

type Theme struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Background string `json:"background"`
	Text       string `json:"text"`
	Accent     string `json:"accent"`
	Secondary  string `json:"secondary"`
}

var themeIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
var themePresets = []Theme{
	{"newspaper", "Newspaper", white, black, black, blue},
	{"midnight", "Midnight", black, white, yellow, green},
	{"japanese-ink", "Japanese ink", white, black, red, black},
	{"bauhaus", "Bauhaus", yellow, black, blue, black},
	{"museum-linen", "Museum linen", white, black, green, blue},
	{"blueprint", "Blueprint", blue, white, white, yellow},
}

func ThemePresets() []Theme { return append([]Theme(nil), themePresets...) }
func presetTheme(id string) (Theme, bool) {
	for _, t := range themePresets {
		if t.ID == id {
			return t, true
		}
	}
	return Theme{}, false
}
func contrastLum(ink string) float64 {
	n, e := strconv.ParseUint(strings.TrimPrefix(ink, "#"), 16, 24)
	if e != nil {
		return 0
	}
	v := 0.
	for i, w := range []float64{.2126, .7152, .0722} {
		f := float64((n>>uint((2-i)*8))&255) / 255
		if f <= .04045 {
			f /= 12.92
		} else {
			f = math.Pow((f+.055)/1.055, 2.4)
		}
		v += w * f
	}
	return v
}
func ThemeContrast(a, b string) float64 {
	x, y := contrastLum(a), contrastLum(b)
	return (math.Max(x, y) + .05) / (math.Min(x, y) + .05)
}
func normalizedTheme(t Theme) Theme {
	t.Background = strings.ToUpper(t.Background)
	t.Text = strings.ToUpper(t.Text)
	t.Accent = strings.ToUpper(t.Accent)
	t.Secondary = strings.ToUpper(t.Secondary)
	return t
}
func ValidateTheme(t Theme) error {
	if !themeIDPattern.MatchString(t.ID) || t.ID == OriginalTheme {
		return errors.New("theme ID must be a lowercase identifier")
	}
	if !utf8.ValidString(t.Name) || strings.TrimSpace(t.Name) != t.Name || t.Name == "" || utf8.RuneCountInString(t.Name) > 40 {
		return errors.New("theme name must contain 1–40 characters")
	}
	for _, r := range t.Name {
		if unicode.IsControl(r) || r == 0xfffe || r == 0xffff {
			return errors.New("theme name cannot contain control characters")
		}
	}
	for _, ink := range []string{t.Background, t.Text, t.Accent, t.Secondary} {
		if !isInk(ink) {
			return errors.New("theme roles must use the six display inks")
		}
	}
	if ThemeContrast(t.Text, t.Background) < 4.5 {
		return errors.New("text/background contrast must be at least 4.5:1")
	}
	if ThemeContrast(t.Accent, t.Background) < 3 {
		return errors.New("accent/background contrast must be at least 3:1")
	}
	if ThemeContrast(t.Secondary, t.Background) < 3 {
		return errors.New("secondary/background contrast must be at least 3:1")
	}
	return nil
}
func validateWorkspaceThemes(w Workspace) error {
	if len(w.Themes) > MaxCustomThemes {
		return fmt.Errorf("at most %d custom themes", MaxCustomThemes)
	}
	known := map[string]bool{OriginalTheme: true}
	names := map[string]bool{}
	for _, t := range themePresets {
		known[t.ID] = true
		names[strings.ToLower(t.Name)] = true
	}
	for _, t := range w.Themes {
		if e := ValidateTheme(t); e != nil {
			return e
		}
		name := strings.ToLower(t.Name)
		if !strings.HasPrefix(t.ID, "custom-") || known[t.ID] || names[name] {
			return errors.New("custom theme IDs and names must be unique; preset names are reserved")
		}
		known[t.ID] = true
		names[name] = true
	}
	if w.ThemeDefault == "" || !known[w.ThemeDefault] {
		return errors.New("workspace default theme is unknown")
	}
	if w.ThemeSchedule != nil && (!known[w.ThemeSchedule.DayTheme] || !known[w.ThemeSchedule.NightTheme]) {
		return errors.New("day and night themes must reference known palettes")
	}
	for _, s := range w.Scenes {
		if s.ThemeID != "" && !known[s.ThemeID] {
			return fmt.Errorf("page %q references unknown theme", s.ID)
		}
	}
	return nil
}

// ResolveTheme returns nil for original artwork/chrome (no transformation).
func ResolveTheme(w Workspace, s Scene) (*Theme, error) {
	id := s.ThemeID
	if id == "" {
		id = w.ThemeDefault
	}
	if id == "" || id == OriginalTheme {
		return nil, nil
	}
	if t, ok := presetTheme(id); ok {
		return &t, nil
	}
	for _, t := range w.Themes {
		if t.ID == id {
			n := normalizedTheme(t)
			return &n, nil
		}
	}
	return nil, errors.New("unknown page theme")
}

type ThemeFile struct {
	Version int   `json:"version"`
	Theme   Theme `json:"theme"`
}

func DecodeThemeFile(data []byte) (Theme, error) {
	if len(data) > MaxThemeBytes {
		return Theme{}, errors.New("theme file exceeds 4 KiB")
	}
	var f ThemeFile
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&f) != nil {
		return Theme{}, errors.New("invalid theme JSON")
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return Theme{}, errors.New("expected one theme object")
	}
	if f.Version != 1 {
		return Theme{}, errors.New("unsupported theme file version")
	}
	if e := ValidateTheme(f.Theme); e != nil {
		return Theme{}, e
	}
	return normalizedTheme(f.Theme), nil
}
func themeForRequest(s Scene, provided *Theme, store *WorkspaceStore, contents ...*LocalContent) (*Theme, error) {
	if provided != nil {
		t := normalizedTheme(*provided)
		if e := ValidateTheme(t); e != nil {
			return nil, e
		}
		if s.ThemeID == OriginalTheme || s.ThemeID != "" && s.ThemeID != t.ID {
			return nil, errors.New("theme does not match page selection")
		}
		return &t, nil
	}
	if store != nil {
		w := store.Get()
		if s.ThemeID == "" && w.ThemeSchedule != nil && w.ThemeSchedule.Enabled {
			p := OfficeProfile{}
			now := time.Now()
			if len(contents) > 0 && contents[0] != nil {
				c := contents[0]
				now = c.now()
				if profile, e := c.Office.Profile(); e == nil {
					p = profile
				}
			}
			return ResolveThemeAt(w, s, p, now)
		}
		return ResolveTheme(w, s)
	}
	return ResolveTheme(Workspace{ThemeDefault: OriginalTheme}, s)
}
