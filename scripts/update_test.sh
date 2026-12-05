#!/bin/sh
# Checks scripts/update.sh against throwaway repositories and a stand-in for docker.
set -eu
scripts=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() {
	echo "FAIL: $*" >&2
	exit 1
}
mkdir "$work/bin"
cat >"$work/bin/docker" <<'END'
#!/bin/sh
echo "$(basename "$PWD") VIY_VERSION=$VIY_VERSION $*" >>"$DOCKER_LOG"
END
chmod +x "$work/bin/docker"
PATH="$work/bin:$PATH"
DOCKER_LOG=$work/docker.log
export PATH DOCKER_LOG

setup() {
	git init -q "$1"
	git -C "$1" config user.name test
	git -C "$1" config user.email test@example.invalid
	git -C "$1" config commit.gpgsign false
	git -C "$1" config tag.gpgsign false
}
setup "$work/origin"
mkdir -p "$work/origin/scripts" "$work/origin/deploy/aggregator" "$work/origin/deploy/agent"
cp "$scripts/update.sh" "$scripts/version.sh" "$work/origin/scripts/"
touch "$work/origin/deploy/aggregator/keep" "$work/origin/deploy/agent/keep"
git -C "$work/origin" add .
git -C "$work/origin" commit -qm one
git clone -q "$work/origin" "$work/server"

run() {
	: >"$DOCKER_LOG"
	sh "$work/server/scripts/update.sh" "$@" >/dev/null 2>&1 || fail "update.sh $* failed"
}
want() { [ "$(cat "$DOCKER_LOG")" = "$1" ] || fail "docker got \"$(cat "$DOCKER_LOG")\", want \"$1\""; }

git -C "$work/origin" commit -q --allow-empty -m two
run aggregator
want "aggregator VIY_VERSION=0.0.1-dev.2 compose up -d --build"

# Beside an agent config the aggregator's server updates its agent too.
touch "$work/server/deploy/aggregator/viy-agent.yaml"
run aggregator
want "aggregator VIY_VERSION=0.0.1-dev.2 compose --profile agent up -d --build"

run agent
want "agent VIY_VERSION=0.0.1-dev.2 compose up -d --build"

# Checked out at a tag, the server stays there whatever happens upstream.
git -C "$work/origin" tag v0.0.1
git -C "$work/origin" commit -q --allow-empty -m three
git -C "$work/server" fetch -q --tags
git -C "$work/server" checkout -q v0.0.1
run agent
want "agent VIY_VERSION=0.0.1 compose up -d --build"

# A pull that cannot go forward must stop before anything is built.
git -C "$work/server" checkout -q -
git -C "$work/server" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -q --allow-empty -m local
: >"$DOCKER_LOG"
if sh "$work/server/scripts/update.sh" agent >/dev/null 2>&1; then fail "a diverged branch was built"; fi
want ""

if sh "$work/server/scripts/update.sh" nonsense >/dev/null 2>&1; then fail "an unknown target was accepted"; fi
echo ok
