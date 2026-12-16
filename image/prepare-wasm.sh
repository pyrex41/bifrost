#!/bin/sh
# Both qualification jobs must use the same bootstrapped host.
set -eu
shaker=${1:?Yggdrasil checkout}
wasm=${2:?new Wasm directory}
pin=$(jq -er '.hosts["shen-wasm"].releases.main.commit' "$shaker/versions.json")
test "$pin" = "$(jq -er '.["shen-wasm"].install.ref' "$(dirname "$0")/../adapters.json")"
git init -q "$wasm"
git -C "$wasm" fetch --depth 1 https://github.com/pyrex41/shen-wasm.git "$pin"
git -C "$wasm" checkout --detach FETCH_HEAD
(cd "$wasm" && npm ci --legacy-peer-deps --no-audit --no-fund && node --stack-size=4000 --import tsx scripts/bootstrap-shen.mjs)
cmp "$wasm/build/shen-stage1.wasm" "$wasm/build/shen-stage2.wasm"
