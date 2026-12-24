// Package web holds the built browser app.
package web

import (
	"embed"
	"encoding/json"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

//go:embed package.json
var manifest []byte

// Version returns the version of the app, which is kept in package.json.
func Version() string {
	var content struct{ Version string }
	if err := json.Unmarshal(manifest, &content); err != nil {
		panic(err)
	}
	return content.Version
}

// Files returns the contents of the build directory.
func Files() fs.FS {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err)
	}
	return files
}
