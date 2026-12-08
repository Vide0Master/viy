#!/bin/sh
# Sets up and manages Viy in a clone of this repository: "sh viy.sh".
# The first run asks what this server runs and fills in .env; later runs update or change the branch.
set -eu

say() { printf '%s\n' "$*"; }
die() {
	say "$*" >&2
	exit 1
}
# Sets $answer; an empty line takes the default.
ask() { # <question> [default]
	printf '%s%s: ' "$1" "${2:+ [$2]}"
	read -r answer || die "
no answer, nothing more was done"
	[ -n "$answer" ] || answer=${2:-}
}

# The value of a setting in .env, "" when it is missing or empty.
get() { sed -n "s/^$1=//p" .env | tail -n 1 | tr -d '\r'; }
put() { # <name> <value>
	{
		grep -v "^$1=" .env || true
		printf '%s=%s\n' "$1" "$2"
	} >.env.new
	mv .env.new .env
}

# all, aggregator or agent: which services the compose file names.
mode() {
	[ -f docker-compose.yml ] || return 0
	if ! grep -q '^  aggregator:' docker-compose.yml; then
		echo agent
	elif grep -q '^  agent:' docker-compose.yml; then
		echo all
	else
		echo aggregator
	fi
}

# An agent that has run once keeps its connection in its own file.
agent_has_key() { [ -f agent-data/agent.yaml ] || [ -n "$(get VIY_TOKEN)" ]; }

configured() {
	[ -f docker-compose.yml ] && [ -f .env ] && [ -n "$(get VIY_UID)" ] && [ -n "$(get VIY_GID)" ] || return 1
	case $(mode) in
	agent) agent_has_key ;;
	aggregator) [ -n "$(get VIY_PUBLIC_ADDRESS)" ] ;;
	all) [ -n "$(get VIY_PUBLIC_ADDRESS)" ] && agent_has_key ;;
	esac
}

folders() {
	for dir in data agent-data; do
		if [ ! -d "$dir" ]; then mkdir "$dir" && chmod 700 "$dir"; fi
	done
}

# The three lines of the ".env" tab, pasted from "Add agent".
paste_agent() {
	say "On the aggregator's /admin press \"Add agent\", copy the lines of the \".env\" tab"
	say "and paste them here, then press Enter on an empty line:"
	server="" token="" fingerprint=""
	while [ -z "$server" ] || [ -z "$token" ] || [ -z "$fingerprint" ]; do
		read -r line || die "no key was pasted"
		line=$(printf '%s' "$line" | tr -d ' \r\t')
		case $line in
		VIY_SERVER=?*) server=${line#*=} ;;
		VIY_TOKEN=?*) token=${line#*=} ;;
		VIY_FINGERPRINT=?*) fingerprint=${line#*=} ;;
		"") die "all three lines are needed: VIY_SERVER, VIY_TOKEN, VIY_FINGERPRINT" ;;
		*) say "that line is not one of the three, ignored" ;;
		esac
	done
	put VIY_SERVER "$server"
	put VIY_TOKEN "$token"
	put VIY_FINGERPRINT "$fingerprint"
}

# The agent beside the aggregator gets its key straight from the database, without signing in.
local_agent() {
	say "Building the aggregator and creating the agent \"Local\"..."
	# A running aggregator would not learn of an agent added beside it.
	docker compose stop aggregator
	docker compose build aggregator
	if key=$(docker compose run --rm -T --no-deps aggregator --add-agent Local); then
		key=$(printf '%s\n' "$key" | tr -d '\r')
		put VIY_TOKEN "$(printf '%s\n' "$key" | sed -n 's/^VIY_TOKEN=//p')"
		put VIY_FINGERPRINT "$(printf '%s\n' "$key" | sed -n 's/^VIY_FINGERPRINT=//p')"
	else
		say "The agent \"Local\" was not created. If it exists already, revoke it at /admin"
		say "and run \"sh viy.sh\" again."
	fi
}

setup() {
	what=$(mode)
	if [ -z "$what" ]; then
		say "What does this server run?"
		say "  1) everything: the aggregator and an agent beside it"
		say "  2) the aggregator alone"
		say "  3) an agent alone, reporting to an aggregator elsewhere"
		ask "1, 2 or 3" 1
		case $answer in
		1) what=all ;;
		2) what=aggregator ;;
		3) what=agent ;;
		*) die "choose 1, 2 or 3" ;;
		esac
		cp "deploy/$what.yml" docker-compose.yml
	else
		say "This folder is set up as: $what. Filling in what is missing."
	fi
	[ -f .env ] || cp .env.example .env
	chmod 600 .env
	[ -n "$(get VIY_UID)" ] || put VIY_UID "$(id -u)"
	[ -n "$(get VIY_GID)" ] || put VIY_GID "$(id -g)"
	[ "$(get VIY_UID)" != 0 ] || say "Note: you are root, so the containers will run as root too."

	if [ "$what" != agent ] && [ -z "$(get VIY_PUBLIC_ADDRESS)" ]; then
		ask "Address agents connect to, as host:port" "$(hostname):9443"
		case $answer in
		*[!A-Za-z0-9.:_\[\]-]*) die "\"$answer\" is not host:port" ;;
		?*:?*) put VIY_PUBLIC_ADDRESS "$answer" ;;
		*) die "\"$answer\" is not host:port" ;;
		esac
		ask "Where the status page listens, behind your HTTPS proxy" 127.0.0.1:8080
		put VIY_WEB "$answer"
	fi
	if [ "$what" = agent ] && ! agent_has_key; then paste_agent; fi

	folders
	VIY_VERSION=$(sh scripts/version.sh)
	export VIY_VERSION
	if [ "$what" = all ] && ! agent_has_key; then local_agent; fi
	sh scripts/update.sh

	say ""
	if [ "$what" = agent ]; then
		say "Done. \"docker compose logs agent\" should say \"connected to\"."
	else
		say "Done. To register, take the setup secret from \"docker compose logs aggregator\"."
		say "Open TCP port 9443 in your firewall for agents on other servers."
	fi
}

switch_branch() {
	git fetch --quiet origin
	now=$(git symbolic-ref -q --short HEAD || echo "no branch")
	say "Now on: $now"
	say "  1) release: finished versions"
	say "  2) dev: the newest changes"
	ask "1 or 2"
	case $answer in
	1) branch=release ;;
	2) branch=dev ;;
	*) die "choose 1 or 2" ;;
	esac
	[ "$branch" != "$now" ] || die "already on $branch"
	git cat-file -e "origin/$branch:viy.sh" 2>/dev/null ||
		die "$branch is still older than this manager and cannot be switched to yet"
	if [ "$branch" = release ]; then
		say "release can be older than what runs now, and an older Viy may not read a newer database."
		say "Copy the folder \"data\" first if you have one."
		ask "Switch anyway? y or n" n
		[ "$answer" = y ] || die "nothing was changed"
	fi
	git switch "$branch"
	sh scripts/update.sh
}

# One function, called on the last line: switching or pulling may rewrite this file while it runs.
main() {
	cd "$(dirname "$0")"
	if ! configured; then
		setup
		return
	fi
	say "Viy: $(mode), branch $(git symbolic-ref -q --short HEAD || echo none), version $(sh scripts/version.sh)"
	say "  1) update"
	say "  2) change the branch"
	say "  3) quit"
	ask "1, 2 or 3" 1
	case $answer in
	1) sh scripts/update.sh ;;
	2) switch_branch ;;
	3) ;;
	*) die "choose 1, 2 or 3" ;;
	esac
}
main; exit
