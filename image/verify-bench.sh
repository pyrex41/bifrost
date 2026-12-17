#!/bin/sh
set -eu
runner=$1
mkdir -p "$2/bench work/tools" "$2/bench work/src"
cd "$2/bench work/src"
export PATH="$PWD/../tools:$PATH" BIFROST_SHEN_JOY="$PWD/../tools/joy" BIFROST_SHEN_GO_DIR="$PWD"
touch go.mod
cat >../tools/joy <<'JOY'
#!/bin/sh
set -eu
case "$1" in
 compile) test "$3" = core && grep 8000 "$4" >/dev/null && touch "$6" ;;
 bench) test -f "$2" && test "$4" = 23 || exit 1
   echo "{\"iterations\":23,\"steps_per_op\":96012,\"ns_per_op\":${NS:-12.5}}" ;;
 inspect) test -z "${FAIL_INSPECT:-}" || exit 3
   echo 'checksum: d935564b' ;;
 *) exit 1 ;;
esac
JOY
cat >../tools/go <<'GO'
#!/bin/sh
set -eu
if test "$1" = version; then echo "fixture go"; exit; fi
test "$GOTOOLCHAIN" = local
test "$*" = 'test ./kl -run ^$ -bench ^BenchmarkVMSumMid$ -benchmem -count 2 -benchtime 17ms'
printf 'BenchmarkVMSumMid-8\t  120 24 ns/op\nBenchmarkVMSumMidOther 1 999 ns/op\n'
if test -z "${SHORT:-}"; then echo 'BenchmarkVMSumMid 120 26 ns/op'; fi
GO
chmod +x ../tools/*
set -- bench shen-joy-vs-shen-go --samples=2 --iterations 23 --benchtime=17ms
"$runner" "$@" --output "report file" >actual
cmp actual "report file"
grep -Fx '| shen-joy | 12 | 12-12 | 2 |' actual
grep -F 'shen-joy is 2.00x faster than shen-go' actual
grep -F -- '--samples 2 --iterations 23 --benchtime 17ms' actual
"$runner" "$@" --json --output=result >actual
cmp actual result
jq -e '.schema==1 and .samples==2 and .shen_joy_ns_per_op==[12.5,12.5] and
  .shen_go_ns_per_op==[24,26] and .shen_joy_steps_per_op==96012 and
  .image_checksum=="d935564b" and .shen_joy_revision=="unknown"' actual >/dev/null
for fault in NS=-1 NS=bad SHORT=1 FAIL_INSPECT=1; do
  if env "$fault" "$runner" "$@" --output bad >log 2>&1; then exit 1; fi
  test ! -e bad
done
rc=0
"$runner" bench --samples 0 >log 2>&1 || rc=$?
test "$rc" = 2

for input in bad 0x 08 1__0 9223372036854775808; do
  rc=0
  "$runner" bench --samples="$input" --samples=0 >log 2>&1 || rc=$?
  test "$rc" = 2
  problem='parse error'
  if [ "$input" = 9223372036854775808 ]; then problem='value out of range'; fi
  grep -Fx "invalid value \"$input\" for flag -samples: $problem" log
done
