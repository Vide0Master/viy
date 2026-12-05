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
	# The aggregator's database and certificate; an agent leaves it empty.
	if [ ! -d data ]; then mkdir data && chmod 700 data; fi
	docker compose up -d --build
}
main; exit
