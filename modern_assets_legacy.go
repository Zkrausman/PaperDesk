//go:build !modernui

package main

import "io/fs"

func modernAssetFS() fs.FS { return nil }
