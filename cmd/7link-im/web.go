package main

import (
	"embed"
	"io/fs"
)

//go:embed all:webdist
var webDist embed.FS

func embeddedWeb() fs.FS {
	files, err := fs.Sub(webDist, "webdist")
	if err != nil {
		panic(err)
	}
	return files
}
