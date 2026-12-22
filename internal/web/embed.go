package web

import (
	"embed"
	"io/fs"
)

//go:embed dist/*
var assets embed.FS

func WebDistFS() fs.FS {
	webDist, err := fs.Sub(assets, "dist")
	if err != nil {
		panic(err)
	}

	return webDist
}
