#!/bin/sh
set -eu
unset SHEN_JIT_PATH SHEN_JIT_IMAGE
dest=${1:?new image directory}
packer=
case ${3:-} in
  --pack) packer=${4:?path to the pinned packer} ;;
  "") ;;
  *) echo "expected --pack DIRECTORY" >&2; exit 2 ;;
esac
case ${2:---closed} in
  --open) set -- --open ;;
  --closed) set -- --closed ;;
  *) echo "expected --open or --closed" >&2; exit 2 ;;
esac
mkdir "$dest"
dest=$(cd "$dest" && pwd)
cd "$(dirname "$0")/.."
jit=${BIFROST_SHEN_JIT:?absolute path to Shen/JIT 0.16}
"$jit" --version | grep -F '43.7 (port ("native" "0.16")' >/dev/null
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R cases adapters.json image/bifrost.shenmod image/run.shen image/suite.shen image/parity.shen image/ports.shen image/front.shen image/tools.shen image/skills.shen shen/startup.shen shen/report.shen shen/markdown.shen shen/install.shen shen/scope.shen shen/cli.shen shen/options.shen shen/judge.shen shen/normalize.shen shen/matrix.shen "$work"
export LC_ALL=C
printf '(set *bf-corpus* (mapcan (fn bf.read-cases) [' >"$work/data.shen"
for file in cases/*.json; do
  case "$file" in *[!a-zA-Z0-9/_.-]*) exit 1 ;; esac
  printf ' "%s"' "$file" >>"$work/data.shen"
done
printf ']))\n' >>"$work/data.shen"
case "$(uname -s)" in
  Darwin) platform=darwin ;;
  Linux) platform=linux ;;
  MINGW*|MSYS*) platform=windows ;;
  *) platform=posix ;;
esac
printf '(set *bf-platform* "%s")\n' "$platform" >>"$work/data.shen"
jitdir=$(dirname "$jit")
flags=-O2
if [ "${OS:-}" = Windows_NT ]; then flags="$flags -Wl,--no-insert-timestamp"; fi
for lib in fs process; do
  (cd "$dest" && CFLAGS="$flags" sh "$jitdir/lib/build-$lib.sh" "shen-$lib.so")
done
# FFI procedures are opaque to the closed builder. Keep the adapter
# declarations from the same pinned distribution that supplies the C code.
if [ "$1" = --closed ]; then
  "${COMPOSE:-shen-compose}" --config compose/closed.shen --output "$work"
  for source in fs process/process; do
    names=$(awk '/^\(define-foreign(-procedure)? / {print $2}' "$jitdir/lib/$source.shen")
    test -n "$names"
    for name in $names; do
      set -- "$@" --keep "${source%%/*}.$name"
    done
  done
else
  cp image/bench.shen "$work/"
fi
# Shen/JIT records module search roots in the saved heap. Invoke it
# through a stable relative name without changing the installed tree.
if [ "$platform" = windows ]; then
  "${COMPOSE:-shen-compose}" --config compose/windows.shen --output "$work"
  (cd "$work" && "$jit" build bifrost.shenmod "$@" -o bifrost-image.exe)
  mv "$work/bifrost-image.exe" "$dest/"
  cp image/bifrost.ps1 "$dest/"
else
  ln -s "$(dirname "$jit")" "$work/toolchain"
  (cd "$work" && ./toolchain/"$(basename "$jit")" build bifrost.shenmod "$@" -o bifrost-image)
  # The length of the build argv can change allocation in the closed heap.
  mv "$work/bifrost-image" "$dest/bifrost-image"
  cp image/bifrost "$dest/"
fi
cp -R skills programs benchmarks/sum-mid.sjk LICENSE "$dest/"
mkdir "$dest/jit-licenses"
cp "$(dirname "$jit")"/LICENSE*.txt "$dest/jit-licenses/"
if [ -n "$packer" ]; then
  cp -R "$packer/tests" "$dest/"
  single="$dest/bifrost-single"
  if [ "$platform" = windows ]; then single="$single.exe"; fi
  YGGDRASIL_HOST="$jit" sh "$packer/scripts/pack-image.sh" "$dest" compose/layers/pack "$work" bifrost.shenmod "$single" "$@"
fi
