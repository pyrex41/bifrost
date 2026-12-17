#!/bin/sh
# Historical builder interoperability. Current Yggdrasil handles stage one.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
: "${BIFROST_SHEN_GO:?}" "${BIFROST_SHEN_LUA:?}" "${BIFROST_SHEN_JIT:?}"
export YGGDRASIL_HOST="$BIFROST_SHEN_JIT"
export YGGDRASIL_SHEN_LUA_DIR=$(dirname "$(dirname "$BIFROST_SHEN_LUA")")
export YGGDRASIL_SHEN_GO_DIR="$work/shen-go"
export BIFROST_YGGDRASIL_BIN="$work/yggdrasil"
checkout() {
  git init -q "$1"
  git -C "$1" fetch -q --depth 1 "https://github.com/pyrex41/$2.git" "$3"
  git -C "$1" checkout -q --detach FETCH_HEAD
  test "$(git -C "$1" rev-parse HEAD)" = "$3"
}
checkout "$work/legacy" yggdrasil a5a8b473b186c76c33f3257a0746b420c582493a
checkout "$YGGDRASIL_SHEN_GO_DIR" shen-go "$(jq -er '.["shen-go"].install.ref' adapters.json)"
(cd "$work/legacy" && go build -o "$BIFROST_YGGDRASIL_BIN" .)
go build -o "$work/cli" .
image/build.sh "$work/app"
for runner in "$work/cli" "$work/app/bifrost"; do
  "$runner" --impls shen-lua,shen-go --shake --only recursion-fib-file --json >"$work/report"
  sed '/^$/q' "$work/report" | jq -e '
    .available == ["shen-go","shen-lua"] and
    (.cases["recursion-fib-file"] |
      .verdict == "PASS" and
      .impls["shen-go"] == {"status":"PASS","norm":"6765"} and
      .impls["shen-lua"] == {"status":"PASS","norm":"6765"})
  ' >/dev/null
done
sh image/verify-installs.sh "$work/cli" "$work/app" \
  "$YGGDRASIL_SHEN_GO_DIR" "$YGGDRASIL_SHEN_LUA_DIR"
