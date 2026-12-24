//go:build webembed

// Package web holds the built frontend. With the build tag `webembed` (set by `make build`) the
// SvelteKit build in web/build is compiled into the binary; without it (plain `go build`,
// `go test`, a checkout where the frontend was never built) the package compiles all the same
// and the server shows a placeholder page, see embed_placeholder.go.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

// FS returns the built frontend (the content of web/build) and true.
func FS() (fs.FS, bool) {
	sub, err := fs.Sub(build, "build")
	if err != nil {
		return nil, false
	}
	return sub, true
}
