package paperdesk

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var (
	errRestoreInput   = errors.New("backup is invalid or unsupported; select a valid workspace JSON file (64 KiB maximum)")
	errRestoreReceipt = errors.New("restore preview expired or changed; preview the same file again")
	errRestoreBackup  = errors.New("could not create the pre-restore recovery file; saved workspace was not replaced")
	errRestoreSave    = errors.New("restore could not be fully verified; reload the saved workspace before continuing")
)

const restoreReceiptLifetime = 10 * time.Minute

type restoreReceipt struct {
	token    string
	digest   [32]byte
	revision uint64
	expires  time.Time
}

type restorePage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}
type RestoreSummary struct {
	Pages           []restorePage `json:"pages"`
	ThemeDefault    string        `json:"themeDefault"`
	CustomThemes    int           `json:"customThemes"`
	IntervalMinutes int           `json:"intervalMinutes"`
	RotationEnabled bool          `json:"rotationEnabled"`
	Adaptive        bool          `json:"adaptive"`
	DayNight        bool          `json:"dayNight"`
	PhotoReferences int           `json:"photoReferences"`
	CalendarPages   int           `json:"calendarPages"`
}
type RestorePreview struct {
	Receipt     string         `json:"receipt"`
	Current     RestoreSummary `json:"current"`
	Replacement RestoreSummary `json:"replacement"`
	Incoming    Workspace      `json:"incoming"`
}
type RestoreResult struct {
	Applied      bool       `json:"applied"`
	Workspace    *Workspace `json:"workspace,omitempty"`
	PreviousJSON string     `json:"previousJSON,omitempty"`
	RecoveryFile string     `json:"recoveryFile,omitempty"`
	Error        string     `json:"error,omitempty"`
}

