package paperdesk

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

const WorkspaceVersion = 15
const MaxWorkspaceBytes = 64 << 10

// Workspace is the editable part of the E1002 profile. The hardware profile
// remains server-owned and never comes from an editable document.
type Workspace struct {
	Version       int            `json:"version"`
	Revision      uint64         `json:"revision"`
	Scenes        []Scene        `json:"scenes"`
	Rotation      RotationModel  `json:"rotation"`
	ThemeDefault  string         `json:"themeDefault"`
	ThemeSchedule *ThemeSchedule `json:"themeSchedule,omitempty"`
	Themes        []Theme        `json:"themes,omitempty"`
	PhotoCuration *PhotoCuration `json:"photoCuration,omitempty"`
}

func DefaultWorkspace() Workspace {
	c := DefaultConfig()
	return Workspace{Version: WorkspaceVersion, Scenes: c.Scenes, Rotation: c.Rotation, ThemeDefault: OriginalTheme}
}

func ValidateWorkspace(w Workspace) error {
	if w.Version != WorkspaceVersion {
		return fmt.Errorf("unsupported workspace version %d", w.Version)
	}
	if len(w.Scenes) < 1 || len(w.Scenes) > 8 {
		return errors.New("workspace needs 1–8 pages")
	}
	ids := map[string]bool{}
	for _, scene := range w.Scenes {
		if err := ValidateScene(scene); err != nil {
			return fmt.Errorf("page %q: %w", scene.ID, err)
		}
		if ids[scene.ID] {
			return fmt.Errorf("duplicate page %q", scene.ID)
		}
		ids[scene.ID] = true
	}
	if len(w.Rotation.PageIDs) != len(w.Scenes) {
		return errors.New("rotation must include every page exactly once")
	}
	if e := validateWorkspaceThemes(w); e != nil {
		return e
	}
	if e := validatePhotoCuration(w.PhotoCuration); e != nil {
		return e
	}
	return ValidateRotation(w.Rotation, w.Scenes)
}

// DecodeWorkspace explicitly migrates the pre-template document format; newer
// versions are rejected rather than silently overwritten.
func DecodeWorkspace(r io.Reader) (Workspace, error) {
	var w Workspace
	data, err := io.ReadAll(io.LimitReader(r, MaxWorkspaceBytes+1))
	if err != nil {
		return w, err
	}
	if len(data) > MaxWorkspaceBytes {
		return w, errors.New("workspace exceeds 64 KiB")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return w, err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return w, errors.New("workspace must contain one JSON value")
	}
	if w.Version == 1 {
		w.Version = 2
		for i := range w.Scenes {
			w.Scenes[i].Template = ""
		}
		w.Rotation.Enabled = false
	}
	if w.Version == 2 {
		w.Version = 3
	}
	if w.Version == 3 {
		w.Version = 4
	}
	if w.Version == 4 {
		w.Version = 5
		w.ThemeDefault = OriginalTheme
		w.Themes = nil
		for i := range w.Scenes {
			w.Scenes[i].ThemeID = ""
		}
	}
	if w.Version == 5 {
		w.Version = 6
	}
	if w.Version == 6 {
		w.Version = 7
	}
	if w.Version == 7 {
		w.Version = 8
	}
	if w.Version == 8 {
		w.Version = 9
	}
	if w.Version == 9 {
		w.Version = 10
	}
	if w.Version == 10 {
		w.Version = 11
	}
	if w.Version == 11 {
		w.Version = 12
	}
	if w.Version == 12 {
		w.Version = 13
	}
	if w.Version == 13 {
		for i := range w.Scenes {
			s := &w.Scenes[i]
			if s.Kind != "landscape" {
				continue
			}
			s.Kind = "seasonal"
			s.Widgets = []string{"seasonal"}
			s.SeasonalMode = "auto"
			if s.Title == "Living Landscapes" {
				s.Title = "Seasonal Art"
			}
			if s.ArtFrame != nil {
				s.ArtFrame.Fit = "contain"
			}
			// Preserve the page ID, including the historical reserved landscape ID,
			// so interval order and adaptive rule references remain intact.
		}
		w.Version = 14
	}
	if w.Version == 14 {
		// The old full-area, uncustomized surround now follows the selected theme.
		// Deliberately chosen mat/border widths and colors stay fixed.
		for i := range w.Scenes {
			f := w.Scenes[i].ArtFrame
			if f != nil && f.Mat == 0 && f.Border == 0 && strings.EqualFold(f.MatInk, white) && strings.EqualFold(f.BorderInk, black) {
				f.ThemeInks = true
			}
		}
		w.Version = WorkspaceVersion
	}
	return w, ValidateWorkspace(w)
}

