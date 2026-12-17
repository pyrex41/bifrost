package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func releaseFixture(t *testing.T, extra string) (string, string) {
	return versionFixture(t, "44.0", extra)
}

func versionFixture(t *testing.T, version, extra string) (string, string) {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"VERSION", extra} {
		if name == "" {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: "ShenOSKernel-" + version + "/" + name, Size: int64(len(version)), Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(version)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "release.tar.gz")
	if err := os.WriteFile(file, b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	return file, fmt.Sprintf("%x", sha256.Sum256(b.Bytes()))
}

func TestUpgradeArchive(t *testing.T) {
	for _, extra := range []string{"sources/sys.shen", "../escape", ".git/config", "VERSION"} {
		file, digest := releaseFixture(t, extra)
		_, err := acquireKernel(context.Background(), "44.0", digest, file, t.TempDir())
		if (err == nil) != (extra == "sources/sys.shen") {
			t.Fatalf("%s: %v", extra, err)
		}
		if _, err = acquireKernel(context.Background(), "44.0", strings.Repeat("0", 64), file, t.TempDir()); err == nil {
			t.Fatal("accepted wrong digest")
		}
	}
}

const composeFixture = `#!/bin/sh
if [ "$1" = --version ]; then echo 'shen-compose 0.4.0'; exit; fi
while [ "$#" -gt 0 ]; do
 case "$1" in
 --output) echo probe > "$2/sys.shen"; exit ;;
 --review-against) exit ;;
 esac
 shift
done
exit 1
`

// A real local Git remote and a recording gh stand-in. No GitHub requests.
func TestUpgradeFlow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("TRACE_PATH", filepath.Join(dir, "pr"))
	write := func(name, content string) {
		p := filepath.Join(dir, name)
		if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(content), 0755); e != nil {
			t.Fatal(e)
		}
	}
	write("gh", `#!/bin/sh
case "$1" in
 repo) echo main ;;
 pr) if [ "$2" = list ]; then
       if [ -s "$TRACE_PATH" ]; then echo existing-pr; fi
     else
       [ "$GH_FAIL" != 1 ] || exit 1
       echo "$@" >> "$TRACE_PATH"
     fi ;;
 *) exit 1 ;;
esac
`)
	write("compose", composeFixture)
	t.Setenv("COMPOSE", filepath.Join(dir, "compose"))
	write("port/bifrost-port.json", `{"schema":1,"name":"fixture","groups":[{"source":"sources","files":["sys.shen"],"layers":["layer"]}]}`)
	write("port/baseline/VERSION", "43.9")
	write("port/bifrost-upgrade.json", `{"previous":"baseline","stage":["sh","-c","cp $BIFROST_KERNEL/VERSION next"],"build":["test","-f","next"],"certify":["sh","-c","exit $RESULT"],"probe":["sh","-c","echo BIFROST-PASS fixture $ACTUAL"],"paths":["next"]}`)
	git := func(args ...string) string {
		out, e := commandOutput(context.Background(), dir, append([]string{"git"}, args...)...)
		if e != nil {
			t.Fatalf("%v: %v", args, e)
		}
		return out
	}
	git("config", "--global", "user.email", "fixture@example.invalid")
	git("config", "--global", "user.name", "Fixture")
	git("init", "-q", "-b", "main", "port")
	git("-C", "port", "add", ".")
	git("-C", "port", "commit", "-qm", "baseline")
	git("clone", "-q", "--bare", "port", "remote")
	remote := "https://github.com/fixture/example.git"
	git("config", "--global", "url."+filepath.Join(dir, "remote")+".insteadOf", remote)
	git("-C", "port", "remote", "add", "origin", remote)
	file, digest := releaseFixture(t, "sources/sys.shen")
	for i, tc := range []struct {
		result, actual   string
		publish, success bool
	}{
		{"1", "44.0", true, false}, {"0", "43.9", true, false}, {"0", "44.0", false, true}, {"0", "44.0", true, true},
	} {
		t.Setenv("RESULT", tc.result)
		t.Setenv("ACTUAL", tc.actual)
		args := []string{"44.0", "--all", "--root", dir, "--execute", "--archive", file, "--sha256", digest, "--out", filepath.Join(dir, fmt.Sprint(i))}
		if tc.publish {
			args = append(args, "--pr")
		}
		if (kernelUpgrade(args) == 0) != tc.success {
			t.Fatalf("case %d", i)
		}
		got, _ := os.ReadFile(filepath.Join(dir, "pr"))
		pushed := git("--git-dir=remote", "branch", "--list", "bifrost/kernel-44.0") != ""
		if pushed != (tc.publish && tc.success) || strings.Contains(string(got), "--repo fixture/example --base main --head bifrost/kernel-44.0") != pushed {
			t.Fatalf("case %d: %q pushed=%v", i, got, pushed)
		}
		if git("-C", "port", "status", "--porcelain") != "" {
			t.Fatal("modified input checkout")
		}
	}
	// Reuse a pushed branch after gh fails, then return the open PR.
	if err := os.Remove(filepath.Join(dir, "pr")); err != nil {
		t.Fatal(err)
	}
	for i, fail := range []string{"1", "0", "0"} {
		t.Setenv("GH_FAIL", fail)
		args := []string{"44.0", "--execute", "--pr", "--archive", file, "--sha256", digest, "--out", filepath.Join(dir, fmt.Sprintf("retry%d", i)), filepath.Join(dir, "port")}
		if (kernelUpgrade(args) != 0) != (fail == "1") {
			t.Fatalf("PR recovery %d", i)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "pr")); strings.Count(string(got), "pr create") != 1 {
		t.Fatal("expected one recovered PR")
	}
	// An unrelated commit on the branch must never be replaced or reused.
	ref := "refs/heads/bifrost/kernel-44.0"
	base := git("--git-dir=remote", "rev-parse", "main")
	git("--git-dir=remote", "update-ref", ref, base)
	if kernelUpgrade([]string{"44.0", "--execute", "--pr", "--archive", file, "--sha256", digest, "--out", filepath.Join(dir, "mismatch"), filepath.Join(dir, "port")}) == 0 || git("--git-dir=remote", "rev-parse", ref) != base {
		t.Fatal("accepted or replaced an unrelated branch")
	}
	// A repeat of an exact release still exercises the probe, without a push.
	write("port/bifrost-upgrade.json", fmt.Sprintf(`{"baseline":"44.0","digest":"%s","stage":["sh","-ec","test -s \"$BIFROST_ARCHIVE\""],"build":["true"],"certify":["true"],"probe_file":"sys.shen","probe":["sh","-c","echo BIFROST-PASS fixture $ACTUAL"],"paths":["bifrost-port.json"]}`, digest))
	git("-C", "port", "commit", "-qam", "current")
	args := []string{"44.0", "--execute", "--pr", "--archive", file, "--sha256", digest, "--out", filepath.Join(dir, "current"), filepath.Join(dir, "port")}
	if kernelUpgrade(args) != 0 {
		t.Fatal("current kernel should not attempt publication")
	}
	got, _ := os.ReadFile(filepath.Join(dir, "pr"))
	if strings.Count(string(got), "pr create") != 1 {
		t.Fatalf("unexpected extra PR: %q", got)
	}
}

