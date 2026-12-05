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

# Updating is one "up": every Viy service must ask the registry for a newer image of its tag then.
for compose in deploy/aggregator/docker-compose.yml deploy/agent/docker-compose.yml; do
	images=$(grep -c 'image: ghcr.io/vide0master/viy-' "$compose")
	[ "$(grep -cx '    pull_policy: always' "$compose")" -eq "$images" ] || fail "every Viy service in $compose needs pull_policy: always"
done

# Channel tags must move only after everything else a release needs has been built.
publish=.github/workflows/publish.yml
line() { grep -n -- "$1" "$publish" | head -n 1 | cut -d: -f1; }
push=$(line 'docker/build-push-action@')
for step in 'name: Archives' 'name: Changelog' 'name: Release notes'; do
	[ "$(line "$step")" -lt "$push" ] || fail "\"$step\" must run before the images are pushed"
done

# The changelog is embedded into the aggregator, so it must exist before anything is built.
changelog=internal/aggregator/updates/changelog/CHANGELOG.md
[ "$(line 'name: Changelog')" -lt "$(line 'name: Archives')" ] || fail '"name: Changelog" must run before "name: Archives"'
grep -q -- "OUTPUT: $changelog" "$publish" || fail "git-cliff must write $changelog"
grep -q -- "cp $changelog dist/" "$publish" || fail "the release must still carry CHANGELOG.md"
git check-ignore -q "$changelog" || fail "$changelog is generated and must be ignored by git"
echo ok
