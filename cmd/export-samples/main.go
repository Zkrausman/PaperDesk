package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"paperdesk/internal/paperdesk"
)

func main() {
	outDir := flag.String("out", "samples", "directory for rendered SVG preview frames")
	m2 := flag.Bool("m2", false, "render additional editable layout templates")
	flag.Parse()
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fatal(err)
	}
	scenes := paperdesk.DefaultConfig().Scenes
	if *m2 {
		base := scenes[0]
		mirror := base
		mirror.ID = "mirror-dashboard"
		mirror.Title = "The quiet side of Monday"
		mirror.Template = "mirror"
		mirror.Accent = "#39769B"
		feature := base
		feature.ID = "gallery-feature"
		feature.Title = "Make room for beautiful things"
		feature.Template = "classic"
		feature.Accent = "#588469"
		feature.Widgets = []string{"gallery", "agenda", "calendar"}
		columns := base
		columns.ID = "three-column"
		columns.Title = "A little space for everything"
		columns.Template = "columns"
		columns.Accent = "#D85045"
		scenes = []paperdesk.Scene{mirror, feature, columns, scenes[1]}
	}
	for _, scene := range scenes {
		svg, err := paperdesk.RenderSVG(scene)
		if err != nil {
			fatal(err)
		}
		path := filepath.Join(*outDir, scene.ID+".svg")
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if os.IsExist(err) {
				info, statErr := os.Lstat(path)
				if statErr == nil && info.Mode().IsRegular() {
					existing, readErr := os.ReadFile(path)
					if readErr == nil && bytes.Equal(existing, []byte(svg)) {
						fmt.Println(path)
						continue
					}
				}
				fatal(fmt.Errorf("refusing to overwrite existing sample %s", path))
			}
			fatal(fmt.Errorf("create %s: %w", path, err))
		}
		if _, err := file.WriteString(svg); err != nil {
			_ = file.Close()
			fatal(fmt.Errorf("write %s: %w", path, err))
		}
		if err := file.Close(); err != nil {
			fatal(fmt.Errorf("close %s: %w", path, err))
		}
		fmt.Println(path)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
