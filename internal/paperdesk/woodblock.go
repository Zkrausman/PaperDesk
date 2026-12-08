package paperdesk

import (
	"strings"
	"time"
	"unicode"
)

func weatherThemeKnown(v string) bool {
	return v == "" || v == "clear" || v == "wind" || v == "rain" || v == "snow"
}
func weatherThemeRank(v string) int {
	switch v {
	case "clear":
		return 1
	case "wind":
		return 2
	case "rain":
		return 3
	case "snow":
		return 4
	}
	return 0
}

// Interpret only explicit words in the already-fetched daily forecast. Neither
// temperature nor precipitation probability identifies precipitation type.
func forecastWeatherTheme(short string) string {
	if len(short) > 160 {
		return ""
	}
	words := strings.FieldsFunc(strings.ToLower(short), func(r rune) bool { return !unicode.IsLetter(r) })
	best := ""
	for _, word := range words {
		next := ""
		switch word {
		case "snow", "snowy", "flurries", "blizzard":
			next = "snow"
		case "rain", "rainy", "drizzle", "thunderstorm", "thunderstorms":
			next = "rain"
		case "windy", "breezy", "gusty":
			next = "wind"
		case "clear", "sunny":
			next = "clear"
		case "sleet", "hail", "freezing", "wintry":
			return "" // ambiguous/mixed precipitation, no artistic inference
		}
		if weatherThemeRank(next) > weatherThemeRank(best) {
			best = next
		}
	}
	return best
}

var woodblockThemes = map[string]string{"clear": "red-fuji", "wind": "ejiri", "rain": "shono-rain", "snow": "kanbara-snow", "twilight": "ryogoku-twilight"}

func woodblockWeatherTheme(w *WeatherSnapshot, status WeatherStatus, p OfficeProfile, now time.Time) (string, string) {
	if w == nil || !status.Available || status.Stale || status.Synthetic || w.Synthetic || w.Status(now).Stale || status.Problem != "" {
		return "", "daily rotation · forecast missing, stale or synthetic"
	}
	loc, e := calendarZone(w.Zone)
	if e != nil {
		return "", "daily rotation · forecast timezone unavailable"
	}
	day := now.In(loc).Format("2006-01-02")
	for _, d := range w.Days {
		if d.Date != day {
			continue
		}
		if d.Theme == "" || !weatherThemeKnown(d.Theme) {
			return "", "daily rotation · no explicit forecast theme"
		}
		// Twilight is approximate evening solar geometry for a matching,
		// explicitly saved location. Rain/snow/wind take priority.
		if d.Theme == "clear" && p.Configured && ValidateOfficeProfile(p) == nil && p.City == w.Place && p.Zone == w.Zone && solarAbove(now.Add(-45*time.Minute), p.Latitude, p.Longitude) && !solarAbove(now.Add(45*time.Minute), p.Latitude, p.Longitude) {
			return "twilight", "approximate evening twilight · fresh clear forecast"
		}
		return d.Theme, "fresh daily forecast theme · " + d.Theme
	}
	return "", "daily rotation · no forecast for this day"
}
func woodblockCandidates(now time.Time, w *WeatherSnapshot, status WeatherStatus, p OfficeProfile) ([]MuseumWork, string, error) {
	group, e := museumCandidates("daily", "woodblock", now)
	if e != nil {
		return nil, "", e
	}
	theme, reason := woodblockWeatherTheme(w, status, p, now)
	id := woodblockThemes[theme]
	if id != "" {
		for i, item := range group {
			if item.ID == id {
				next := []MuseumWork{item}
				next = append(next, group[:i]...)
				next = append(next, group[i+1:]...)
				return next, reason, nil
			}
		}
	}
	return group, reason, nil
}

// Reuses cache-only WeatherState; never changes provider settings, triggers a
// fetch, or sends coordinates. Same candidate selection for render and details.
func (c *LocalContent) museumDecision(selection, collection string, now time.Time) ([]MuseumWork, string, error) {
	if selection != "daily" || collection != "woodblock" {
		items, e := museumCandidates(selection, collection, now)
		return items, "", e
	}
	w, status, e := c.WeatherState(now)
	if e != nil {
		w = nil
		status = WeatherStatus{}
	}
	p, e := c.Office.Profile()
	if e != nil {
		p = OfficeProfile{}
	}
	return woodblockCandidates(now, w, status, p)
}
func (c *LocalContent) renderMuseum(s Scene, t *Theme) ([]byte, error) {
	if e := ValidateScene(s); e != nil {
		return nil, e
	}
	candidates, _, e := c.museumDecision(s.MuseumWork, s.MuseumCollection, c.now())
	if e != nil {
		return nil, e
	}
	return renderMuseumResolved(s, candidates, t)
}
