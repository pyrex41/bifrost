#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
image/build.sh "$work/a"
image/build.sh "$work/longer output directory"
cmp "$work/a/bifrost-image" "$work/longer output directory/bifrost-image"
image/build.sh "$work/open" --open
for profile in a open; do
  run="$work/$profile/bifrost"
  scratch="$work/fixtures-$profile"
  mkdir "$scratch"
  for feature in bench deploy tools front skills suite; do
    sh "image/verify-$feature.sh" "$run" "$scratch"
  done
  "$run" --json --impls=shen-jit,shen-scheme >"$work/report-$profile"
done
cmp "$work/report-a" "$work/report-open"
cp "$work/report-a" "$work/report"
head -n 1 "$work/report" | jq -e '
  .available == ["shen-scheme","shen-jit"] and .skipped == {} and
  (.cases | length) == 82 and
  ([.cases[] | select((.impls | length) == 2)] | length) == 72 and
  .cases["int-mul"].impls["shen-jit"].norm == "42" and
  .cases["int-mul"].impls["shen-scheme"].norm == "42" and
  .cases["version-expr-42.2"].impls == {}' >/dev/null
sed '1d' "$work/report" >"$work/table"
diff -u image/matrix.txt "$work/table"
"$work/a/bifrost" --list --only int-mul,version-probe-43.1 >"$work/list"
grep -Fx 'Cases (2):' "$work/list"
grep -E '^  int-mul +eval +output$' "$work/list"
grep -E '^  version-probe-43.1 +version +version$' "$work/list"
if "$work/a/bifrost" --impls shen-jit --only int-mul >"$work/single" 2>&1; then exit 1; fi
grep 'requires distinct' "$work/single"
"$work/a/bifrost" --verdicts >"$work/result"
grep -Fx 'Executed 72 cases on two ports' "$work/result"
sed '$d' "$work/result" >"$work/verdicts"
diff -u image/expected.txt "$work/verdicts"
"$work/open/bifrost" --verdicts >"$work/baseline"
cmp "$work/baseline" "$work/result"
test "$(wc -c <"$work/a/bifrost-image")" -lt "$(wc -c <"$work/open/bifrost-image")"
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
wc -c "$work/a/bifrost-image" "$work/a/shen-process.so" "$work/a/shen-fs.so"
