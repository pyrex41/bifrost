#!/bin/sh
set -eu
runner=$1
work=$2
export XDG_CONFIG_HOME="$work/config"
mkdir "$work/front"
cp programs/fib.shen "$work/front/"
cd "$work/front"
"$runner" use shen-jit
test "$(cat "$XDG_CONFIG_HOME/bifrost/impl")" = shen-jit
test "$("$runner" eval -e '(+ 2 3)')" = 5
"$runner" use shen-scheme --project
test "$(cat .bifrost-impl)" = shen-scheme
"$runner" impls --versions >ports
grep -E '^shen-scheme +installed +43.7 .* \*$' ports
grep -Fx 'active impl: shen-scheme (.bifrost-impl)  [--versions probed live]' ports
"$runner" run fib.shen >actual
grep -Fx '6765' actual
cp fib.shen ./-dash.shen
"$runner" run -- -dash.shen >actual
grep -Fx '6765' actual
test "$("$runner" eval --raw=FALSE --expr=1 -e=2)" = 2
"$runner" repl --impl shen-jit </dev/null >banner 2>source
grep 'shen-jit' banner
grep -Fx '# bifrost repl on shen-jit (--impl)' source
cat >fake <<'DRIVER'
#!/bin/sh
printf 'Picked up JAVA_TOOL_OPTIONS: x\nNOTE: Picked up JDK_JAVA_OPTIONS: y\nPicked up _JAVA_OPTIONS: z\ntest\nrun time: 1\n'
exit 7
DRIVER
chmod +x fake
for flag in '' --raw; do
  rc=0
  BIFROST_SHEN_JIT="$PWD/fake" "$runner" eval --impl=shen-jit -e x $flag >actual || rc=$?
  test "$rc" = 7
  if test -z "$flag"; then printf 'test\n'; else printf 'Picked up JAVA_TOOL_OPTIONS: x\nNOTE: Picked up JDK_JAVA_OPTIONS: y\nPicked up _JAVA_OPTIONS: z\ntest\nrun time: 1\n'; fi >expected
  diff -u expected actual
done
rc=0
"$runner" eval >missing 2>&1 || rc=$?
test "$rc" = 2
grep 'need -e EXPR' missing

# Exercise the final LuaRocks fallback with no registry or environment hit.
mkdir -p "lua tools"
cat >"lua tools/shen" <<'LAUNCH'
#!/bin/sh
case "$2" in
  '(port)') echo "$FAKE_PORT" ;;
  '(version)') echo "$FAKE_KERNEL" ;;
  *) echo 42 ;;
esac
LAUNCH
chmod +x "lua tools/shen"
echo '{"shen-lua":{"kernel":"43.7","default_paths":["absent"],"eval":["{bin}","-e","{expr}"]}}' >lua.json
export PATH="$PWD/lua tools:$PATH" BIFROST_ADAPTERS="$PWD/lua.json" FAKE_PORT=shen-lua FAKE_KERNEL=43.7
unset SHEN_KERNEL
"$runner" eval --impl shen-lua -e '(+ 40 2)' >answer
grep -Fx 42 answer
if FAKE_PORT=shen-go "$runner" eval --impl shen-lua -e '(+ 40 2)' >wrong 2>&1; then exit 1; fi
if FAKE_KERNEL=42 "$runner" eval --impl shen-lua -e '(+ 40 2)' >wrong 2>&1; then exit 1; fi
if SHEN_KERNEL=42 "$runner" eval --impl shen-lua -e '(+ 40 2)' >wrong 2>&1; then exit 1; fi
