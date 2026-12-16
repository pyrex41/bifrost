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
elif [ -n "${BIFROST_SHEN_GO:-}" ] && [ "$5" -ef "$BIFROST_SHEN_GO" ]; then
  echo go
elif [ -n "${BIFROST_SHEN_LUA:-}" ] && [ "$5" -ef "$BIFROST_SHEN_LUA" ]; then
  test "$6" = --eval-style
  test "$7" = positional
  echo lua
else
  exit 2
fi >>"$LOG"
"$REAL_SHAKER" "$@"
if [ "${INJECT:-}" = report ] && [ "$5" -ef "$BIFROST_SHEN_JIT" ]; then
  echo mismatch >>"$3/yggdrasil.manifest.txt"
fi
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
# Independently built launchers must reject changes confined to either file.
go build -o "$work/default" .
sh image/verify-qualification.sh "$work/default" "$work/controller/bifrost"
if [ -n "${BIFROST_KERNEL_COMPILER:-}" ]; then
  image/verify-kernel.sh "$work/default" "$work/controller/bifrost" "$work/shaker"
fi
for cli in "$work/default" "$work/controller/bifrost"; do
  for mutation in clean report yes; do
    : >"$LOG"
    status=0
    INJECT="$mutation" "$cli" --qualify --impls shen-jit,shen-scheme --heavy --only yggdrasil-shake-parity >"$work/check" 2>&1 || status=$?
    if [ "$mutation" = clean ]; then
      test "$status" = 0
      grep -E '^yggdrasil-shake-parity +PASS +PASS +PASS$' "$work/check"
    else
      test "$status" = 1
      grep -E '^yggdrasil-shake-parity +FAIL +FAIL +FAIL$' "$work/check"
    fi
    if [ "$cli" = "$work/controller/bifrost" ]; then
      diff -u "$work/expected" "$LOG"
      if [ "$mutation" != clean ]; then grep 'artifacts differ across hosts' "$work/check"; fi
    fi
    sort "$LOG" >"$work/actual"
    sort "$work/expected" >"$work/sorted"
    diff -u "$work/sorted" "$work/actual"
  done
done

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

if [ -n "${BIFROST_SHEN_GO:-}" ]; then
  runner="$work/controller/bifrost"
  if BIFROST_SHEN_GO="$BIFROST_SHEN_JIT" "$runner" --impls shen-go,shen-jit --only int-mul >"$work/duplicate" 2>&1; then exit 1; fi
  grep 'unexpected host' "$work/duplicate"
  : >"$LOG"
  "$runner" --impls shen-jit,shen-go,shen-scheme --heavy --json >"$work/go"
  head -n1 "$work/go" | jq -e '
    .available == ["shen-go","shen-scheme","shen-jit"] and
    ([.cases[].impls[] | select(.status != "SKIP")] | length) == 218 and
    .cases["namespace-externals-expression"].impls["shen-go"].status == "SKIP" and
    .cases["yggdrasil-shake-parity"].verdict == "PASS"
  ' >/dev/null
  printf '%s\n' go go scheme scheme jit jit >"$work/go-expected"
  diff -u "$work/go-expected" "$LOG"
fi

if [ -n "${BIFROST_SHEN_LUA:-}" ]; then
  : >"$LOG"
  "$work/controller/bifrost" --impls shen-jit,shen-lua --heavy \
    --only version-probe-43.7,int-mul,recursion-fib-file,hush-file-write,yggdrasil-shake-parity >"$work/lua"
  grep -E '^version-probe-43.7 +PASS +PASS +PASS$' "$work/lua"
  grep -E '^yggdrasil-shake-parity +PASS +PASS +PASS$' "$work/lua"
  printf '%s\n' lua lua jit jit >"$work/lua-expected"
  diff -u "$work/lua-expected" "$LOG"
fi

# Prove the installed pair can compare exports outside either checkout.
(
  cd "$work"
  unset COMPOSE YGGDRASIL_HOST BIFROST_YGGDRASIL_BIN YGGDRASIL_BIN
  export BIFROST_YGGDRASIL_DIR="$work/shaker"
  ./controller/bifrost --qualify --impls shen-jit,shen-scheme --heavy --only yggdrasil-shake-parity >installed
  grep -E '^yggdrasil-shake-parity +PASS +PASS +PASS$' installed
  test ! -e shaker/tests/fib.kl
)
