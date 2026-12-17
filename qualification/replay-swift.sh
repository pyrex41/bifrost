#!/bin/sh
# A second KLambda interpreter boots both applications without Shen/Go.
set -eu
cd "$(dirname "$0")/.."
swift=${BIFROST_SHEN_SWIFT:?absolute path to Shen/Swift}
seed=${BIFROST_YGGDRASIL_IMAGE:?absolute path to the bare image}
repo=${BIFROST_YGGDRASIL_DIR:?Yggdrasil source directory}
"$swift" --version | grep -F '43.7 (port ("Swift"'
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R "$repo/KLambda" "$work/"
cp "$repo/generated/yggdrasil.shen" "$repo/tests/fib.shen" shen/*.shen "$work/"
cp qualification/testdata/probes.kl qualification/testdata/controller.modules "$work/"
cd "$work"
printf K >accepted
printf 'fib 20 = 6765\n' >expected
for mode in slice full; do
  set --
  if [ "$mode" = full ]; then set -- --no-shake; fi
  mkdir "$mode" "$mode/control" "$mode/self" "$mode/out"
  "$seed" shake control.shen "$mode/control" "$@"
  "$seed" shake yggdrasil.shen "$mode/self" "$@"
  for app in control self; do
    report="$mode/$app/yggdrasil.manifest.txt"
    grep -Fx 'kernel-version=43.7' "$report"
    if [ "$mode" = full ]; then
      grep -Fx 'shaken=false' "$report"
    elif grep -q '^shaken=false$' "$report"; then
      exit 1
    fi
  done
  sed -n 's/^user=//p' "$mode/control/yggdrasil.manifest.txt" >emitted
  cmp controller.modules emitted
  while IFS= read -r file; do
    cat "$mode/control/$file"
    printf '\n'
  done <controller.modules >controller.kl
  printf '\n' >>controller.kl
  cat probes.kl >>controller.kl
  "$swift" --shaken "$mode/control/kernel.kl" controller.kl >actual
  cmp accepted actual
  cp "$mode/self/yggdrasil.kl" shaker.kl
  printf '\n(yggdrasil.shake (cons "fib.shen" ()) "%s/out")\n' "$mode" >>shaker.kl
  "$swift" --shaken "$mode/self/kernel.kl" shaker.kl
  "$swift" --shaken "$mode/out/kernel.kl" "$mode/out/fib.kl" >actual
  cmp expected actual
  echo "Swift verified $mode controller, shaker and downstream Fibonacci"
done
diff -ru slice/out full/out
