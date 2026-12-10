//go:build !embed_web

package main

import "io/fs"

const standaloneMode = false

func getEmbeddedWebFS() fs.FS {
	return nil
}
