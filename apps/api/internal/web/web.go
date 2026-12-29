package web

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

// files embeds the exported frontend. The dist directory is populated by the
// web-export build step; a placeholder keeps the embed valid when it is not.
//
//go:embed all:dist
var files embed.FS

// Assets returns the frontend filesystem to serve. It prefers the embedded
// export and falls back to dir on disk (used during development).
func Assets(dir string) fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err == nil {
		if _, statErr := fs.Stat(sub, "index.html"); statErr == nil {
			return sub
		}
	}
	if dir != "" {
		if _, statErr := os.Stat(filepath.Join(dir, "index.html")); statErr == nil {
			return os.DirFS(dir)
		}
	}
	if err == nil {
		return sub
	}
	return os.DirFS(dir)
}
