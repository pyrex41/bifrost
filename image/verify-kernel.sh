#!/bin/sh
# Compile a real kernel defect. Keep the stage-1 compilers and program fixed.
set -eu
cd "$(dirname "$0")/.."
default=${1:?default controller}
closed=${2:?closed controller}
stock=${3:?process-enabled shaker directory}
root=${BIFROST_YGGDRASIL_DIR:?pinned Yggdrasil repository}
compiler=${BIFROST_KERNEL_COMPILER:?Shen/Scheme 0.51}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
archive="$work/kernel.tgz"
tag=$(jq -er '.kernels["43.7"].tag' "$root/versions.json")
curl -fsSL --max-time 90 --retry 2 "https://github.com/Shen-Language/shen-sources/releases/download/$tag/ShenOSKernel-43.7.tar.gz" -o "$archive"
for pass in first repeat; do
  "$root/scripts/kernel-rebuild.sh" --host "$compiler" --archive "$archive" \
    --compose "${COMPOSE:-shen-compose}" --layer "$PWD/compose/layers/kernel-fault" \
    --output "$work/$pass" >"$work/$pass.log"
done
cmp "$work/first/kernel-rebuild.receipt" "$work/repeat/kernel-rebuild.receipt"
diff -ru "$work/first/klambda" "$work/repeat/klambda"
cp -R "$stock" "$work/changed"
# Only the sixteen runtime modules are bundled. The upstream build
# emits additional extension modules that the shaker does not load.
set -- "$work"/changed/KLambda/43.7/*.kl
test "$#" = 16
for target do
  file="$work/first/klambda/${target##*/}"
  case "$target" in
    */sys.kl) if cmp -s "$file" "$target"; then exit 1; fi ;;
    *) cmp "$file" "$target" ;;
  esac
  cp "$file" "$target"
done
go build -o "$work/replay" qualification/testdata/execute.go
cp compose/kernel-probe.json compose/probe.shen "$stock/yggdrasil.shen" "$work/"
cd "$work"
export BIFROST_YGGDRASIL_DIR=$work BIFROST_YGGDRASIL_BIN="$work/driver"
export ORIGINAL="$stock/yggdrasil" MUTANT="$work/changed/yggdrasil"
cat >driver <<'DRIVER'
#!/bin/sh
set -eu
test "$1" = shake
test "$4" = --host
if [ "${FAULT:-0}" = 1 ] && [ "$5" -ef "$BIFROST_SHEN_SCHEME" ]; then
  exec "$MUTANT" "$@"
fi
exec "$ORIGINAL" "$@"
DRIVER
chmod +x driver
set -- --suite kernel-probe.json --qualify --impls shen-jit,shen-scheme
for cli in "$default" "$closed"; do
  FAULT=0 "$cli" "$@" >clean 2>&1
  grep -E '^kernel-fault +PASS +PASS +PASS$' clean
  rc=0
  FAULT=1 "$cli" "$@" >fault 2>&1 || rc=$?
  test "$rc" = 1
  grep -E '^kernel-fault +FAIL +FAIL +FAIL$' fault
done
"$ORIGINAL" shake probe.shen before --host "$BIFROST_SHEN_SCHEME"
"$MUTANT" shake probe.shen after --host "$BIFROST_SHEN_SCHEME"
cmp before/probe.kl after/probe.kl
if cmp -s before/kernel.kl after/kernel.kl; then exit 1; fi
./replay before kernel-probe >observed
./replay after kernel-probe >mutated
printf 'count=2\n' | cmp - observed
printf 'count=4\n' | cmp - mutated
