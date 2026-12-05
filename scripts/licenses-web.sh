#!/bin/sh
# Copies the license texts of the packages bundled into the page into <dir>; needs "npm ci" first.
set -eu
out=${1:?usage: licenses-web.sh <dir>}
list=$(npm --prefix web ls --omit=dev --all --parseable)
echo "$list" | tr '\\' '/' | grep '/node_modules/' | while read -r dir; do
	name=${dir##*/node_modules/}
	files=$(find "$dir" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' \))
	if [ -z "$files" ]; then
		echo "licenses-web.sh: no license file in $name" >&2
		exit 1
	fi
	mkdir -p "$out/$name"
	echo "$files" | while read -r file; do cat "$file" >"$out/$name/${file##*/}"; done
done
