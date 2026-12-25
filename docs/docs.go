// Package docs holds the documents that ship inside the binary: the assistant's handbook tool
// reads them to explain BeeProject itself (internal/assistant, read_handbook), and the interface
// shows the illustrated guide under "Help" (Guide).
package docs

import "embed"

// Files are the shipped documents, by name without ".md".
//
//go:embed overview.md api.md deployment.md assistant.md
var files embed.FS

// Guide is the illustrated guide in guide/, a folder for each language with its pictures in img/.
//
//go:embed guide/*/*.md guide/*/img/*.webp
var Guide embed.FS

// Names lists the shipped documents in the order the handbook offers them.
var Names = []string{"overview", "api", "assistant", "deployment"}

// Read returns a shipped document, or "" for an unknown name.
func Read(name string) string {
	data, err := files.ReadFile(name + ".md")
	if err != nil {
		return ""
	}
	return string(data)
}
