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
	expected=$1
	shift
	got=$(sh "$script" "$@") || { echo "FAIL: $* refused, want $expected" >&2; exit 1; }
	[ "$got" = "$expected" ] || { echo "FAIL: $* gave $got, want $expected" >&2; exit 1; }
}
refuse() {
	if out=$(sh "$script" "$@" 2>&1); then echo "FAIL: $* gave $out, want a refusal" >&2; exit 1; fi
	[ -n "$out" ] || { echo "FAIL: $* refused without a reason" >&2; exit 1; }
}

commit one
commit two
want 0.0.1-dev.2 dev
git tag v0.0.1
want 0.0.2-dev.0 dev
commit three
commit four
git tag v0.0.2-dev.2
commit five
want 0.0.2-dev.3 dev
git tag v0.0.9
git tag v0.0.10
want 0.0.11-dev.0 dev
git branch release
git tag v0.1.0
want 0.1.0 release v0.1.0 release
commit six
git tag v0.2.0
refuse release v0.2.0 release # not on the release branch
git tag -d v0.2.0 >/dev/null
git tag v0.1
refuse release v0.1 release
refuse release v0.0.9 release # a newer release exists
refuse release v0.3.0 release # no such tag
echo ok
