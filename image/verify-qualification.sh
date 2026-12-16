#!/bin/sh
set -eu
default=${1:?default binary}
image=${2:?saved controller}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cd "$work"
cat >broken <<'HOST'
#!/bin/sh
if [ "$1" = --version ]; then exec "$REAL_SCHEME" "$@"; fi
echo 42
touch "$OBSERVED"
exit 17
HOST
chmod +x broken
export REAL_SCHEME="$BIFROST_SHEN_SCHEME" OBSERVED="$work/observed"
for cli in "$default" "$image"; do
  pair=shen-jit,shen-scheme
  "$cli" --qualify --impls "$pair" --only int-mul >pass
  grep -E '^int-mul +PASS +PASS +PASS$' pass
  reject() {
    if "$cli" --qualify "$@" >failure 2>&1; then
      echo "unexpected qualification success for $*" >&2
      exit 1
    fi
    test -s failure
    if grep -E 'panic:|segmentation fault' failure; then exit 1; fi
  }
  rm -f "$OBSERVED"
  (export BIFROST_SHEN_SCHEME="$work/broken"; reject --impls "$pair" --only int-mul)
  test -f "$OBSERVED"
  grep 'exit 17' failure
  reject --impls shen-jit --only int-mul
  reject --impls "$pair,missing" --only int-mul
  reject --impls "$pair,shen-jit" --only int-mul
  reject --impls "$pair" --only int-mul,missing
  reject --impls "$pair" --only int-mul,int-mul
  reject --impls "$pair" --only int-mul --list
  reject --impls "$pair" --only int-mul --list --json
  reject --impls "$pair" int-mul
  reject --impls "$pair" --only int-mul,version-probe-43.1
  grep 'qualification requires every selected port' failure
  (export BIFROST_SHEN_SCHEME="$BIFROST_SHEN_JIT"; reject --impls "$pair" --only int-mul)
done
