package paperdesk

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestWorkspaceRestorePreviewConfirmAndReverse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	current := store.Get()
	current.Scenes[0].Title = "Original saved page"
	current, e = store.Save(current)
	if e != nil {
		t.Fatal(e)
	}
	before, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := NewContentHandler(fstest.MapFS{"web/index.html": &fstest.MapFile{Data: []byte("test")}}, store, NewLocalContent(filepath.Join(dir, "imports")))
	backup := httptest.NewRecorder()
	h.ServeHTTP(backup, httptest.NewRequest("GET", "/api/workspace/backup", nil))
	if backup.Code != 200 || !strings.Contains(backup.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("backup status %d", backup.Code)
	}
	exported, e := DecodeWorkspace(bytes.NewReader(backup.Body.Bytes()))
	if e != nil || exported.Scenes[0].Title != current.Scenes[0].Title {
		t.Fatal("backup invalid", e)
	}
	incoming := cloneWorkspace(current)
	incoming.Scenes[0].Title = "Restored page"
	incoming.Revision = 9999
	raw, _ := json.Marshal(incoming)
	preview := postJSON(h, "/api/workspace/restore-preview", raw)
	var p RestorePreview
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &p) != nil || p.Receipt == "" || p.Incoming.Scenes[0].Title != "Restored page" {
		t.Fatalf("preview %d: %s", preview.Code, preview.Body.String())
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(before, data) {
		t.Fatal("preview wrote the workspace")
	}
	commit := func(body []byte, receipt, confirm string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/workspace/restore-confirm", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-PaperDesk-Restore-Receipt", receipt)
		req.Header.Set("X-PaperDesk-Restore-Confirm", confirm)
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		return r
	}
	if r := commit(raw, p.Receipt, ""); r.Code != 400 {
		t.Fatalf("missing confirmation=%d", r.Code)
	}
	if r := commit(append(append([]byte(nil), raw...), ' '), p.Receipt, "restore"); r.Code != 409 {
		t.Fatalf("modified file status=%d", r.Code)
	}
	r := commit(raw, p.Receipt, "restore")
	var result RestoreResult
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || !result.Applied || result.Workspace.Revision != current.Revision+1 {
		t.Fatalf("restore %d: %s", r.Code, r.Body.String())
	}
	if filepath.Base(result.RecoveryFile) != result.RecoveryFile || !strings.HasPrefix(result.RecoveryFile, "paperdesk-before-restore-") {
		t.Fatal("invalid recovery filename")
	}
	recovery, e := os.ReadFile(filepath.Join(dir, result.RecoveryFile))
	if e != nil {
		t.Fatal(e)
	}
	if result.PreviousJSON != string(recovery) {
		t.Fatal("downloaded prior JSON differs from durable copy")
	}
	old, e := DecodeWorkspace(bytes.NewReader(recovery))
	if e != nil || old.Scenes[0].Title != current.Scenes[0].Title || old.Revision != current.Revision {
		t.Fatal("bad recovery", e)
	}
	if r := commit(raw, p.Receipt, "restore"); r.Code != 409 {
		t.Fatalf("replay=%d", r.Code)
	}
	reopened, e := OpenWorkspace(path)
	if e != nil || reopened.Get().Scenes[0].Title != "Restored page" {
		t.Fatal("restore not durable", e)
	}
	preview = postJSON(h, "/api/workspace/restore-preview", recovery)
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &p) != nil {
		t.Fatal("rollback preview failed")
	}
	if r := commit(recovery, p.Receipt, "restore"); r.Code != 200 {
		t.Fatalf("rollback %d: %s", r.Code, r.Body.String())
	}
	if got := store.Get(); got.Scenes[0].Title != current.Scenes[0].Title || got.Revision != current.Revision+2 {
		t.Fatal("rollback incorrect")
	}
}
func TestWorkspaceRestoreStaleMalformedAndBackupFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workspace.json")
	store, e := OpenWorkspace(path)
	if e != nil {
		t.Fatal(e)
	}
	w := store.Get()
	w, e = store.Save(w)
	if e != nil {
		t.Fatal(e)
	}
	h := NewHandler(fstest.MapFS{"web/index.html": &fstest.MapFile{Data: []byte("test")}}, store)
	bad := []byte(`{"secret-token-fixture":"secret"}`)
	if r := postJSON(h, "/api/workspace/restore-preview", bad); r.Code != 422 || strings.Contains(r.Body.String(), "secret") {
		t.Fatalf("bad preview %d: %s", r.Code, r.Body.String())
	}
	raw, _ := json.Marshal(w)
	var p RestorePreview
	r := postJSON(h, "/api/workspace/restore-preview", raw)
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &p) != nil {
		t.Fatal("preview failed")
	}
	w.Scenes[0].Title = "Concurrent edit"
	w, e = store.Save(w)
	if e != nil {
		t.Fatal(e)
	}
	confirm := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/workspace/restore-confirm", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-PaperDesk-Restore-Receipt", p.Receipt)
		req.Header.Set("X-PaperDesk-Restore-Confirm", "restore")
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		return r
	}
	if r := confirm(); r.Code != 409 || store.Get().Scenes[0].Title != "Concurrent edit" {
		t.Fatalf("stale restore %d", r.Code)
	}
	r = postJSON(h, "/api/workspace/restore-preview", raw)
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &p) != nil {
		t.Fatal("second preview failed")
	}
	// A parent which is a file makes backup creation fail, before replacement.
	block := filepath.Join(dir, "blocked-parent")
	if e = os.WriteFile(block, []byte("fixture"), 0600); e != nil {
		t.Fatal(e)
	}
	store.path = filepath.Join(block, "workspace.json")
	if r := confirm(); r.Code != 500 || store.Get().Scenes[0].Title != "Concurrent edit" {
		t.Fatalf("backup failure %d", r.Code)
	}
}

