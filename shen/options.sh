#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
pin=$(cat shen/yggdrasil.rev)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
repo=${YGGDRASIL_DIR:-../yggdrasil}
if ! git -C "$repo" cat-file -e "$pin^{commit}" 2>/dev/null; then
  test -z "${YGGDRASIL_DIR:-}" || exit 1
  repo="$work/source"
  git init -q "$repo"
  git -C "$repo" fetch -q --depth 1 https://github.com/pyrex41/yggdrasil.git "$pin"
fi
mkdir "$work/out"
git -C "$repo" show "$pin:shen/cli.shen" >"$work/cli.shen"
"${COMPOSE:-shen-compose}" --source "$work" --file cli.shen --layer compose/layers/options --output "$work/out"
case ${1:---check} in
  --write) cp "$work/out/cli.shen" shen/options.shen ;;
  --check) diff -u shen/options.shen "$work/out/cli.shen" ;;
  *) exit 2 ;;
esac
