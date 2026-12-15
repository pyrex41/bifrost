#!/bin/sh
# Build immutable snapshots with identical toolchain and release flags.
set -eu
: "${YGGDRASIL_DIR:?absolute path to the Yggdrasil checkout}"
cd "$(dirname "$0")/.."
out=${1:?new output directory}
mkdir "$out"
out=$(cd "$out" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
export CGO_ENABLED=0
go version > "$out/builds.txt"
for side in baseline candidate; do
  mkdir "$out/$side"
  for app in bifrost yggdrasil; do
    case $app in
      bifrost) repo=$PWD; ref=cc1a3767a4496bc0edcf2de69f8e7a88a1d491bb ;;
      yggdrasil) repo=$YGGDRASIL_DIR; ref=f05ae3838559af36d4413a9875564631cd8916be ;;
    esac
    if [ "$side" = candidate ]; then ref=$(git -C "$repo" rev-parse HEAD); fi
    printf '%s %s %s\n' "$side" "$app" "$ref" >> "$out/builds.txt"
    git -C "$repo" archive -o "$stage/source.tar" "$ref"
    for copy in first second; do
      dir=$stage/$side-$app-$copy
      mkdir "$dir"
      tar -C "$dir" -xf "$stage/source.tar"
      if [ "$app" = yggdrasil ]; then
        if [ "$copy" = first ]; then
          sh "$dir/scripts/sync-kernel.sh"
        else
          cp -R "$stage/$side-$app-first/KLambda/." "$dir/KLambda/"
        fi
      fi
      (cd "$dir" && go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$stage/$copy" .)
    done
    cmp "$stage/first" "$stage/second"
    mv "$stage/first" "$out/$side/$app"
  done
done
cat "$out/builds.txt"
