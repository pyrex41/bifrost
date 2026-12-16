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
"$runner" repl --impl shen-jit </dev/null >banner 2>source
grep 'shen-jit' banner
grep -Fx '# bifrost repl on shen-jit (--impl)' source
cat >fake <<'DRIVER'
#!/bin/sh
printf 'test\nrun time: 1\n'
exit 7
DRIVER
chmod +x fake
for flag in '' --raw; do
  rc=0
  BIFROST_SHEN_JIT="$PWD/fake" "$runner" eval --impl=shen-jit -e x $flag >actual || rc=$?
  test "$rc" = 7
  if test -z "$flag"; then printf 'test\n'; else printf 'test\nrun time: 1\n'; fi >expected
  diff -u expected actual
done
rc=0
"$runner" eval >missing 2>&1 || rc=$?
test "$rc" = 2
grep 'need -e EXPR' missing
