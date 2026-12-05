// Package updates tells the admin which versions of Viy exist.
package updates

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// project is where releases live; no other address is ever shown.
const project = "https://github.com/Vide0Master/viy/"

type number struct{ major, minor, patch, dev int } // dev -1 is a release

var versionRe = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})(?:-dev\.(\d{1,9}))?$`)

func parse(s string) (number, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return number{}, false
	}
	n := number{dev: -1}
	n.major, _ = strconv.Atoi(m[1]) // digits, and few enough of them
	n.minor, _ = strconv.Atoi(m[2])
	n.patch, _ = strconv.Atoi(m[3])
	if m[4] != "" {
		n.dev, _ = strconv.Atoi(m[4])
	}
	return n, true
}

func (a number) compare(b number) int {
	// Dev builds come before the release they lead to.
	rank := func(n number) []int {
		if n.dev < 0 {
			return []int{n.major, n.minor, n.patch, 1, 0}
		}
		return []int{n.major, n.minor, n.patch, 0, n.dev}
	}
	return slices.Compare(rank(a), rank(b))
}

func (a number) less(b number) bool { return a.compare(b) < 0 }

// channel is "release", "dev", or "" for a local build.
func channel(installed string) string {
	n, ok := parse(installed)
	switch {
	case !ok:
		return ""
	case n.dev < 0:
		return "release"
	}
	return "dev"
}

type Release struct {
	Version string `json:"version"` // without v
	URL     string `json:"url"`     // "" if it is not on the project's pages
	Notes   string `json:"notes"`
}

type githubRelease struct {
	Tag        string `json:"tag_name"`
	URL        string `json:"html_url"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

type found struct {
	number number
	Release
}

// inChannel reads the releases a build of this channel may be told about.
func inChannel(channel string, r githubRelease) (found, bool) {
	n, ok := parse(r.Tag)
	if !ok || r.Draft || channel == "release" && (n.dev >= 0 || r.Prerelease) {
		return found{}, false
	}
	url := r.URL
	if !strings.HasPrefix(url, project) {
		url = ""
	}
	return found{n, Release{strings.TrimPrefix(r.Tag, "v"), url, r.Body}}, true
}

// newer picks what to tell about, newest first; latest is "" when nothing is newer.
func newer(installed string, all []githubRelease) (latest string, releases []Release) {
	current, ok := parse(installed)
	if !ok {
		return "", nil
	}
	var above []found
	for _, r := range all {
		if f, ok := inChannel(channel(installed), r); ok && current.less(f.number) {
			above = append(above, f)
		}
	}
	slices.SortFunc(above, func(a, b found) int { return b.number.compare(a.number) })
	for i, f := range above {
		// Dev notes add up since the last release, so only the newest build's are worth reading.
		if f.number.dev < 0 || i == 0 {
			releases = append(releases, f.Release)
		}
	}
	if len(releases) > 0 {
		latest = releases[0].Version
	}
	return latest, releases
}
