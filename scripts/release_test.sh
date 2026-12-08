#!/bin/sh
# Checks scripts/release.sh with stand-ins for gh and git.
set -eu
script=$(cd "$(dirname "$0")" && pwd)/release.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() {
	echo "FAIL: $*" >&2
	exit 1
}
mkdir "$work/bin"
# $EXISTING lists the releases that are there.
cat >"$work/bin/gh" <<'END'
#!/bin/sh
if [ "$1 $2" = "release view" ]; then
	case " $EXISTING " in *" $3 "*) exit 0 ;; *) exit 1 ;; esac
fi
line="gh $*"
echo "${line%% --notes-file*}" >>"$LOG"
while [ $# -gt 0 ]; do
	[ "$1" != --notes-file ] || cp "$2" "$NOTES"
	shift
done
END
cat >"$work/bin/git" <<'END'
#!/bin/sh
echo "git $*" >>"$LOG"
exit "${PUSH_FAILS:-0}"
END
chmod +x "$work/bin/gh" "$work/bin/git"
PATH="$work/bin:$PATH"
LOG=$work/log NOTES=$work/notes EXISTING=""
export PATH LOG NOTES EXISTING
printf '# Changelog\n\n## Unreleased\n\n- not yet\n\n## 0.1.2 — 2026-12-08\n\n- new thing\n\n## 0.1.1 — 2026-12-08\n\n- old thing\n' >"$work/CHANGELOG.md"
cd "$work"

run() {
	: >"$LOG"
	sh "$script" "$1" abc >"$work/out" || fail "release.sh failed on $1"
}
want() { [ "$(cat "$LOG")" = "$1" ] || fail "got \"$(cat "$LOG")\", want \"$1\""; }

run dev
want "gh release create v0.1.2-dev --prerelease --target abc --title 0.1.2 (dev)"
grep -qx -- '- new thing' "$NOTES" || fail "the notes lack the section"
if grep -qE 'old thing|not yet' "$NOTES"; then fail "the notes hold other sections"; fi

EXISTING=v0.1.2-dev
run dev
want "gh release delete v0.1.2-dev --cleanup-tag --yes
gh release create v0.1.2-dev --prerelease --target abc --title 0.1.2 (dev)"

run release
want "gh release create v0.1.2 --latest --target abc --title 0.1.2
gh release delete v0.1.2-dev --cleanup-tag --yes
git push origin abc:refs/heads/dev"

# A version already out is neither previewed nor released again.
EXISTING=v0.1.2
run dev
want ""
run release
want "git push origin abc:refs/heads/dev"

# When dev has moved on, release is merged into it instead.
PUSH_FAILS=1
export PUSH_FAILS
run release
want 'git push origin abc:refs/heads/dev
gh api repos/{owner}/{repo}/merges -f base=dev -f head=release'
echo ok
