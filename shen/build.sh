#!/bin/sh
# Generate release inputs in a clean directory. Never bootstrap in the tree.
set -eu
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
if [ -z "${YGGDRASIL_BIN:-}" ]; then
  ./bootstrap.sh "$work/yggdrasil"
  YGGDRASIL_BIN="$work/yggdrasil"
fi
cp ./*.shen "$work/"
build() {
  (cd "$work"; mkdir "$1"; "$YGGDRASIL_BIN" shake control.shen "$@" >/dev/null)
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
