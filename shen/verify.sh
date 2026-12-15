#!/bin/sh
# Build the same Go boundary with each kernel. Never modify embedded inputs.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export BIFROST_SHEN_JIT="${YGGDRASIL_HOST:?}"
shen/build.sh --check
mkdir "$work/full"
shen/build.sh --full "$work/full"
go build -trimpath -o "$work/sliced" .
# Build from an isolated copy. Avoid hidden build state in the checkout.
mkdir "$work/app"
cp -R *.go go.mod go.sum adapters.json benchmarks cases programs examples skills shen "$work/app/"
cp "$work/full/"*.kl "$work/app/shen/generated/"
(cd "$work/app"; go test -run 'Test(JudgeParity|Normalize|Median|Router)' .; go build -trimpath -o "$work/whole" .)
for name in sliced whole; do
  "$work/$name" --impls shen-jit >"$work/$name.log"
  grep -Eq 'SUMMARY: [1-9][0-9]* pass, .* 0 FAIL .*1 impls' "$work/$name.log"
done
diff -u "$work/whole.log" "$work/sliced.log"
wc -c "$work/full/kernel.kl" shen/generated/kernel.kl "$work/sliced" "$work/whole"
