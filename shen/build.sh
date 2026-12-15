#!/bin/sh
# Generate release inputs in a clean directory. Never bootstrap in the tree.
set -eu
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
: "${YGGDRASIL_HOST:?set YGGDRASIL_HOST to an absolute Shen/JIT 0.16 path}"
"$YGGDRASIL_HOST" --version | grep -F '43.7 (port ("native" "0.16")' >/dev/null
if [ -z "${YGGDRASIL_BIN:-}" ]; then
  git clone --quiet --depth 1 -b v0.7.0 https://github.com/pyrex41/yggdrasil.git "$work/src"
  (cd "$work/src"
   test "$(git rev-parse HEAD)" = f05ae3838559af36d4413a9875564631cd8916be
   sh scripts/sync-kernel.sh
   go build -trimpath -o "$work/yggdrasil" .)
  YGGDRASIL_BIN="$work/yggdrasil"
fi
cp ./*.shen "$work/"
build() {
  (cd "$work"; "$YGGDRASIL_BIN" shake control.shen "$@" >/dev/null)
}
build slice
build repeat
diff -ru "$work/slice" "$work/repeat"
test ! -s "$work/slice/control.kl"

# Only executable inputs and their portable declaration are shipped.
rm "$work/slice/yggdrasil.manifest"
cp generated/LICENSE "$work/slice/"
case "${1:---check}" in
  --write) rm -f generated/*.kl; cp "$work/slice/"* generated/ ;;
  --check) ;;
  --full) build full --no-shake; mkdir -p "${2:?full output directory}"; cp "$work/full/"* "$2/"; exit ;;
  *) exit 2 ;;
esac
diff -ru generated "$work/slice"