var ErrRevisionConflict = errors.New("workspace changed; reload the saved workspace before saving")

type WorkspaceStore struct {
	mu      sync.Mutex
	path    string
	current Workspace
}

func OpenWorkspace(path string) (*WorkspaceStore, error) {
	if path == "" {
		return nil, errors.New("workspace path is required")
	}
	s := &WorkspaceStore{path: path, current: DefaultWorkspace()}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s.current, err = DecodeWorkspace(f)
	if err != nil {
		return nil, fmt.Errorf("load %s: %w", path, err)
	}
	return s, nil
}

func (s *WorkspaceStore) Get() Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneWorkspace(s.current)
}
func cloneWorkspace(w Workspace) Workspace {
	w.Scenes = append([]Scene(nil), w.Scenes...)
	for i := range w.Scenes {
		w.Scenes[i].Widgets = append([]string(nil), w.Scenes[i].Widgets...)
		w.Scenes[i].PhotoIDs = append([]string(nil), w.Scenes[i].PhotoIDs...)
		w.Scenes[i].Composition = append([]CustomWidget(nil), w.Scenes[i].Composition...)
		if w.Scenes[i].ArtFrame != nil {
			f := *w.Scenes[i].ArtFrame
			w.Scenes[i].ArtFrame = &f
		}
		if w.Scenes[i].SkyLatitude != nil {
			v := *w.Scenes[i].SkyLatitude
			w.Scenes[i].SkyLatitude = &v
		}
		if w.Scenes[i].SkyLongitude != nil {
			v := *w.Scenes[i].SkyLongitude
			w.Scenes[i].SkyLongitude = &v
		}
	}
	w.Rotation.PageIDs = append([]string(nil), w.Rotation.PageIDs...)
	if w.Rotation.Adaptive != nil {
		a := *w.Rotation.Adaptive
		a.Rules = append([]SceneRule(nil), a.Rules...)
		w.Rotation.Adaptive = &a
	}
	w.Themes = append([]Theme(nil), w.Themes...)
	if w.ThemeSchedule != nil {
		d := *w.ThemeSchedule
		w.ThemeSchedule = &d
	}
	w.PhotoCuration = cloneCuration(w.PhotoCuration)
	return w
}

func (s *WorkspaceStore) Save(w Workspace) (Workspace, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ValidateWorkspace(w); err != nil {
		return Workspace{}, err
	}
	if w.Revision != s.current.Revision {
		return Workspace{}, ErrRevisionConflict
	}
	if w.Revision == ^uint64(0) {
		return Workspace{}, errors.New("workspace revision exhausted")
	}
	w.Revision++
	data, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return Workspace{}, err
	}
	data = append(data, '\n')
	if len(data) > MaxWorkspaceBytes {
		return Workspace{}, errors.New("workspace exceeds 64 KiB")
	}
	committed, err := atomicWrite(s.path, data, ".workspace-*")
	if committed {
		s.current = cloneWorkspace(w)
	}
	if err != nil {
		if committed {
			return Workspace{}, fmt.Errorf("workspace replaced but directory sync failed: %w", err)
		}
		return Workspace{}, err
	}

	return cloneWorkspace(w), nil
}
