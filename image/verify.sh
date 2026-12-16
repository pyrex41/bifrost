#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
image/build.sh "$work/a"
image/build.sh "$work/b"
cmp "$work/a/bifrost-image" "$work/b/bifrost-image"
"$work/a/bifrost" >"$work/result"
grep -Fx 'Executed 72 cases on two ports' "$work/result"
sed '$d' "$work/result" >"$work/verdicts"
diff -u image/expected.txt "$work/verdicts"
if BIFROST_SHEN_SCHEME="$BIFROST_SHEN_JIT" "$work/a/bifrost" int-mul >"$work/duplicate" 2>&1; then exit 1; fi
grep 'unexpected host' "$work/duplicate"
if "$work/a/bifrost" int-mul unknown >"$work/missing" 2>&1; then exit 1; fi
grep 'unavailable case' "$work/missing"
mkdir "$work/fault"
"${COMPOSE:-shen-compose}" --config compose/fault-compose.shen --output "$work/fault"
cp "$work/fault/fib.shen" "$work/a/programs/fib.shen"
if "$work/a/bifrost" recursion-fib-file >"$work/bad" 2>&1; then exit 1; fi
grep -Fx 'FAIL recursion-fib-file' "$work/bad"
grep '10946' "$work/bad"
wc -c "$work/a/bifrost-image" "$work/a/shen-process.so"
