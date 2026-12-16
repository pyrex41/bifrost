#!/bin/sh
set -eu
runner=$1
project="$2/test project"
mkdir -p "$project"
cp -R examples/tiny-suite "$project/demo"
cp image/tiny.txt "$project/baseline"
cd "$project"
"$runner" --suite demo/bifrost.suite.json >matrix
diff -u baseline matrix
"$runner" --suite=demo/bifrost.suite.json --list >list
grep -Fx "Suite: tiny-suite  (root $PWD/demo)" list
"$runner" --suite demo/bifrost.suite.json --verdicts >result
grep -Fx 'PASS tiny-self-suite' result
sed 's/ALL PASS/MISSING/' demo/bifrost.suite.json >demo/bad.json
if "$runner" --suite demo/bad.json >bad 2>&1; then exit 1; fi
grep -E '^tiny-self-suite +FAIL +FAIL +FAIL' bad
mkdir -p tests/sub.json root/override default
printf 'first' >default/token
printf 'second' >root/override/token
echo '(do (output "ignore this~%") (output "~A~%" (read-file-as-string "token")) true)' >demo/probe.shen
cat >suite.json <<'JSON'
{"root":"root","cases_dir":"tests","default_cwd":"default","programs_dir":"demo","strip_line_prefixes":["ignore"]}
JSON
cat >tests/b.json <<'JSON'
{"cases":[{"name":"override","mode":"script","program":"probe.shen","cwd":"override","expect":"output","golden":"second"}]}
JSON
cat >tests/a.json <<'JSON'
{"cases":[{"name":"default","mode":"script","program":"probe.shen","expect":"output","golden":"first"}]}
JSON
"$runner" --suite "$PWD/suite.json" --verdicts >result
printf 'PASS default\nPASS override\nExecuted 2 cases on two ports\n' >expected
diff -u expected result
for invalid in '{"cases":[],"cases_dir":"tests"}' '{"cases_dir":"missing"}' '{'; do
  echo "$invalid" >broken.json
  if "$runner" --suite broken.json >bad 2>&1; then exit 1; fi
done
