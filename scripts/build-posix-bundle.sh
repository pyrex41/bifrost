#!/bin/sh
set -eu
out=${1:?usage: build-posix-bundle.sh OUTPUT-DIRECTORY}
case "$out" in /*) ;; *) out="$PWD/$out" ;; esac
mkdir -p "$out"
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
: "${BIFROST_SHEN_JIT:?set BIFROST_SHEN_JIT to the pinned Shen/JIT executable}"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT HUP INT TERM
arch=$(uname -m)
case "$arch" in aarch64) arch=arm64 ;; esac
name="bifrost-posix-$(uname -s | tr '[:upper:]' '[:lower:]')-$arch"
"$root/image/build.sh" "$stage/$name"
pin=$(cat "$root/shen/yggdrasil.rev")
repo=${YGGDRASIL_DIR:-"$root/../yggdrasil"}
if ! git -C "$repo" cat-file -e "$pin^{commit}" 2>/dev/null; then
    if test -n "${YGGDRASIL_DIR:-}"; then echo "missing pinned Yggdrasil commit $pin" >&2; exit 1; fi
    repo="$stage/source"
    git init -q "$repo"
    git -C "$repo" fetch -q --depth 1 https://github.com/pyrex41/yggdrasil.git "$pin"
fi
mkdir "$stage/packer"
git -C "$repo" archive "$pin" pack scripts/pack-image.sh tests/fib.shen >"$stage/packer.tar"
tar -xf "$stage/packer.tar" -C "$stage/packer"
cp -R "$stage/packer/tests" "$stage/$name/"
YGGDRASIL_HOST="$BIFROST_SHEN_JIT" sh "$stage/packer/scripts/pack-image.sh" \
  "$stage/$name" "$root/compose/layers/pack" "$stage/bifrost-single"
mv "$stage/bifrost-single" "$stage/$name/"
archive="$out/$name.tar.gz"
# Canonical headers across BSD and GNU systems, including the gzip timestamp.
python3 - "$stage" "$name" "$archive" <<'PYTHON'
import gzip, os, sys, tarfile
stage, name, archive = sys.argv[1:]
os.chdir(stage)

def canonical(info):
    info.uid = info.gid = info.mtime = 0
    info.uname = info.gname = ""
    info.mode = 0o755 if info.isdir() or info.mode & 0o111 else 0o644
    return info

with open(archive, "wb") as target, gzip.GzipFile(filename="", mode="wb", fileobj=target, mtime=0) as stream:
    with tarfile.open(mode="w|", fileobj=stream) as tar:
        tar.add(name, filter=canonical)
PYTHON
(cd "$out" && shasum -a 256 "$(basename "$archive")" > checksums.txt)
printf '%s\n' "$archive"
