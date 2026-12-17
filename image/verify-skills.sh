#!/bin/sh
set -eu
runner=$1
work=$2
root=$PWD
mkdir "$work/skill workspace"
cd "$work/skill workspace"
export HOME="$PWD/home"
"$runner" skills list >listing
diff -u "$root/image/skill-list.txt" listing
for port in shen-jit shen-scheme; do
  "$runner" skills check --impl "$port" >report
  sed "s/(shen-jit)/($port)/" "$root/image/skill-check.txt" >expected
  diff -u expected report
done
"$runner" skills install --target all --project project --dry-run shen-types >preview
test ! -e project
test "$(grep -c '^would install ' preview)" = 4
"$runner" skills install --project project --target all shen-types
for sub in .agents/skills .claude/skills .pi/skills .opencode/skills; do
  cmp "$root/skills/shen-types/SKILL.md" "project/$sub/shen-types/SKILL.md"
done
"$runner" skills install --target all shen-review
for sub in .agents/skills .claude/skills .pi/agent/skills .config/opencode/skills; do
  cmp "$root/skills/shen-review/SKILL.md" "$HOME/$sub/shen-review/SKILL.md"
done
"$runner" skills install --target raw --dir raw shen-thinking
echo stale >raw/shen-thinking/stale.md
if "$runner" skills install --target raw --dir raw shen-thinking >log 2>&1; then exit 1; fi
grep 'exists' log
test -s raw/shen-thinking/stale.md
ln -s "$PWD/home" raw/shen-thinking/unrelated
"$runner" skills install --target raw --dir raw shen-thinking --force
test ! -e raw/shen-thinking/stale.md
test -s "$HOME/.agents/skills/shen-review/SKILL.md"
"$runner" skills check --dir raw --impl shen-jit >report
grep -Fx '2 blocks, 0 failed (shen-jit)' report
mkdir -p raw/fixture/references
touch raw/fixture/SKILL.md
file=raw/fixture/references/nested.md
printf '~~~Shen\n(define bad {number --> string} X -> X)\n~~~\n' >"$file"
if "$runner" skills check --dir raw --impl shen-jit fixture >bad 2>&1; then exit 1; fi
grep -F 'FAIL fixture/references/nested.md:1' bad
printf '~~~shen\n' >"$file"
rc=0
"$runner" skills check --dir raw --impl shen-jit fixture >bad 2>&1 || rc=$?
test "$rc" = 2
grep 'unclosed code fence' bad
printf '~~~shen\n(+ 1 2)\n~~~\n' >"$file"
printf '#!/bin/sh\necho BIFROST-SKILL-OK\nexit 7\n' >broken
chmod +x broken
if BIFROST_SHEN_JIT="$PWD/broken" "$runner" skills check --dir raw --impl shen-jit fixture >bad 2>&1; then exit 1; fi
grep 'host exited unsuccessfully' bad
for fake in 'echo BIFROST-SKILL-OK' 'BIFROST-SKILL-OK
BIFROST-SKILL-ACCEPTED'; do
  printf '#!/bin/sh\ncat <<END\n%s\nEND\n' "$fake" >broken
  if BIFROST_SHEN_JIT="$PWD/broken" "$runner" skills check --dir raw --impl shen-jit fixture >bad 2>&1; then exit 1; fi
  grep -F 'FAIL fixture/references/nested.md:1' bad
done
