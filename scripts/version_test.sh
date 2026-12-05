#!/bin/sh
# Checks scripts/version.sh against a throwaway repository.
set -eu
script=$(cd "$(dirname "$0")" && pwd)/version.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
git init -q
git config user.name test
git config user.email test@example.invalid
git config commit.gpgsign false
git config tag.gpgsign false
commit() { git commit -q --allow-empty -m "$1"; }
want() {
	got=$(sh "$script") || { echo "FAIL: refused, want $1" >&2; exit 1; }
	[ "$got" = "$1" ] || { echo "FAIL: gave $got, want $1" >&2; exit 1; }
}

commit one
commit two
want 0.0.1-dev.2
git tag v0.0.1
want 0.0.1
commit three
commit four
git tag v0.0.2-dev.2 # not a release
want 0.0.2-dev.2
git tag v0.0.9
git tag v0.0.10
want 0.0.10
commit five
want 0.0.11-dev.1
git checkout -q v0.0.1
want 0.0.1
echo ok
