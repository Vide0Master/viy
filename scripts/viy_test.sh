#!/bin/sh
# Checks viy.sh against throwaway repositories and a stand-in for docker.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() {
	echo "FAIL: $*" >&2
	[ ! -f "$work/out" ] || cat "$work/out" >&2
	exit 1
}
mkdir "$work/bin"
cat >"$work/bin/docker" <<'END'
#!/bin/sh
echo "$*" >>"$DOCKER_LOG"
case $* in
*--add-agent*) printf 'VIY_TOKEN=viy_made\nVIY_FINGERPRINT=sha256:made\n' ;;
esac
END
chmod +x "$work/bin/docker"
PATH="$work/bin:$PATH"
DOCKER_LOG=$work/docker.log
export PATH DOCKER_LOG
# Any file stands in for the socket; only its group is read.
VIY_DOCKER_SOCKET=$work/docker.sock
export VIY_DOCKER_SOCKET
: >"$VIY_DOCKER_SOCKET"

git init -q "$work/origin"
git -C "$work/origin" config user.name test
git -C "$work/origin" config user.email test@example.invalid
git -C "$work/origin" config commit.gpgsign false
mkdir -p "$work/origin/scripts" "$work/origin/deploy"
cp "$root/scripts/update.sh" "$root/scripts/version.sh" "$work/origin/scripts/"
cp "$root/deploy/all.yml" "$root/deploy/aggregator.yml" "$root/deploy/agent.yml" "$work/origin/deploy/"
cp "$root/.env.example" "$work/origin/"
printf '.env\ndocker-compose.yml\ndata\nagent-data\n' >"$work/origin/.gitignore"
git -C "$work/origin" checkout -qb release
git -C "$work/origin" add .
git -C "$work/origin" commit -qm old
git -C "$work/origin" checkout -qb dev
cp "$root/viy.sh" "$work/origin/"
git -C "$work/origin" add .
git -C "$work/origin" commit -qm manager

fresh() {
	rm -rf "$work/server"
	git clone -q -b dev "$work/origin" "$work/server"
	: >"$DOCKER_LOG"
}
run() { printf "$1" | sh "$work/server/viy.sh" >"$work/out" 2>&1; }
has() { grep -qx "$1" "$work/server/.env" || fail ".env lacks $1: $(cat "$work/server/.env")"; }
same() { cmp -s "$work/server/docker-compose.yml" "$work/server/deploy/$1.yml" || fail "not the compose file of $1"; }

# Everything: the agent "Local" gets its key before the containers start.
fresh
run '1\nviy.example.com:9443\n\n\n' || fail "setting up everything"
same all
has "VIY_UID=$(id -u)"
has "VIY_GID=$(id -g)"
has VIY_PUBLIC_ADDRESS=viy.example.com:9443
has VIY_WEB=127.0.0.1:8080
has VIY_TOKEN=viy_made
has VIY_FINGERPRINT=sha256:made
[ "$(grep -n -- '--add-agent Local' "$DOCKER_LOG" | cut -d: -f1)" -lt "$(grep -n 'compose up' "$DOCKER_LOG" | cut -d: -f1)" ] ||
	fail "the key must be made before the start"

# Once set up, the menu updates.
: >"$DOCKER_LOG"
run '1\n' || fail "updating"
[ "$(cat "$DOCKER_LOG")" = "compose up -d --build" ] || fail "update ran: $(cat "$DOCKER_LOG")"

# release has no manager yet, so it is refused.
if run '2\n1\n'; then fail "switched to a branch without the manager"; fi
[ "$(git -C "$work/server" symbolic-ref --short HEAD)" = dev ] || fail "the branch changed"

# The aggregator alone gets no agent.
fresh
run '2\nviy.example.com:9443\n127.0.0.1:8085\n' || fail "setting up the aggregator"
same aggregator
has VIY_WEB=127.0.0.1:8085
if grep -q add-agent "$DOCKER_LOG"; then fail "an agent was added"; fi

# An address that would break .env or the agent's file is refused.
fresh
if run '2\nnot an address\n'; then fail "accepted a bad address"; fi

# An agent alone takes the pasted lines.
fresh
run '3\nVIY_SERVER=viy.example.com:9443\n  VIY_TOKEN=viy_pasted\r\nVIY_FINGERPRINT=sha256:pasted\n\n' || fail "setting up an agent"
same agent
has VIY_SERVER=viy.example.com:9443
has VIY_TOKEN=viy_pasted
has VIY_FINGERPRINT=sha256:pasted
grep -q 'compose up' "$DOCKER_LOG" || fail "the agent was not started"

# Docker access is off unless asked for, and the menu turns it on and off again.
on() { grep -q '^ *- /var/run/docker.sock' "$work/server/docker-compose.yml" && grep -q '^ *group_add:' "$work/server/docker-compose.yml"; }
if on; then fail "the socket was mounted without being asked for"; fi
printf 'host:\n    enabled: true\ndocker:\n    enabled: false\n    socket: /var/run/docker.sock\n' >"$work/server/agent-data/agent.yaml"
run '3\nn\n' && fail "said no, yet it succeeded"
if on; then fail "mounted after a no"; fi
: >"$DOCKER_LOG"
run '3\ny\n' || fail "turning Docker on"
on || fail "the socket is not mounted"
grep -q 'control the whole server' "$work/out" || fail "no warning"
has VIY_DOCKER=true
has "VIY_DOCKER_GID=$(stat -c %g "$VIY_DOCKER_SOCKET")"
[ "$(sed -n '/^docker:/,$p' "$work/server/agent-data/agent.yaml" | grep -c 'enabled: true')" = 1 ] || fail "the agent's file still says off"
grep -q 'compose up' "$DOCKER_LOG" || fail "the agent was not restarted"
run '3\n' || fail "turning Docker off"
if on; then fail "still mounted"; fi
has VIY_DOCKER=false
grep -q 'enabled: false' "$work/server/agent-data/agent.yaml" || fail "the agent's file still says on"
diff -q --strip-trailing-cr "$work/server/docker-compose.yml" "$work/server/deploy/agent.yml" >/dev/null || fail "the compose file did not come back as it was"

# Saying yes during the first run mounts it as well.
fresh
run '3\nVIY_SERVER=a:1\nVIY_TOKEN=t\nVIY_FINGERPRINT=f\ny\n' || fail "setting up an agent with Docker"
on || fail "not mounted at setup"

# A folder filled in by hand but without the user is completed, not asked from the start.
fresh
cp "$work/server/deploy/agent.yml" "$work/server/docker-compose.yml"
printf 'VIY_SERVER=a:1\nVIY_TOKEN=t\nVIY_FINGERPRINT=f\n' >"$work/server/.env"
run '' || fail "completing .env"
has "VIY_UID=$(id -u)"
has VIY_TOKEN=t

# With the manager in release, switching works after a yes.
git -C "$work/origin" checkout -q release
git -C "$work/origin" merge -q dev
git -C "$work/origin" checkout -q dev
run '2\n1\ny\n' || fail "switching to release"
[ "$(git -C "$work/server" symbolic-ref --short HEAD)" = release ] || fail "still not on release"
echo ok
