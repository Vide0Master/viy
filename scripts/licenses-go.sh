#!/bin/sh
# Copies into <dir> the license texts of Go and of every module in the named packages,
# by default both programs.
set -eu
out=${1:?usage: licenses-go.sh <dir> [package...]}
shift
[ $# -gt 0 ] || set -- ./cmd/aggregator ./cmd/agent
list=$(mktemp)
trap 'rm -f "$list"' EXIT
for os in linux windows; do
	CGO_ENABLED=0 GOOS=$os go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' "$@" >>"$list"
done
copy() { # <name> <source dir>
	files=$(find "$2" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' \))
	if [ -z "$files" ]; then
		echo "licenses-go.sh: no license file in $1 ($2)" >&2
		exit 1
	fi
	mkdir -p "$out/$1"
	find "$2" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' -o -iname 'notice*' \) |
		while read -r file; do cat "$file" >"$out/$1/${file##*/}"; done
}
copy go "$(go env GOROOT | tr '\\' '/')"
sort -u "$list" | tr '\\' '/' >"$list.sorted"
while read -r module dir; do
	[ -n "$module" ] && copy "$module" "$dir"
done <"$list.sorted"
rm -f "$list.sorted"
