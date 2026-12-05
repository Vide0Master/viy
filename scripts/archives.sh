#!/bin/sh
# Builds the release archives and their checksums.
#   archives.sh <version> <outdir>     ARCHIVES="linux/amd64 ..." overrides the targets
set -eu
version=${1:?usage: archives.sh <version> <outdir>}
out=${2:?usage: archives.sh <version> <outdir>}
targets=${ARCHIVES:-linux/amd64 linux/arm64 windows/amd64}
fail() {
	echo "archives.sh: $*" >&2
	exit 1
}
[ -f web/dist/index.html ] || fail "build the page first: npm --prefix web run build"
case $targets in
*windows*) command -v zip >/dev/null || fail "zip is not installed" ;;
esac

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sh scripts/licenses-go.sh "$work/licenses"
sh scripts/licenses-web.sh "$work/licenses"
mkdir -p "$out"
out=$(cd "$out" && pwd)

for target in $targets; do
	os=${target%/*}
	arch=${target#*/}
	name=viy_${version}_${os}_$arch
	ext=
	if [ "$os" = windows ]; then ext=.exe; fi
	mkdir "$work/$name"
	for program in aggregator agent; do
		CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
			-ldflags "-s -w -X github.com/Vide0Master/viy/internal/version.Version=$version" \
			-o "$work/$name/viy-$program$ext" "./cmd/$program"
	done
	cp LICENSE "$work/$name/"
	cp -r "$work/licenses" "$work/$name/"
	if [ "$os" = windows ]; then
		(cd "$work" && zip -qr "$out/$name.zip" "$name")
	else
		tar -czf "$out/$name.tar.gz" -C "$work" "$name"
	fi
done
(cd "$out" && sha256sum viy_"$version"_* >SHA256SUMS)
