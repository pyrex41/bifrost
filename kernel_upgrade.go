package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type upgradeConfig struct {
	Rolling                             bool `json:"rolling"`
	Restage                             bool `json:"restage"`
	HostOnly                            bool `json:"host_only"`
	Baseline, Digest                    string
	ProbeFile                           string `json:"probe_file"`
	Previous                            string
	Stage, Build, Certify, Probe, Paths []string
}
type upgradeOptions struct {
	version, sha, archive, root, out, shared, previous, tool, kernel string
	all, execute, pr                                                 bool
}

var releaseDigest = regexp.MustCompile("^[a-f0-9]{64}$")
var kernelNumber = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Components are canonical unsigned decimal strings, possibly larger than int.
func olderKernel(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i, n := range x {
		if len(n) != len(y[i]) {
			return len(n) < len(y[i])
		}
		if n != y[i] {
			return n < y[i]
		}
	}
	return false
}

func kernelUpgrade(args []string) int {
	var o upgradeOptions
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	fs.StringVar(&o.sha, "sha256", "", "trusted ShenOSKernel archive SHA-256 (required)")
	fs.StringVar(&o.archive, "archive", "", "use a local tar.gz instead of downloading")
	fs.StringVar(&o.out, "out", "", "new directory for workspaces and outputs (required)")
	fs.StringVar(&o.shared, "shared", "", "shared layers")
	fs.StringVar(&o.previous, "previous", "", "baseline override for single baseline runs")
	fs.BoolVar(&o.all, "all", false, "discover profiles in immediate children of --root")
	fs.StringVar(&o.root, "root", ".", "trusted port parent")
	fs.BoolVar(&o.execute, "execute", false, "run trusted port upgrade commands in isolated clones")
	fs.BoolVar(&o.pr, "pr", false, "push passing changes and open pull requests (requires --execute)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: bifrost kernel upgrade VERSION --sha256 HEX --out NEW [--all | PORT...]")
		fs.PrintDefaults()
	}
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		fs.Usage()
		return 0
	}
	if len(args) == 0 || !kernelNumber.MatchString(args[0]) {
		fs.Usage()
		return 2
	}
	o.version = args[0]
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if o.out == "" || o.all == (fs.NArg() != 0) || o.pr && !o.execute {
		fs.Usage()
		return 2
	}
	if err := o.run(fs.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func (o *upgradeOptions) run(ports []string) error {
	if o.all {
		dirs, err := os.ReadDir(o.root)
		if err != nil {
			return err
		}
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			root := filepath.Join(o.root, d.Name())
			if _, e := os.Stat(filepath.Join(root, "bifrost-port.json")); e == nil {
				ports = append(ports, root)
			} else if !os.IsNotExist(e) {
				return e
			}
		}
	}
	if len(ports) == 0 {
		return errors.New("no port profiles found")
	}
	var err error
	o.out, err = filepath.Abs(o.out)
	if err != nil {
		return err
	}
	o.tool = os.Getenv("COMPOSE")
	if o.tool == "" {
		o.tool = "shen-compose"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	if v, e := exec.CommandContext(ctx, o.tool, "--version").Output(); e != nil || strings.TrimSpace(string(v)) != "shen-compose 0.4.0" {
		return errors.New("require shen-compose 0.4.0")
	}
	o.sha = strings.ToLower(o.sha)
	if err = os.Mkdir(o.out, 0755); err != nil {
		return err
	}
	o.kernel, err = acquireKernel(ctx, o.version, o.sha, o.archive, o.out)
	if err != nil {
		return err
	}
	var failures []error
	seen := map[string]bool{}
	for _, port := range ports {
		name := filepath.Base(port)
		if name == "." || name == ".." {
			abs, e := filepath.Abs(port)
			if e != nil {
				return e
			}
			name = filepath.Base(abs)
		}
		if !portName(name) || seen[name] {
			return fmt.Errorf("invalid or duplicate checkout %q", name)
		}
		seen[name] = true
		sub, stop := context.WithTimeout(ctx, 45*time.Minute)
		e := o.port(sub, port, filepath.Join(o.out, "ports", name))
		stop()
		if e != nil {
			failures = append(failures, fmt.Errorf("%s: %w", port, e))
			fmt.Println(port, "BLOCKED", e)
		}
	}
	return errors.Join(failures...)
}

func commandOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	return strings.TrimSpace(string(data)), err
}

