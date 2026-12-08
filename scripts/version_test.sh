#!/bin/sh
# Checks scripts/version.sh against a throwaway repository.
set -eu
script=$(cd "$(dirname "$0")" && pwd)/version.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
git init -q
git checkout -q -b dev
git config user.name test
git config user.email test@example.invalid
git config commit.gpgsign false
git config tag.gpgsign false
commit() { git commit -q --allow-empty -m "$1"; }
# want <number> <branch, or "" on a detached HEAD>: the page asks GitHub about this commit and branch.
want() {
	expected=$1+$(git rev-parse --short=12 HEAD)${2:+.$2}
	got=$(sh "$script") || { echo "FAIL: refused, want $expected" >&2; exit 1; }
	[ "$got" = "$expected" ] || { echo "FAIL: gave $got, want $expected" >&2; exit 1; }
}

commit one
commit two
want 0.0.1-dev.2 dev
git tag v0.0.1
want 0.0.1 dev
commit three
commit four
git tag v0.0.2-dev.2 # not a release
want 0.0.2-dev.2 dev
git tag v0.0.9
git tag v0.0.10
want 0.0.10 dev
commit five
want 0.0.11-dev.1 dev
git checkout -q v0.0.1
want 0.0.1 ""
git checkout -q -b fix/a.b
want 0.0.1 fix/a.b
echo ok
