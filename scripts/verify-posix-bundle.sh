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
cd "$tmp"
unset BIFROST_ADAPTERS BIFROST_SHEN_JIT YGGDRASIL_HOST COMPOSE
"$bundle/bifrost" --list >list
grep -F int-mul list
"$bundle/bifrost" skills list >skills.txt
test -s skills.txt
printf 'verified %s\n' "$archive"
