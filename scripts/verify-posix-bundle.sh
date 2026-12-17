#!/bin/sh
set -eu
archive=${1:?usage: verify-posix-bundle.sh ARCHIVE}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
name=$(basename "$archive")
(cd "$(dirname "$archive")" && test "$(shasum -a 256 "$name")" = "$(cat checksums.txt)")
tar -xzf "$archive" -C "$tmp"
bundle="$tmp/$(basename "$archive" .tar.gz)"
test -s "$bundle/LICENSE"
if [ -n "${SHEN_JIT_SOURCE:-}" ]; then
  nm "$bundle/bifrost-single" >"$tmp/symbols"
  for adapter in fs process; do
    grep -Eq " [Tt] _?shen_${adapter}_abi$" "$tmp/symbols"
  done
fi
cd "$tmp"
unset BIFROST_ADAPTERS BIFROST_SHEN_JIT YGGDRASIL_HOST COMPOSE
"$bundle/bifrost" --list >list
grep -F int-mul list
"$bundle/bifrost" skills list >skills.txt
test -s skills.txt
# Move only the new executable. Neither PATH nor sibling files should
# be necessary for the built-in commands. Test from a separate caller.
mkdir "one file" "caller café" "private space"
mv "$bundle/bifrost-single" "one file/renamed"
export TMPDIR="$tmp/private space"
(
  cd "caller café"
  exe="$tmp/one file/renamed"
  PATH="" "$exe" --list >actual
  cmp ../list actual
  PATH="" "$exe" skills list >actual
  cmp ../skills.txt actual
  rc=0
  PATH="" "$exe" eval >log 2>&1 || rc=$?
  test "$rc" = 2
  grep 'need -e EXPR' log
)
test -z "$(ls -A "$TMPDIR")"
printf 'verified %s\n' "$archive"
