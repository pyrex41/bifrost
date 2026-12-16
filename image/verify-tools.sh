#!/bin/sh
set -eu
runner=$1
work=$2
mkdir "$work/tool workspace"
cd "$work/tool workspace"
mkdir src tools
export HOME="$PWD/home" PATH="$PWD/tools:$PATH" LOG="$PWD/command.log"
export GIT_AUTHOR_NAME=fixture GIT_COMMITTER_NAME=fixture
export GIT_AUTHOR_EMAIL=fixture@example.invalid GIT_COMMITTER_EMAIL=fixture@example.invalid
unset SHEN_KERNEL BIFROST_PORTS_ROOT BIFROST_TEST_LUA BIFROST_TEST_LUA_REF BIFROST_TEST_LUA_GIT
git init -q src
printf '#!/bin/sh\necho 43.7\n' >src/launcher
chmod +x src/launcher
git -C src add launcher
git -C src commit -qm initial
git -C src tag v1
cat >adapters.json <<'JSON'
{
 "shen-lua": {
   "env":"BIFROST_TEST_LUA","default_paths":["clone/bin with spaces"],
   "kernel":"43.7","kernels":{"43.4":{"install":{"ref":"v3"}}},"eval":["{bin}","-e","{expr}"],
   "install":{"method":"git-build","needs":["git","cp"],"ref":"v1","git":"./src","package":"shen","version":"0.11.0-1","lua_version":"5.1"},
   "build":{"cwd":"clone","steps":[["cp","launcher","{out}"],["test","-x","{out}"]],"out":"bin with spaces"}
 },
 "shen-jit":{"status":"experimental","env":"BIFROST_TEST_PORT","default_paths":[]}
}
JSON
"$runner" install shen-lua >install
grep '^installed shen-lua' install
"$runner" install shen-lua >already
grep 'already installed' already
echo '# changed' >>src/launcher
git -C src commit -qam changed
git -C src tag v2
"$runner" install shen-lua --force --ref v2
cmp src/launcher 'clone/bin with spaces'
BIFROST_TEST_LUA_REF=v1 "$runner" install --force shen-lua
test "$(git -C clone rev-parse HEAD)" = "$(git -C src rev-parse v1)"
"$runner" install shen-lua --ref="$(git -C src rev-parse HEAD)" --force
cmp src/launcher 'clone/bin with spaces'
rc=0
"$runner" install shen-jit || rc=$?
test "$rc" = 2
for tool in brew npm luarocks nix yggdrasil; do
  printf '#!/bin/sh\nprintf "%%s\\n" "$@" >"$LOG"\n' >"tools/$tool"
  chmod +x "tools/$tool"
done
"$runner" install shen-lua --method luarocks --force
printf '%s\n' --lua-version=5.1 install shen 0.11.0-1 >expected
diff -u expected "$LOG"
"$runner" install shen-lua --method brew --force
printf '%s\n' install shen >expected
diff -u expected "$LOG"
"$runner" install shen-lua --method npm --force
printf '%s\n' install -g shen >expected
diff -u expected "$LOG"
mkdir shen-lua shen-jit
touch shen-lua/flake.nix shen-jit/flake.nix
"$runner" env --root . shen-jit all shen-jit -- bifrost eval -e '(+ 1 2)'
printf '%s\n' shell "path:$PWD/shen-jit#toolchain" "path:$PWD/shen-lua#toolchain" --command "$runner" eval -e '(+ 1 2)' >expected
diff -u expected "$LOG"
"$runner" env shen-jit --root=. -- echo '' '--root=literal' --
printf '%s\n' shell "path:$PWD/shen-jit#toolchain" --command echo '' '--root=literal' -- >expected
diff -u expected "$LOG"
SHELL='my shell' "$runner" env --root . shen-jit
printf '%s\n' shell "path:$PWD/shen-jit#toolchain" --command 'my shell' >expected
diff -u expected "$LOG"
BIFROST_YGGDRASIL_BIN="$PWD/tools/yggdrasil" "$runner" build 'my input.shen' out --target=go --run
printf '%s\n' run 'my input.shen' out --target go >expected
diff -u expected "$LOG"

printf '#!/bin/sh\necho 43.4\n' >src/launcher
git -C src commit -qam alternate
git -C src tag v3
SHEN_KERNEL=43.4 "$runner" install shen-lua
cmp src/launcher 'clone/bin with spaces'
rc=0
SHEN_KERNEL=99 "$runner" install shen-lua --force || rc=$?
test "$rc" = 2
cmp src/launcher 'clone/bin with spaces'

# Successful backend exit alone cannot establish a successful install.
mv 'clone/bin with spaces' saved
rc=0
"$runner" install shen-lua --method brew --force >missing 2>&1 || rc=$?
test "$rc" = 1
grep -F 'installed but launcher still not found' missing
mv saved 'clone/bin with spaces'
rc=0
"$runner" install shen-lua --method brew --force >wrong 2>&1 || rc=$?
test "$rc" = 1
grep -F 'does not report kernel 43.7' wrong

SHELL=bifrost "$runner" env --root . shen-jit
printf '%s\n' shell "path:$PWD/shen-jit#toolchain" --command "$runner" >expected
diff -u expected "$LOG"
# A failed backend must never fall through to the stale launcher.
printf '#!/bin/sh\nexit 9\n' >tools/brew
rc=0
"$runner" install shen-lua --method brew --force >failed 2>&1 || rc=$?
test "$rc" = 9
if grep -F 'installed shen-lua ->' failed; then exit 1; fi
