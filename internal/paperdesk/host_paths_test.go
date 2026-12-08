package paperdesk

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestHostPathsPreserveLegacyAndPrivateDefault(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "user config ☃")
	legacy := filepath.Join(root, "old workspace.json")
	p, e := hostPaths(cfg, legacy)
	if e != nil || p.Workspace != filepath.Join(cfg, "PaperDesk", "workspace.json") || p.Data != filepath.Join(cfg, "PaperDesk", "imports") {
		t.Fatal(p, e)
	}
	if e = os.WriteFile(legacy, []byte("legacy remains"), 0600); e != nil {
		t.Fatal(e)
	}
	p, e = hostPaths(cfg, legacy)
	if e != nil || p.Workspace != legacy {
		t.Fatal(p, e)
	}
	if e = atomicData(filepath.Join(cfg, "PaperDesk", "workspace.json"), []byte("new location")); e != nil {
		t.Fatal(e)
	}
	p, e = hostPaths(cfg, legacy)
	if e != nil || p.Workspace == legacy {
		t.Fatal(p, e)
	}
	old, e := os.ReadFile(legacy)
	if e != nil || !bytes.Equal(old, []byte("legacy remains")) {
		t.Fatal("legacy overwritten")
	}
}
func TestHostAtomicReplacementUnicodeAndFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "space and 雪")
	path := filepath.Join(dir, "snapshot file.json")
	committed, e := atomicWrite(path, []byte("first"), ".test-*")
	if e != nil || !committed {
		t.Fatal(committed, e)
	}
	committed, e = atomicWrite(path, []byte("second"), ".test-*")
	if e != nil || !committed {
		t.Fatal(committed, e)
	}
	b, e := os.ReadFile(path)
	if e != nil || string(b) != "second" {
		t.Fatal(string(b), e)
	}
	blocked := filepath.Join(dir, "directory as target")
	if e = os.Mkdir(blocked, 0700); e != nil {
		t.Fatal(e)
	}
	committed, e = atomicWrite(blocked, []byte("should not overwrite"), ".test-*")
	if e == nil || committed {
		t.Fatal("directory overwritten")
	}
	b, e = os.ReadFile(path)
	if e != nil || string(b) != "second" {
		t.Fatal("last good lost")
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 2 {
		t.Fatal("temporary file leaked", entries, e)
	}
}
