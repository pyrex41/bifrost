#!/bin/sh
# All sources and Go modules have been acquired by the caller.
set -eu
cd "$(dirname "$0")/.."
cli=$1
app=$2
go_source=$3
lua_source=$4
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
work=$(cd "$work" && pwd -P)
go_pin=$(jq -er '.["shen-go"].install.ref' adapters.json)
lua_pin=$(jq -er '.["shen-lua"].install.ref' adapters.json)
cache=$(go env GOCACHE)
modules=$(go env GOMODCACHE)
testfile=$PWD/image/verify-installs.shen
for profile in compatibility native; do
  runner=$cli
  if test "$profile" = native; then runner=$app/bifrost; fi
  home="$work/$profile home"
  project="$home/project"
  mkdir -p "$project"
  cp adapters.json "$project/"
  # Go refuses to replace a shell script at the build output path.
  cat >"$project/broken.go" <<'EOF'
package main
import ("fmt"; "os")
func main() { fmt.Println("43.7"); os.Exit(9) }
EOF
  echo "Testing $profile installer"
  (cd "$app"
   env -i PATH="$PATH" HOME="$home" GIT_CONFIG_NOSYSTEM=1 GIT_ALLOW_PROTOCOL=file \
     GOCACHE="$cache" GOMODCACHE="$modules" GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local \
     RUNNER="$runner" PROJECT="$project" PROFILE="$profile" \
     GO_SOURCE="$go_source" GO_PIN="$go_pin" LUA_SOURCE="$lua_source" LUA_PIN="$lua_pin" \
     "$BIFROST_SHEN_JIT" eval -m fs -m process/io -l "$testfile" -e '(install-test.main)')
done
