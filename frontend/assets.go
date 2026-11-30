//go:build desktop

// Package frontend contains the compiled desktop UI.
package frontend

import (
	"embed"
	"io/fs"
)

//go:embed dist
var files embed.FS

func Assets() (fs.FS, error) { return fs.Sub(files, "dist") }
