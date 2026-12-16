#!/bin/sh
set -eu
dest=${1:?new image directory}
mkdir "$dest"
dest=$(cd "$dest" && pwd)
cd "$(dirname "$0")/.."
jit=${BIFROST_SHEN_JIT:?absolute path to Shen/JIT 0.16}
"$jit" --version | grep -F '43.7 (port ("native" "0.16")' >/dev/null
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R cases adapters.json image/bifrost.shenmod image/run.shen image/suite.shen image/parity.shen image/ports.shen image/front.shen image/tools.shen image/skills.shen image/bench.shen shen/report.shen shen/markdown.shen shen/install.shen shen/scope.shen shen/cli.shen shen/judge.shen shen/normalize.shen shen/matrix.shen "$work"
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
  *) platform=posix ;;
esac
printf '(set *bf-platform* "%s")\n' "$platform" >>"$work/data.shen"
CFLAGS="-O2" sh "$(dirname "$jit")/lib/build-process.sh" "$dest/shen-process.so"
CFLAGS="-O2" sh "$(dirname "$jit")/lib/build-fs.sh" "$dest/shen-fs.so"
(cd "$work" && "$jit" build bifrost.shenmod --open -o "$dest/bifrost-image")
cp -R skills programs benchmarks/sum-mid.sjk image/bifrost LICENSE "$dest/"
mkdir "$dest/jit-licenses"
cp "$(dirname "$jit")"/LICENSE*.txt "$dest/jit-licenses/"
