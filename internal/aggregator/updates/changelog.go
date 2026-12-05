package updates

import "embed"

// publish.yml writes changelog/CHANGELOG.md before building; all: keeps .gitkeep,
// so a build without it still works.
//
//go:embed all:changelog
var changelogFiles embed.FS

// Changelog is the history of this build, "" if it was not published.
func Changelog() string {
	data, _ := changelogFiles.ReadFile("changelog/CHANGELOG.md") // absent in local builds
	return string(data)
}
