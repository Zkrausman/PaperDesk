package paperdesk

import (
	"errors"
	"os"
	"path/filepath"
)

type HostPaths struct{ Workspace, Data string }

// Host defaults live in Go's per-user configuration directory. Preserve an
// explicitly existing old cwd-relative workspace if no new workspace exists;
// never move or overwrite it during startup.
func DefaultHostPaths() (HostPaths, error) {
	dir, e := os.UserConfigDir()
	if e != nil {
		return HostPaths{}, e
	}
	return hostPaths(dir, filepath.Join(".paperdesk", "workspace.json"))
}
func hostPaths(configDir, legacy string) (HostPaths, error) {
	if configDir == "" {
		return HostPaths{}, errors.New("user configuration directory unavailable")
	}
	root := filepath.Join(configDir, "PaperDesk")
	p := HostPaths{Workspace: filepath.Join(root, "workspace.json"), Data: filepath.Join(root, "imports")}
	if _, e := os.Stat(p.Workspace); errors.Is(e, os.ErrNotExist) {
		if _, oldErr := os.Stat(legacy); oldErr == nil {
			p.Workspace = legacy
		} else if !errors.Is(oldErr, os.ErrNotExist) {
			return HostPaths{}, oldErr
		}
	} else if e != nil {
		return HostPaths{}, e
	}
	return p, nil
}
