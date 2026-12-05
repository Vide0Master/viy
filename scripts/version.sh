#!/bin/sh
# Prints the version of a build.
#   version.sh dev                          for HEAD: the patch after the last release, -dev.<commits since>
#   version.sh release <tag> <branch-ref>   for a release tag, refusing anything that must not be released
set -eu
fail() {
	echo "version.sh: $*" >&2
	exit 1
}
# Release tags among those "git tag" lists with the given filter, highest first.
releases() { git tag --list "$@" --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' || true; }

case ${1:-} in
dev)
	last=$(releases --merged HEAD | head -n 1)
	if [ -z "$last" ]; then
		echo "0.0.1-dev.$(git rev-list --count HEAD)"
		exit
	fi
	version=${last#v}
	echo "${version%.*}.$((${version##*.} + 1))-dev.$(git rev-list --count "$last..HEAD")"
	;;
release)
	tag=${2:-}
	branch=${3:-}
	echo "$tag" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$' || fail "\"$tag\" is not a release tag vX.Y.Z"
	git rev-parse -q --verify "refs/tags/$tag" >/dev/null || fail "there is no tag $tag"
	git merge-base --is-ancestor "refs/tags/$tag" "$branch" || fail "$tag is not on $branch"
	highest=$(releases | head -n 1)
	[ "$highest" = "$tag" ] || fail "$highest is newer than $tag; publishing it would move the release channel back"
	echo "${tag#v}"
	;;
*)
	fail "usage: version.sh dev | version.sh release <tag> <branch-ref>"
	;;
esac