func (o upgradeOptions) port(ctx context.Context, root, work string) error {
	var cfg upgradeConfig
	var p portProfile
	dir := root
	if o.execute {
		if top, err := commandOutput(ctx, root, "git", "rev-parse", "--show-prefix"); err != nil || top != "" {
			return errors.New("expected port Git root")
		}
		if state, err := commandOutput(ctx, root, "git", "status", "--porcelain"); err != nil || state != "" {
			return errors.New("require clean committed port sources")
		}
		if _, err := commandOutput(ctx, "", "git", "clone", "--quiet", "--no-hardlinks", "--", root, work); err != nil {
			return err
		}
		dir = work
	}
	data, err := os.ReadFile(filepath.Join(dir, "bifrost-port.json"))
	if err != nil {
		return err
	}
	if err = json.Unmarshal(data, &p); err != nil {
		return err
	}
	data, err = os.ReadFile(filepath.Join(dir, "bifrost-upgrade.json"))
	enabled := err == nil
	if enabled {
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&cfg); err != nil {
			return err
		}
		if !json.Valid(data) {
			return errors.New("invalid upgrade manifest")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if cfg.Rolling {
		if !kernelNumber.MatchString(cfg.Baseline) || !releaseDigest.MatchString(cfg.Digest) || cfg.Previous != "" || !slices.Contains(cfg.Paths, "bifrost-upgrade.json") {
			return errors.New("rolling profiles need a pinned baseline and bifrost-upgrade.json in paths")
		}
		if cfg.Baseline == o.version && cfg.Digest != o.sha {
			return errors.New("release digest conflicts with reviewed version")
		}
		if olderKernel(o.version, cfg.Baseline) {
			return errors.New("cannot roll review baseline backwards")
		}
	}
	old := o.previous
	if old == "" && filepath.IsLocal(cfg.Previous) {
		old = filepath.Join(dir, cfg.Previous)
	}
	current := cfg.Baseline == o.version && cfg.Digest == o.sha
	if old == "" && current {
		old = o.kernel
	}
	if old == "" && cfg.Baseline != "" {
		if !kernelNumber.MatchString(cfg.Baseline) || !releaseDigest.MatchString(cfg.Digest) {
			return errors.New("invalid pinned baseline")
		}
		cache := filepath.Join(o.out, "baselines", cfg.Baseline+"-"+cfg.Digest)
		old = filepath.Join(cache, "kernel")
		if _, e := os.Stat(old); os.IsNotExist(e) {
			if e = os.MkdirAll(cache, 0755); e != nil {
				return e
			}
			if _, e = acquireKernel(ctx, cfg.Baseline, cfg.Digest, "", cache); e != nil {
				return fmt.Errorf("baseline: %w", e)
			}
		}
	}
	out := filepath.Join(o.out, "composed")
	compose := func(mode string) error {
		return composePort(ctx, mode, o.tool, dir, o.kernel, old, out, o.shared, map[string]bool{}, probeRunner{})
	}
	if old != "" {
		if _, err = os.Stat(filepath.Join(old, "VERSION")); err != nil {
			return err
		}
		if err = compose("review"); err != nil {
			return err
		}
	}
	if err = compose("compose"); err != nil {
		return err
	}
	if err = compose("check"); err != nil {
		return err
	}
	if old == "" {
		return errors.New("composed only, need previous kernel for review")
	}
	if !o.execute {
		fmt.Println(root, "REVIEWED (build skipped)")
		return nil
	}
	if !enabled {
		return errors.New("reviewed only, missing bifrost-upgrade.json")
	}
	if len(cfg.Probe) == 0 || len(cfg.Paths) == 0 || len(cfg.Stage) == 0 || len(cfg.Build) == 0 || len(cfg.Certify) == 0 {
		return errors.New("incomplete upgrade commands")
	}
	for _, path := range cfg.Paths {
		if !filepath.IsLocal(path) || filepath.Clean(path) == "." {
			return errors.New("invalid upgrade path")
		}
	}
	composed := filepath.Join(out, p.Name)
	entries, err := os.ReadDir(composed)
	if err != nil {
		return err
	}
	probeFile := cfg.ProbeFile
	if probeFile == "" && len(entries) == 1 {
		probeFile = entries[0].Name()
	}
	if !portName(probeFile) || filepath.Ext(probeFile) != ".shen" {
		return errors.New("expected one runnable probe")
	}
	if _, err = os.Stat(filepath.Join(composed, probeFile)); err != nil {
		return err
	}
	env := []string{"BIFROST_ARCHIVE=" + filepath.Join(o.out, "release.tar.gz"), "SHEN_KERNEL=" + o.version, "BIFROST_KERNEL=" + o.kernel, "BIFROST_SHA256=" + o.sha, "BIFROST_COMPOSED=" + composed}
	run := func(args []string, probe bool) error {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = work
		cmd.Env = append(cmd.Environ(), env...)
		cmd.Stderr = os.Stderr
		if probe {
			return checkProbe(cmd, "BIFROST-PASS "+p.Name+" "+o.version)
		}
		cmd.Stdout = os.Stdout
		return cmd.Run()
	}
	for _, step := range []struct {
		name string
		args []string
	}{{"stage", cfg.Stage}, {"build", cfg.Build}, {"certify", cfg.Certify}} {
		if cfg.Rolling && current && step.name == "stage" && !cfg.Restage {
			continue
		}
		fmt.Println(root, step.name)
		if err = run(step.args, false); err != nil {
			return fmt.Errorf("%s failed: %w", step.name, err)
		}
	}
	if err = compose("check"); err != nil {
		return err
	}
	if err = run(append(cfg.Probe, filepath.Join(composed, probeFile)), true); err != nil {
		return err
	}
	if cfg.Rolling {
		if err := o.reviewPin(work, data, current); err != nil {
			return err
		}
	}
	if _, err = commandOutput(ctx, work, "git", "diff", "--cached", "--quiet"); err != nil {
		return errors.New("port commands must leave changes unstaged")
	}
	if _, err = commandOutput(ctx, work, append([]string{"git", "--literal-pathspecs", "add", "--"}, cfg.Paths...)...); err != nil {
		return err
	}
	files, err := commandOutput(ctx, work, "git", "diff", "--cached", "--name-only")
	if err != nil {
		return err
	}

	if dirty, e := commandOutput(ctx, work, "git", "status", "--porcelain", "--untracked-files=all"); e != nil || strings.Contains("\n"+dirty, "\n?? ") {
		return errors.New("unexpected untracked outputs")
	}
	if _, err = commandOutput(ctx, work, "git", "diff", "--exit-code", "--quiet"); err != nil {
		return errors.New("unstaged tracked changes")
	}
	if cfg.Rolling && files == "bifrost-upgrade.json" {
		return errors.New("only the review pin changed")
	}
	if cfg.Rolling && current && files != "" {
		return errors.New("reviewed release produced unexpected changes")
	}
	if files == "" {
		if !current {
			return errors.New("no upgrade changes staged")
		}
		if cfg.HostOnly {
			fmt.Println(root, "CURRENT (host checks only, native kernel unverified, no PR)", work)
		} else {
			fmt.Println(root, "CURRENT (checks passed, no PR)", work)
		}
		return nil
	}
	if cfg.HostOnly {
		fmt.Println(root, "HOST CHECKS ONLY (native kernel unverified)", work)
	} else {
		fmt.Println(root, "QUALIFIED", work)
	}
	if !o.pr {
		return nil
	}
	return o.publish(ctx, root, work, cfg.HostOnly)
}

// Only Bifrost owns the rolling pin. Leave the old value available to
// adapter commands until the candidate passes the final runtime probe.
func (o upgradeOptions) reviewPin(work string, original []byte, current bool) error {
	path := filepath.Join(work, "bifrost-upgrade.json")
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(original, got) {
		return errors.New("adapter changed managed upgrade manifest")
	}
	if current {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(original, &fields); err != nil {
		return err
	}
	fields["baseline"], _ = json.Marshal(o.version)
	fields["digest"], _ = json.Marshal(o.sha)
	pin, err := json.MarshalIndent(fields, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(pin, '\n'), 0644)
}

// Use the caller's Git transport for the branch and gh for the PR.
// Publish only a checkout based exactly on the remote default branch.
func (o upgradeOptions) publish(ctx context.Context, root, work string, hostOnly bool) error {
	remote, err := commandOutput(ctx, root, "git", "config", "--get", "remote.origin.url")
	if err != nil {
		return err
	}
	if pushURL, e := commandOutput(ctx, root, "git", "config", "--get-all", "remote.origin.pushurl"); e == nil && pushURL != remote {
		return errors.New("separate push URL not supported")
	}
	match := regexp.MustCompile(`^(?:https://github.com/|git@github.com:)([a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+)$`).FindStringSubmatch(remote)
	if match == nil {
		return errors.New("require a github.com origin without embedded credentials")
	}
	repo := strings.TrimSuffix(match[1], ".git")
	base, err := commandOutput(ctx, root, "gh", "repo", "view", repo, "--json", "defaultBranchRef", "--jq", ".defaultBranchRef.name")
	if err != nil || base == "" {
		return errors.New("cannot resolve GitHub default branch with local gh")
	}
	head, err := commandOutput(ctx, work, "git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	refs, err := commandOutput(ctx, root, "git", "ls-remote", "origin", "refs/heads/"+base)
	if err != nil || !strings.HasPrefix(refs, head+"\t") {
		return errors.New("checkout must match current origin default branch")
	}
	branch := "bifrost/kernel-" + o.version
	title := "Add ShenOSKernel " + o.version
	if hostOnly {
		title = "Check host compatibility with ShenOSKernel " + o.version
	}
	ref := "refs/heads/" + branch
	existing, err := commandOutput(ctx, root, "git", "ls-remote", "origin", ref)
	if err != nil {
		return err
	}
	if existing == "" {
		if _, err = commandOutput(ctx, work, "git", "commit", "-m", title); err != nil {
			return err
		}
		if _, err = commandOutput(ctx, work, "git", "push", remote, "HEAD:"+ref); err != nil {
			return err
		}
	} else {
		// Retry after a successful push. Compare content and ancestry, since
		// recreating a commit at a different time changes its object ID.
		if _, err = commandOutput(ctx, work, "git", "fetch", "--no-tags", remote, ref); err != nil {
			return err
		}
		tree, err := commandOutput(ctx, work, "git", "write-tree")
		if err != nil {
			return err
		}
		meta, err := commandOutput(ctx, work, "git", "show", "-s", "--format=%H %P %T", "FETCH_HEAD")
		if err != nil {
			return err
		}
		oid, _, _ := strings.Cut(existing, "\t")
		if meta != oid+" "+head+" "+tree {
			return fmt.Errorf("existing %s differs from candidate or base", branch)
		}
		found, e := commandOutput(ctx, root, "gh", "pr", "list", "--repo", repo, "--head", branch, "--base", base, "--state", "open", "--json", "headRefOid,url", "--jq", `.[] | select(.headRefOid == "`+oid+`") | .url`)
		if e != nil {
			return e
		}
		if found != "" {
			fmt.Println(found)
			return nil
		}
	}
	body := fmt.Sprintf("Bifrost reviewed and composed the kernel sources, ran the port build and certification commands, and verified the runtime probe for %s.\n\nArchive SHA-256: %s", o.version, o.sha)
	if hostOnly {
		body = "Host-side checks only. The probe used a reference interpreter. Native kernel support is unverified. Archive SHA-256 " + o.sha
	}
	url, err := commandOutput(ctx, root, "gh", "pr", "create", "--repo", repo, "--base", base, "--head", branch, "--title", title, "--body", body)
	if err != nil {
		return fmt.Errorf("pushed %s but gh pr create failed: %w", branch, err)
	}
	fmt.Println(url)
	return nil
}
