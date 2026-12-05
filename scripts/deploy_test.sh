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

# Servers build from the clone, with the version scripts/update.sh hands over.
for compose in deploy/aggregator/docker-compose.yml deploy/agent/docker-compose.yml; do
	if grep -q 'image:' "$compose"; then fail "$compose must build from the clone, not name an image"; fi
	builds=$(grep -cx '      context: ../..' "$compose") || fail "$compose does not build from the repository"
	[ "$(grep -cF 'VERSION: ${VIY_VERSION:-dev}' "$compose")" -eq "$builds" ] || fail "every build in $compose needs the version"
done

# The changelog is written by hand and embedded into the aggregator.
[ -f CHANGELOG.md ] || fail "CHANGELOG.md is missing"
grep -qx 'COPY CHANGELOG.md internal/aggregator/updates/changelog/' Dockerfile || fail "the image must embed CHANGELOG.md"
echo ok
