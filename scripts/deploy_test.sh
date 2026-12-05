#!/bin/sh
# Checks the deployment files for mistakes that need no Docker to see.
set -eu
cd "$(dirname "$0")/.."
fail() {
	echo "deploy_test.sh: $*" >&2
	exit 1
}
# A filled-in example would be accepted as is.
for key in VIY_UID VIY_GID VIY_PUBLIC_ADDRESS VIY_SERVER VIY_TOKEN VIY_FINGERPRINT; do
	grep -qx "$key=" .env.example || fail ".env.example must leave $key empty"
done

# Each template is copied to docker-compose.yml in the root and builds from there.
for compose in deploy/aggregator.yml deploy/agent.yml deploy/all.yml; do
	if grep -q 'image:' "$compose"; then fail "$compose must build from the clone, not name an image"; fi
	builds=$(grep -cx '      context: \.' "$compose") || fail "$compose does not build from the repository root"
	[ "$(grep -cF 'VERSION: ${VIY_VERSION:-dev}' "$compose")" -eq "$builds" ] || fail "every build in $compose needs the version"
done
for compose in deploy/aggregator.yml deploy/all.yml; do
	grep -qF 'source: ./data' "$compose" || fail "$compose must keep the data in ./data"
done

# Filled-in copies and the data stay out of git and out of the build context.
for path in docker-compose.yml .env data/viy.db; do
	git check-ignore -q "$path" || fail "$path is not ignored by git"
done
if git check-ignore -q .env.example; then fail ".env.example is ignored"; fi
grep -qx 'data' .dockerignore || fail "data must stay out of the build context"

# The changelog is written by hand and embedded into the aggregator.
[ -f CHANGELOG.md ] || fail "CHANGELOG.md is missing"
grep -qx 'COPY CHANGELOG.md internal/aggregator/updates/changelog/' Dockerfile || fail "the image must embed CHANGELOG.md"
echo ok
