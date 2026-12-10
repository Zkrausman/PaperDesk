//go:build modernui

package main

import (
	"embed"
	"io/fs"
)

// The explicit build tag requires a previously built Vite production bundle.
//
//go:embed frontend/dist/*
var modernUIFiles embed.FS

func modernAssetFS() fs.FS {
	bundle, err := fs.Sub(modernUIFiles, "frontend/dist")
	if err != nil {
		panic(err)
	}
	return bundle
}
