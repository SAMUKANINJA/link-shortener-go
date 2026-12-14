// Package web holds the browser UI, embedded into the binary at build time.
package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html assets
var files embed.FS

// FS returns the UI files rooted at this folder.
func FS() fs.FS { return files }
