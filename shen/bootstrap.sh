#!/bin/sh
# Build the controller generator without installing either Go application.
set -eu
out=${1:?output executable}
case "$out" in /*) ;; *) out="$PWD/$out" ;; esac
: "${YGGDRASIL_HOST:?absolute path to Shen/JIT 0.16}"
pin=$(cat "$(dirname "$0")/yggdrasil.rev")
src=$(mktemp -d)
trap 'rm -rf "$src"' EXIT
git init -q "$src"
git -C "$src" fetch -q --depth 1 https://github.com/pyrex41/yggdrasil.git "$pin"
git -C "$src" checkout -q --detach FETCH_HEAD
test "$(git -C "$src" rev-parse HEAD)" = "$pin"
"$src/scripts/build-image.sh" "$out"
