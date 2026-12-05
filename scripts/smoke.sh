#!/bin/sh
# Starts the built images and checks the compose files. Needs Docker on Linux.
set -eu
aggregator=${1:?usage: smoke.sh <aggregator-image> <agent-image> <version>}
agent=${2:?}
version=${3:?}
fail() {
	echo "smoke.sh: $*" >&2
	exit 1
}
name=viy-smoke-$$
trap 'docker rm -f -v "$name" >/dev/null 2>&1 || true' EXIT

docker run -d --name "$name" --network host "$aggregator" --web=127.0.0.1:18080 --grpc=127.0.0.1:19443 >/dev/null
answer=
i=0
while [ "$i" -lt 30 ]; do
	answer=$(curl -fsS --max-time 2 http://127.0.0.1:18080/api/state 2>/dev/null) && break
	i=$((i + 1))
	sleep 1
done
case $answer in
*"\"version\":\"$version\""*) ;;
*)
	docker logs "$name" >&2
	fail "the aggregator did not answer with version $version: $answer"
	;;
esac

got=$(docker run --rm "$agent" --version)
[ "$got" = "$version" ] || fail "the agent reports $got, want $version"

compose=deploy/aggregator/docker-compose.yml
unset VIY_PUBLIC_ADDRESS
if docker compose --env-file deploy/aggregator/.env.example -f "$compose" config -q 2>/dev/null; then
	fail "compose accepts an unedited .env.example"
fi
VIY_PUBLIC_ADDRESS=viy.example.com:9443 docker compose -f "$compose" --profile agent config -q
docker compose -f deploy/agent/docker-compose.yml config -q
echo ok
