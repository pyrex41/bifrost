#!/bin/sh
set -eu
runner=$1
work=$2
export BIFROST_YGGDRASIL_BIN="$work/legacy builder"
cat >"$BIFROST_YGGDRASIL_BIN" <<'BUILDER'
#!/bin/sh
set -eu
test "$1" = run
test -f "$2"
test "$4" = --target
case "$5" in jit|scheme) ;; *) exit 7 ;; esac
case "${FAULT:-}:$5" in
  missing:*|single:jit) exit 3 ;;
  crash:jit) exit 7 ;;
  mismatch:jit) echo other ;;
  marker:*) echo absent ;;
  *) echo SENTINEL ;;
esac
BUILDER
chmod +x "$BIFROST_YGGDRASIL_BIN"
mkdir "$work/deploy"
echo '(output "SENTINEL")' >"$work/deploy/a program.shen"
cat >"$work/deploy/suite.json" <<'JSON'
{"cases":[{"name":"artifact","mode":"script","program":"a program.shen","expect":"marker","marker":"SENTINEL"}]}
JSON
set -- "$runner" --suite "$work/deploy/suite.json" --shake --impls shen-jit,shen-scheme
"$@" >"$work/ok-deploy"
grep -E '^artifact +PASS +PASS +PASS$' "$work/ok-deploy"
for fault in missing single crash mismatch marker; do
  if FAULT=$fault "$@" >"$work/bad-deploy" 2>&1; then exit 1; fi
  grep -E '^artifact .*FAIL$' "$work/bad-deploy"
  case "$fault" in
    missing|single) expected='fewer than two buildable targets' ;;
    crash) expected='artifact build/run failed: shen-jit(build/run-failed)' ;;
    mismatch) expected='shaken artifacts DISAGREE: "SENTINEL" <- shen-scheme; "other" <- shen-jit' ;;
    marker) expected='shaken artifacts agree but marker "SENTINEL" absent' ;;
  esac
  grep -F "artifact: $expected" "$work/bad-deploy"
done
