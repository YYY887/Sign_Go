// Package webassets embeds the built Vue frontend in the desktop executable.
package webassets

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var built embed.FS

// Assets returns the embedded distribution without its dist prefix.
func Assets() (fs.FS, error) { return fs.Sub(built, "dist") }