func TestWorkspaceRestoreReceiptExpiryAndMigration(t *testing.T) {
	dir := t.TempDir()
	store, e := OpenWorkspace(filepath.Join(dir, "workspace.json"))
	if e != nil {
		t.Fatal(e)
	}
	w := store.Get()
	w.Version = 14
	w.Revision = 42
	raw, _ := json.Marshal(w)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	p, e := store.previewRestore(raw, now)
	if e != nil || p.Incoming.Version != WorkspaceVersion || p.Incoming.Revision != 0 {
		t.Fatal("migration", e)
	}
	if _, e = store.confirmRestore(raw, p.Receipt, now.Add(restoreReceiptLifetime)); e != errRestoreReceipt {
		t.Fatal("expired receipt", e)
	}
	p, e = store.previewRestore(raw, now)
	if e != nil {
		t.Fatal(e)
	}
	other, e := store.previewRestore(raw, now)
	if e != nil || p.Receipt == other.Receipt {
		t.Fatal("receipt collision", e)
	}
	if _, e = store.confirmRestore(raw, p.Receipt, now); e != errRestoreReceipt {
		t.Fatal("superseded receipt", e)
	}
	if _, e = store.confirmRestore(raw, "", now); e != errRestoreReceipt {
		t.Fatal("missing receipt", e)
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 0 {
		t.Fatal("invalid confirmations wrote files", e)
	}
	result, e := store.confirmRestore(raw, other.Receipt, now)
	if e != nil || !result.Applied || result.Workspace.Version != WorkspaceVersion || result.Workspace.Revision != 1 {
		t.Fatal("migrated restore", e)
	}
	if _, e = store.previewRestore(bytes.Repeat([]byte("x"), MaxWorkspaceBytes+1), now); e != errRestoreInput {
		t.Fatal("oversized backup accepted")
	}
	if _, e = store.previewRestore(append(raw, []byte("{}")...), now); e != errRestoreInput {
		t.Fatal("trailing value accepted")
	}
	w.Version = WorkspaceVersion + 1
	future, _ := json.Marshal(w)
	if _, e = store.previewRestore(future, now); e != errRestoreInput {
		t.Fatal("future backup accepted")
	}
}

func TestWorkspaceRestoreReplacementNativePreview(t *testing.T) {
	dir := t.TempDir()
	store, err := OpenWorkspace(filepath.Join(dir, "workspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	incoming := store.Get()
	incoming.ThemeDefault = "midnight"
	ids := incoming.Rotation.PageIDs
	incoming.Rotation.PageIDs = append([]string{ids[len(ids)-1]}, ids[:len(ids)-1]...)
	raw, err := json.Marshal(incoming)
	if err != nil {
		t.Fatal(err)
	}
	h := NewContentHandler(fstest.MapFS{"web/index.html": &fstest.MapFile{Data: []byte("test")}}, store, NewLocalContent(filepath.Join(dir, "imports")))
	preview := postJSON(h, "/api/workspace/restore-preview", raw)
	var result RestorePreview
	if preview.Code != 200 || json.Unmarshal(preview.Body.Bytes(), &result) != nil {
		t.Fatalf("preview failed: %d", preview.Code)
	}
	if result.Replacement.Pages[0].Kind != "museum" {
		t.Fatal("preview order did not match replacement rotation")
	}
	var scene Scene
	for _, candidate := range result.Incoming.Scenes {
		if candidate.ID == result.Replacement.Pages[0].ID {
			scene = candidate
			break
		}
	}
	theme, err := ResolveTheme(result.Incoming, scene)
	if err != nil || theme == nil || theme.ID != "midnight" {
		t.Fatal("replacement theme unavailable", err)
	}
	payload, err := json.Marshal(map[string]any{"scene": scene, "theme": theme, "photoIndex": 0})
	if err != nil {
		t.Fatal(err)
	}
	frame := postJSON(h, "/api/render-content", payload)
	if frame.Code != 200 || frame.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("replacement preview status %d", frame.Code)
	}
	wire, err := PackFramePNG(frame.Body.Bytes())
	if err != nil || ValidateFrame(wire) != nil {
		t.Fatal("replacement preview did not meet native six-ink frame contract", err)
	}
	if store.Get().ThemeDefault == "midnight" {
		t.Fatal("preview modified saved theme")
	}
	if _, err := os.Stat(filepath.Join(dir, "workspace.json")); !os.IsNotExist(err) {
		t.Fatalf("preview created workspace: %v", err)
	}
}
