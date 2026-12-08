#!/bin/sh
# Run by GitHub after a push, with the branch and the commit. The newest numbered section of CHANGELOG.md
# is the version: on dev it is shown as the pre-release vX.Y.Z-dev, on release it becomes vX.Y.Z.
set -eu
branch=${1:?usage: release.sh <branch> <commit>}
commit=${2:?usage: release.sh <branch> <commit>}

version=$(sed -n 's/^## \([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)\([^0-9.].*\)\{0,1\}$/\1/p' CHANGELOG.md | head -n 1)
[ -n "$version" ] || { echo "CHANGELOG.md has no version section"; exit 0; }
tag=v$version
notes=$(mktemp)
trap 'rm -f "$notes"' EXIT
awk -v head="## $version" '/^## / { on = ($0 == head || index($0, head " ") == 1); next } on' CHANGELOG.md >"$notes"

released() { gh release view "$tag" >/dev/null 2>&1; }
drop_preview() {
	if gh release view "$tag-dev" >/dev/null 2>&1; then gh release delete "$tag-dev" --cleanup-tag --yes; fi
}

case $branch in
dev)
	if released; then
		echo "$tag is out already: start the next section in CHANGELOG.md"
		exit 0
	fi
	# Made anew each time, so that its tag follows the branch.
	drop_preview
	gh release create "$tag-dev" --prerelease --target "$commit" --title "$version (dev)" --notes-file "$notes"
	;;
release)
	# First the release, then the pre-release goes: a failure between loses nothing.
	if ! released; then
		gh release create "$tag" --latest --target "$commit" --title "$version" --notes-file "$notes"
	fi
	drop_preview
	# dev has to contain the tagged commit, or its builds would not count from this version.
	git push origin "$commit:refs/heads/dev" 2>/dev/null ||
		gh api "repos/{owner}/{repo}/merges" -f base=dev -f head=release >/dev/null
	;;
*)
	echo "nothing to do for $branch"
	;;
esac
