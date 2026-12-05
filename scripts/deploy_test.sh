#!/bin/sh
# Checks the deployment files for mistakes that need no Docker to see.
set -eu
cd "$(dirname "$0")/.."
fail() {
	echo "deploy_test.sh: $*" >&2
	exit 1
}
# A filled-in example would be accepted as is and written into every agent config.
grep -qx 'VIY_PUBLIC_ADDRESS=' deploy/aggregator/.env.example ||
	fail ".env.example must leave VIY_PUBLIC_ADDRESS empty, so Compose refuses an unedited copy"

# Channel tags must move only after everything else a release needs has been built.
publish=.github/workflows/publish.yml
line() { grep -n -- "$1" "$publish" | head -n 1 | cut -d: -f1; }
push=$(line 'docker/build-push-action@')
for step in 'name: Archives' 'name: Changelog' 'name: Release notes'; do
	[ "$(line "$step")" -lt "$push" ] || fail "\"$step\" must run before the images are pushed"
done
echo ok
