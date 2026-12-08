#!/bin/sh
# Prints the version of a build of HEAD: its release tag vX.Y.Z if it has one,
# otherwise the patch after the last release, -dev.<commits since>. Then +<commit>
# and, on a branch, .<branch>: the page asks GitHub what is newer than that.
set -eu
# Release tags among those "git tag" lists with the given filter, highest first.
releases() { git tag --list "$@" --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' || true; }

number() {
	here=$(releases --points-at HEAD | head -n 1)
	if [ -n "$here" ]; then
		echo "${here#v}"
		return
	fi
	last=$(releases --merged HEAD | head -n 1)
	if [ -z "$last" ]; then
		echo "0.0.1-dev.$(git rev-list --count HEAD)"
		return
	fi
	version=${last#v}
	echo "${version%.*}.$((${version##*.} + 1))-dev.$(git rev-list --count "$last..HEAD")"
}

build=$(git rev-parse --short=12 HEAD)
if branch=$(git symbolic-ref -q --short HEAD); then build=$build.$branch; fi
echo "$(number)+$build"