type fixtureReleases map[string][]byte

func (f fixtureReleases) RoundTrip(req *http.Request) (*http.Response, error) {
	data, ok := f[req.URL.String()]
	if !ok || req.Method != "GET" {
		return nil, fmt.Errorf("unexpected download %s", req.URL)
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
}

func TestRollingUpgrades(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture")
	}
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(dir, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(repo string, args ...string) string {
		got, e := commandOutput(t.Context(), repo, append([]string{"git", "-c", "user.email=fixture@example.invalid", "-c", "user.name=Fixture"}, args...)...)
		if e != nil {
			t.Fatalf("%v: %v", args, e)
		}
		return got
	}
	repo := filepath.Join(dir, "fixture")
	git(dir, "init", "-q", "fixture")
	releases := fixtureReleases{}
	old := http.DefaultTransport
	http.DefaultTransport = releases
	t.Cleanup(func() { http.DefaultTransport = old })
	hashes := map[string]string{}
	for _, v := range []string{"43.7", "43.9", "44.0", "44.1"} {
		file, sha := versionFixture(t, v, "sources/sys.shen")
		data, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		releases["https://github.com/Shen-Language/shen-sources/releases/download/shen-"+v+"/ShenOSKernel-"+v+".tar.gz"] = data
		hashes[v] = sha
	}
	write := func(path, text string) {
		if e := os.WriteFile(path, []byte(text), 0755); e != nil {
			t.Fatal(e)
		}
	}
	tool := filepath.Join(dir, "compose")
	t.Setenv("COMPOSE", tool)
	write(tool, composeFixture)
	write(filepath.Join(repo, "bifrost-port.json"), `{"schema":1,"name":"fixture","groups":[{"source":"sources","files":["sys.shen"],"layers":["layer"]}]}`)
	write(filepath.Join(repo, "bifrost-upgrade.json"), fmt.Sprintf(`{
      "rolling":true,"baseline":"43.7","digest":"%s",
      "stage":["sh","-ec","mkdir -p kernels && test ! -e kernels/$SHEN_KERNEL && cp \"$BIFROST_KERNEL/VERSION\" kernels/$SHEN_KERNEL"],
      "build":["test","-s","bifrost-port.json"],
      "certify":["sh","-ec","cmp kernels/$SHEN_KERNEL \"$BIFROST_KERNEL/VERSION\"; if test -n \"$DRIFT\"; then echo drift > kernels/extra; fi"],
      "probe":["sh","-ec","test -s \"$0\" && echo BIFROST-PASS fixture $(cat kernels/$SHEN_KERNEL)"],
      "paths":["bifrost-upgrade.json","kernels"]
    }`, hashes["43.7"]))

	git(repo, "add", ".")
	git(repo, "commit", "-qm", "baseline")
	t.Setenv("DRIFT", "")
	for i, v := range []string{"43.9", "44.0", "44.0", "44.1"} {
		out := filepath.Join(dir, fmt.Sprint(i))
		if kernelUpgrade([]string{v, "--execute", "--out", out, "--sha256", hashes[v], repo}) != 0 {
			t.Fatal(v)
		}
		repo = filepath.Join(out, "ports", "fixture")
		var cfg upgradeConfig
		data, e := os.ReadFile(filepath.Join(repo, "bifrost-upgrade.json"))
		if e != nil || json.Unmarshal(data, &cfg) != nil || cfg.Baseline != v || cfg.Digest != hashes[v] {
			t.Fatalf("pin %s", v)
		}
		dirty := git(repo, "diff", "--cached", "--name-only") != ""
		if dirty != (i != 2) {
			t.Fatalf("unexpected staged tree at step %d", i)
		}
		if dirty {
			git(repo, "commit", "-qm", v)
		}
	}
	for _, v := range []string{"43.9", "44.0", "44.1"} {
		if git(repo, "show", "HEAD:kernels/"+v) != v {
			t.Fatal("lost release", v)
		}
	}
	modified, sha := versionFixture(t, "44.1", "sources/rebuilt.shen")
	if kernelUpgrade([]string{"44.1", "--execute", "--archive", modified, "--out", filepath.Join(dir, "repin"), "--sha256", sha, repo}) == 0 {
		t.Fatal("accepted a different archive under an existing version")
	}
	t.Setenv("DRIFT", "1")
	for _, v := range []string{"44.1", "43.9"} {
		if kernelUpgrade([]string{v, "--execute", "--out", filepath.Join(dir, "reject-"+v), "--sha256", hashes[v], repo}) == 0 {
			t.Fatal("accepted drift or downgrade", v)
		}
	}
}
