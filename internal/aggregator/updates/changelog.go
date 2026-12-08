// Package updates carries the history of this build.
package updates

import "embed"

// The image build copies CHANGELOG.md into changelog/; all: keeps .gitkeep,
// so a build without it still works.
//
//go:embed all:changelog
var changelogFiles embed.FS

// Changelog is the history of this build, "" in a build made without the image.
func Changelog() string {
	data, _ := changelogFiles.ReadFile("changelog/CHANGELOG.md") // absent in local builds
	return string(data)
}
