//go:build !webembed

// Package web holds the built frontend. This is the variant without the build tag `webembed`:
// nothing is embedded, so the Go code builds and tests without a frontend build. See embed.go.
package web

import "io/fs"

// FS reports that no frontend is embedded.
func FS() (fs.FS, bool) { return nil, false }
