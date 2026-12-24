// Package docs holds the documents that ship inside the binary: the assistant's handbook tool
// reads them to explain BeeProject itself (internal/assistant, read_handbook).
package docs

import "embed"

// Files are the shipped documents, by name without ".md".
//
//go:embed overview.md api.md deployment.md assistant.md
var files embed.FS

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
