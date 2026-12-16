#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
root=${BIFROST_YGGDRASIL_DIR:?absolute path to Yggdrasil checkout}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
image/build.sh "$work/controller"
YGGDRASIL_HOST="$BIFROST_SHEN_JIT" "$root/scripts/build-image.sh" --posix "$work/shaker"
export REAL_SHAKER="$work/shaker/yggdrasil" LOG="$work/calls" ALT="$work/fault/fib.shen"
export BIFROST_YGGDRASIL_BIN="$work/instrumented"
mkdir "$work/fault" "$work/programs"
cp "$root/tests/fib.shen" "$work/programs/"
cp -R compose "$work/"
(cd "$work" && "${COMPOSE:-shen-compose}" --config compose/fault-compose.shen --output fault)
cat >"$BIFROST_YGGDRASIL_BIN" <<'DRIVER'
#!/bin/sh
set -eu
test "$1" = shake
test "$4" = --host
if [ "$5" -ef "$BIFROST_SHEN_SCHEME" ]; then
  echo scheme
elif [ "$5" -ef "$BIFROST_SHEN_JIT" ]; then
  echo jit
elif [ -n "${BIFROST_SHEN_WASM:-}" ] && [ "$5" -ef "$BIFROST_SHEN_WASM" ]; then
  echo wasm
else
  exit 2
fi >>"$LOG"
"$REAL_SHAKER" "$@"
if [ "${INJECT:-}" = yes ] && [ "$5" -ef "$BIFROST_SHEN_JIT" ]; then
  "$REAL_SHAKER" shake "$ALT" "$3.bad" --host "$5"
  for file in kernel.kl yggdrasil.manifest yggdrasil.manifest.txt; do
    cmp "$3/$file" "$3.bad/$file"
  done
  if cmp -s "$3/fib.kl" "$3.bad/fib.kl"; then exit 1; fi
  cp "$3.bad/fib.kl" "$3/fib.kl"
fi
DRIVER
chmod +x "$BIFROST_YGGDRASIL_BIN"
printf '%s\n' scheme scheme jit jit >"$work/expected"
set -- "$work/controller/bifrost" --heavy --only yggdrasil-shake-parity
"$@" >"$work/ok"
grep -E '^yggdrasil-shake-parity +PASS +PASS +PASS$' "$work/ok"
diff -u "$work/expected" "$LOG"
: >"$LOG"
if INJECT=yes "$@" >"$work/bad" 2>&1; then exit 1; fi
grep -E '^yggdrasil-shake-parity +FAIL +FAIL +FAIL$' "$work/bad"
grep 'artifacts differ across hosts' "$work/bad"
diff -u "$work/expected" "$LOG"

if [ -n "${BIFROST_SHEN_WASM:-}" ]; then
  ports=shen-jit,shen-scheme,shen-wasm
  runner="$work/controller/bifrost"
  "$runner" --impls "$ports" --json >"$work/three"
  sed '1d' "$work/three" >"$work/matrix"
  diff -u image/three.txt "$work/matrix"
  head -n1 "$work/three" | jq -e '
    .available == ["shen-scheme","shen-jit","shen-wasm"] and
    ([.cases[].impls[] | select(.status != "SKIP")] | length) == 215 and
    .cases["namespace-externals-expression"].impls["shen-wasm"].status == "SKIP"
  ' >/dev/null
  if "$runner" --impls shen-jit,shen-wasm --only namespace-externals-expression >"$work/single" 2>&1; then exit 1; fi
  grep 'fewer than two participating ports' "$work/single"
  : >"$LOG"
  "$@" --impls "$ports" >"$work/heavy"
  grep -E '^yggdrasil-shake-parity +PASS +PASS +PASS +PASS$' "$work/heavy"
  printf '%s\n' wasm wasm >>"$work/expected"
  diff -u "$work/expected" "$LOG"
fi
