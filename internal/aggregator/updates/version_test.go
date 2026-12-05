package updates

import (
	"slices"
	"testing"
)

func TestOrder(t *testing.T) {
	ordered := []string{"0.0.9", "0.1.0-dev.5", "0.1.0-dev.40", "v0.1.0", "0.1.1-dev.1", "0.2.0", "0.10.0", "1.0.0"}
	for i := 1; i < len(ordered); i++ {
		a, okA := parse(ordered[i-1])
		b, okB := parse(ordered[i])
		if !okA || !okB || !a.less(b) || b.less(a) {
			t.Fatal(ordered[i-1], ordered[i])
		}
	}
	for _, bad := range []string{"", "dev", "ci", "0.1", "1.2.3-rc.1", "v1.2.3x", "99999999999999999999.0.0"} {
		if _, ok := parse(bad); ok || channel(bad) != "" {
			t.Fatal(bad)
		}
	}
	if channel("0.1.0") != "release" || channel("0.1.1-dev.4") != "dev" {
		t.Fatal(channel("0.1.0"), channel("0.1.1-dev.4"))
	}
}

func published(tags ...string) []githubRelease {
	var out []githubRelease
	for _, tag := range tags {
		out = append(out, githubRelease{Tag: tag, URL: project + "releases/tag/" + tag, Body: "notes of " + tag})
	}
	return out
}

func TestNewer(t *testing.T) {
	all := published("v0.1.0", "v0.1.1-dev.1", "v0.1.1-dev.2", "v0.1.1", "v0.1.2-dev.1", "v0.2.0", "nightly")
	all[5].Draft = true
	for installed, want := range map[string][]string{
		"0.1.0":       {"0.1.1"},
		"0.1.0-dev.3": {"0.1.2-dev.1", "0.1.1", "0.1.0"},
		"0.1.1-dev.1": {"0.1.2-dev.1", "0.1.1"},
		"0.1.1":       nil,
		"0.3.0":       nil,
		"dev":         nil,
	} {
		latest, releases := newer(installed, all)
		var got []string
		for _, r := range releases {
			got = append(got, r.Version)
		}
		if !slices.Equal(got, want) || latest != append(want, "")[0] {
			t.Fatal(installed, latest, got, want)
		}
	}
	// A dev build older than the last release adds nothing to it.
	latest, releases := newer("0.0.1-dev.1", published("v0.1.0-dev.9", "v0.1.0"))
	if latest != "0.1.0" || len(releases) != 1 || releases[0].Notes != "notes of v0.1.0" {
		t.Fatal(latest, releases)
	}
	// The release channel does not trust a number alone.
	pre := published("v0.2.0")
	pre[0].Prerelease = true
	if latest, _ := newer("0.1.0", pre); latest != "" {
		t.Fatal(latest)
	}
}

func TestURLs(t *testing.T) {
	for url, want := range map[string]bool{
		"https://github.com/Vide0Master/viy/releases/tag/v0.1.1": true,
		"javascript:alert(1)":                           false,
		"https://github.com/other/viy/x":                false,
		"https://github.com.evil.test/Vide0Master/viy/": false,
	} {
		_, releases := newer("0.1.0", []githubRelease{{Tag: "v0.1.1", URL: url}})
		if (releases[0].URL == url) != want || !want && releases[0].URL != "" {
			t.Fatal(url, releases[0].URL)
		}
	}
}
