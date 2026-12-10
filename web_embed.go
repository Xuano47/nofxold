//go:build embed_web

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:web/dist
var rawEmbeddedWebFS embed.FS

const standaloneMode = true

func getEmbeddedWebFS() fs.FS {
	sub, err := fs.Sub(rawEmbeddedWebFS, "web/dist")
	if err != nil {
		return nil
	}
	return sub
}
