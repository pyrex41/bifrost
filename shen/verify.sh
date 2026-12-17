#!/bin/sh
# Build the same Go boundary with each kernel. Never modify embedded inputs.
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export BIFROST_SHEN_JIT="${YGGDRASIL_HOST:?}"
if [ -z "${YGGDRASIL_BIN:-}" ]; then
  shen/bootstrap.sh "$work/shaker"
  export YGGDRASIL_BIN="$work/shaker"
fi
shen/build.sh --check
mkdir "$work/full"
shen/build.sh --full "$work/full"
# Every nonempty user module must be in the release embed list.
for module in shen/generated/*.kl; do
  case "$module" in */kernel.kl) continue ;; esac
  if test -s "$module"; then grep -Fq "$module" image_release.go; fi
done
go build -trimpath -o "$work/release" .
go build -trimpath -tags referencekernel -o "$work/sliced" .
go test -tags referencekernel -run 'Test(JudgeParity|Deployment|Normalize|Median|Router|InstallRecipe|ExpandPort|ShenInstall|ShenCommandFlags|ShenCount|Skill|ParseKL|Scope|StrictParity|ReadUser)' .
# Build from an isolated copy. Avoid hidden build state in the checkout.
mkdir "$work/app"
cp -R *.go go.mod go.sum adapters.json benchmarks cases programs examples skills shen "$work/app/"
cp "$work/full/"*.kl "$work/app/shen/generated/"
(cd "$work/app"; go test -tags referencekernel -run 'Test(JudgeParity|Deployment|Normalize|Median|Router|InstallRecipe|ExpandPort|ShenInstall|ShenCommandFlags|ShenCount|Skill|ParseKL|Scope|StrictParity|ReadUser)' .; go build -tags referencekernel -trimpath -o "$work/whole" .)
for name in release sliced whole; do
  "$work/$name" skills check --impl shen-jit >"$work/$name.skills"
  diff -u image/skill-check.txt "$work/$name.skills"
  "$work/$name" impls >"$work/$name.ports"
  grep -Eq '^shen-jit +installed ' "$work/$name.ports"
  "$work/$name" --impls shen-jit >"$work/$name.log"
  grep -Eq 'SUMMARY: [1-9][0-9]* pass, .* 0 FAIL .*1 impls' "$work/$name.log"
done
diff -u "$work/whole.ports" "$work/sliced.ports"
diff -u "$work/whole.ports" "$work/release.ports"
diff -u "$work/whole.log" "$work/sliced.log"
diff -u "$work/whole.log" "$work/release.log"
wc -c "$work/full/kernel.kl" shen/generated/kernel.kl "$work/release" "$work/sliced" "$work/whole"
