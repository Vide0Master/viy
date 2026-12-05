#!/bin/sh
# Updates a server that runs Viy from a clone of this repository: pull, build, restart.
#   update.sh aggregator|agent
# On a branch it pulls first; checked out at a tag, it stays at that version.
set -eu

# One function, called on the last line: the pull may rewrite this file while it runs.
main() {
	case ${1:-} in
	aggregator | agent) ;;
	*)
		echo "usage: update.sh aggregator|agent" >&2
		exit 1
		;;
	esac
	cd "$(dirname "$0")/.."
	if git symbolic-ref -q HEAD >/dev/null; then git pull --ff-only; fi
	VIY_VERSION=$(sh scripts/version.sh)
	export VIY_VERSION
	cd "deploy/$1"
	# An agent config beside the aggregator means its agent runs here too.
	if [ "$1" = aggregator ] && [ -f viy-agent.yaml ]; then set -- --profile agent; else set --; fi
	docker compose "$@" up -d --build
}
main "$@"; exit
