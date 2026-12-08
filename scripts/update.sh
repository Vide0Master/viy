#!/bin/sh
# Updates and starts Viy in a clone of this repository: pull, build, restart.
# Which parts run is decided by the docker-compose.yml copied into the root.
# On a branch it pulls first; checked out at a tag, it stays at that version.
set -eu

# One function, called on the last line: the pull may rewrite this file while it runs.
main() {
	cd "$(dirname "$0")/.."
	if [ ! -f docker-compose.yml ] || [ ! -f .env ]; then
		echo "first copy one of deploy/*.yml to docker-compose.yml and .env.example to .env, then fill in .env" >&2
		exit 1
	fi
	if git symbolic-ref -q HEAD >/dev/null; then git pull --ff-only; fi
	VIY_VERSION=$(sh scripts/version.sh)
	export VIY_VERSION
	# The aggregator's database and certificate, and the agent's settings file with its key.
	for dir in data agent-data; do
		if [ ! -d "$dir" ]; then mkdir "$dir" && chmod 700 "$dir"; fi
	done
	docker compose up -d --build
}
main; exit
