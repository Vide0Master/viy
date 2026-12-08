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
mkdir -p "$work/origin/scripts"
cp "$scripts/update.sh" "$scripts/version.sh" "$work/origin/scripts/"
git -C "$work/origin" add .
git -C "$work/origin" commit -qm one
git clone -q "$work/origin" "$work/server"

run() {
	: >"$DOCKER_LOG"
	sh "$work/server/scripts/update.sh" >"$work/out" 2>&1 || fail "update.sh failed: $(cat "$work/out")"
}
want() { [ "$(cat "$DOCKER_LOG")" = "$1" ] || fail "docker got \"$(cat "$DOCKER_LOG")\", want \"$1\""; }
refused() {
	: >"$DOCKER_LOG"
	if sh "$work/server/scripts/update.sh" >/dev/null 2>&1; then fail "$1"; fi
	want ""
}

# A clone with nothing copied yet is told what to do.
refused "built without docker-compose.yml"
touch "$work/server/docker-compose.yml"
refused "built without .env"
touch "$work/server/.env"

git -C "$work/origin" commit -q --allow-empty -m two
run
head=$(git -C "$work/server" rev-parse --short=12 HEAD)
branch=$(git -C "$work/server" symbolic-ref --short HEAD)
want "server VIY_VERSION=0.0.1-dev.2+$head.$branch compose up -d --build"
[ -d "$work/server/data" ] || fail "the data folder was not created"
[ -d "$work/server/agent-data" ] || fail "the agent settings folder was not created"

# Checked out at a tag, the server stays there whatever happens upstream.
git -C "$work/origin" tag v0.0.1
git -C "$work/origin" commit -q --allow-empty -m three
git -C "$work/server" fetch -q --tags
git -C "$work/server" checkout -q v0.0.1
run
want "server VIY_VERSION=0.0.1+$(git -C "$work/server" rev-parse --short=12 HEAD) compose up -d --build"

# A pull that cannot go forward must stop before anything is built.
git -C "$work/server" checkout -q -
git -C "$work/server" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false commit -q --allow-empty -m local
refused "a diverged branch was built"
echo ok