func workspaceBytes(w Workspace) ([]byte, error) {
	data, err := json.MarshalIndent(w, "", "  ")
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')
	if len(data) > MaxWorkspaceBytes {
		return nil, errors.New("workspace exceeds 64 KiB")
	}
	return data, nil
}
func restoreSummary(w Workspace) RestoreSummary {
	s := RestoreSummary{ThemeDefault: w.ThemeDefault, CustomThemes: len(w.Themes), IntervalMinutes: w.Rotation.IntervalMinutes, RotationEnabled: w.Rotation.Enabled, Adaptive: w.Rotation.Adaptive != nil, DayNight: w.ThemeSchedule != nil && w.ThemeSchedule.Enabled}
	for _, id := range w.Rotation.PageIDs {
		for _, p := range w.Scenes {
			if p.ID == id {
				s.Pages = append(s.Pages, restorePage{ID: p.ID, Title: p.Title, Kind: p.Kind})
				s.PhotoReferences += len(p.PhotoIDs)
				if p.UseCalendar {
					s.CalendarPages++
				}
				break
			}
		}
	}
	return s
}
func decodeRestore(raw []byte) (Workspace, error) {
	if len(raw) == 0 || len(raw) > MaxWorkspaceBytes {
		return Workspace{}, errRestoreInput
	}
	w, e := DecodeWorkspace(bytes.NewReader(raw))
	if e != nil {
		return Workspace{}, errRestoreInput
	}
	return w, nil
}
func (s *WorkspaceStore) previewRestore(raw []byte, now time.Time) (RestorePreview, error) {
	incoming, e := decodeRestore(raw)
	if e != nil {
		return RestorePreview{}, e
	}
	var entropy [24]byte
	if _, e = rand.Read(entropy[:]); e != nil {
		return RestorePreview{}, e
	}
	token := hex.EncodeToString(entropy[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current.Revision == ^uint64(0) {
		return RestorePreview{}, errRestoreInput
	}
	incoming.Revision = s.current.Revision
	next := incoming
	next.Revision++
	if _, e = workspaceBytes(next); e != nil {
		return RestorePreview{}, errRestoreInput
	}
	s.restore = &restoreReceipt{token: token, digest: sha256.Sum256(raw), revision: s.current.Revision, expires: now.Add(restoreReceiptLifetime)}
	return RestorePreview{Receipt: token, Current: restoreSummary(s.current), Replacement: restoreSummary(incoming), Incoming: incoming}, nil
}

// Recovery files are immutable, unique sibling files. Their contents include
// only the previous saved workspace, not imports, provider settings or tokens.
func writeRecoveryFile(path string, previous Workspace) (string, string, error) {
	data, e := workspaceBytes(previous)
	if e != nil {
		return "", "", e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return "", "", e
	}
	f, e := os.CreateTemp(dir, "paperdesk-before-restore-*.json")
	if e != nil {
		return "", "", e
	}
	name := f.Name()
	complete := false
	defer func() {
		_ = f.Close()
		if !complete {
			_ = os.Remove(name)
		}
	}()
	if _, e = f.Write(data); e != nil {
		return "", "", e
	}
	if e = f.Sync(); e != nil {
		return "", "", e
	}
	if e = f.Close(); e != nil {
		return "", "", e
	}
	if e = syncPersistedDirectory(dir); e != nil {
		return "", "", e
	}
	complete = true
	return filepath.Base(name), string(data), nil
}
func (s *WorkspaceStore) confirmRestore(raw []byte, token string, now time.Time) (RestoreResult, error) {
	incoming, e := decodeRestore(raw)
	if e != nil {
		return RestoreResult{}, e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	receipt := s.restore
	if receipt == nil || token == "" || token != receipt.token || sha256.Sum256(raw) != receipt.digest || receipt.revision != s.current.Revision || !now.Before(receipt.expires) {
		return RestoreResult{}, errRestoreReceipt
	}
	// Consume the receipt before attempting any persistence; no retry can
	// accidentally repeat a restore with a stale confirmation.
	s.restore = nil
	previous := cloneWorkspace(s.current)
	incoming.Revision = previous.Revision
	if previous.Revision == ^uint64(0) {
		return RestoreResult{}, errRestoreInput
	}
	next := incoming
	next.Revision++
	if _, e = workspaceBytes(next); e != nil {
		return RestoreResult{}, errRestoreInput
	}
	name, previousJSON, e := writeRecoveryFile(s.path, previous)
	if e != nil {
		return RestoreResult{}, errRestoreBackup
	}
	result := RestoreResult{PreviousJSON: previousJSON, RecoveryFile: name}
	saved, e := s.saveLocked(incoming)
	if e != nil {
		// saveLocked updates in-memory state at the replacement commit point,
		// including a failure to sync the parent after atomic replacement.
		if s.current.Revision != previous.Revision {
			current := cloneWorkspace(s.current)
			result.Applied = true
			result.Workspace = &current
		}
		return result, errRestoreSave
	}
	result.Applied = true
	result.Workspace = &saved
	return result, nil
}
func restoreRequestBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	mimeType, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || mimeType != "application/json" {
		return nil, errors.New("backup must be application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxWorkspaceBytes)
	raw, e := io.ReadAll(r.Body)
	if e != nil {
		return nil, errRestoreInput
	}
	return raw, nil
}
func workspaceRestoreRoutes(mux *http.ServeMux, store *WorkspaceStore) {
	mux.HandleFunc("GET /api/workspace/backup", func(w http.ResponseWriter, _ *http.Request) {
		data, e := workspaceBytes(store.Get())
		if e != nil {
			writeError(w, 500, "saved workspace backup is unavailable")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="paperdesk-workspace.json"`)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /api/workspace/restore-preview", func(w http.ResponseWriter, r *http.Request) {
		raw, e := restoreRequestBody(w, r)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		result, e := store.previewRestore(raw, time.Now())
		if e != nil {
			if errors.Is(e, errRestoreInput) {
				writeError(w, 422, e.Error())
			} else {
				writeError(w, 500, "restore preview unavailable")
			}
			return
		}
		writeJSON(w, 200, result)
	})
	mux.HandleFunc("POST /api/workspace/restore-confirm", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-PaperDesk-Restore-Confirm") != "restore" {
			writeError(w, 400, "explicit restore confirmation is required")
			return
		}
		raw, e := restoreRequestBody(w, r)
		if e != nil {
			writeError(w, 400, e.Error())
			return
		}
		result, e := store.confirmRestore(raw, r.Header.Get("X-PaperDesk-Restore-Receipt"), time.Now())
		if e != nil {
			switch {
			case errors.Is(e, errRestoreInput):
				writeError(w, 422, e.Error())
			case errors.Is(e, errRestoreReceipt):
				writeError(w, 409, e.Error())
			default:
				result.Error = e.Error()
				writeJSON(w, 500, result)
			}
			return
		}
		writeJSON(w, 200, result)
	})
}
