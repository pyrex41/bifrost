# Opting into kernel composition

A port opts in by committing a file named `bifrost-port.json` to its root.
No Bifrost registry entry or Bifrost runtime dependency is needed. Use the
standard Bifrost CLI (the standalone Shen image does not implement these
commands), shen-compose 0.4.0 on PATH or via COMPOSE, and trusted, already
verified ShenOSKernel source trees containing VERSION. Keep existing archive
pins and checksum verification in your build.

## Contract v1

For example, a port that shares a reader layer and adds its own changes can use

```json
{
  "schema": 1,
  "name": "my-port",
  "groups": [
    {
      "source": "sources",
      "files": ["reader.shen"],
      "layers": ["shared:reader", "port/reader"],
      "only_changed": true,
      "reindent": false
    }
  ]
}
```

Each group selects a directory relative to the kernel root and an ordered
list of input basenames. Layers are directories containing shen-compose
manifests. Paths are relative to the port, except that `shared:reader`
resolves to `--shared DIR` plus `reader`. Pin that shared checkout alongside
the compiler. Layers apply in the order declared. Both optional switches
default to false. Use only_changed for override fragments, or leave it off
for full sources. Output is flat under OUT/NAME, so file names must be
unique across groups. Consume files in manifest order when order matters.

## Upgrading

```sh
set -e
bifrost kernel review --previous kernels/43.7 --kernel kernels/43.9 --shared common ports/my-port
bifrost kernel compose --kernel kernels/43.9 --shared common --out candidate ports/my-port
bifrost kernel check --kernel kernels/43.9 --shared common --out candidate ports/my-port
```

Pass multiple port directories after the flags to process them together.
Review runs --review-against and returns nonzero for affected definitions
or failed edits. Review diagnostics before accepting an upstream change.
Compose stages each port separately and requires a fresh destination.
Check recomposes in temporary storage and compares inventory and bytes.
Failures in one port do not prevent checking the others. Any failure makes
the command exit nonzero. Existing port sources are never patched.

The port compiles the resulting Shen or translates it to KLambda with its
own bootstrap. Run the resulting executable's version probe and Bifrost
matrix before updating supported kernel versions. A clean review does
not certify behavior, native primitives, or a new kernel release.

## Running an upgrade probe

A port can use insert-after to anchor checks to upstream definitions and
only_changed to emit one runnable Shen file. Review will flag edits to the
anchors. For these profiles, check can also run the recomposed file after
verifying its bytes. For example, from the Shen/Go checkout use

```sh
bifrost kernel check --kernel "$CANDIDATE" --out "$out" --runner ./shen --runner-arg script .
```

Bifrost invokes the supplied executable directly, appending the generated
file path after any repeated --runner-arg values. Use a trusted runner
and trusted layers. The process must exit successfully and print an exact
line `BIFROST-PASS NAME VERSION` on stdout. Use the profile name and the
running kernel's (version) in the probe. Bifrost compares that value to
the candidate VERSION. A reference interpreter can test several profiles
in one invocation. That result applies only to the interpreter used.
The runner does not install a kernel or change build defaults.

## Existing ports

For shen-wasm, from its checkout after the normal bootstrap and compose:fetch

```sh
out=$(mktemp -d)
bifrost kernel compose --kernel vendor/shen-43.9 --out "$out" .
BIFROST_COMPOSED="$out/shen-wasm" npm run test:evaluator-compose
```

Use compose:evaluator in place of test:evaluator-compose to regenerate
the checked-in bootstrap inputs. The ordinary Wasm path reads the same
manifest and works without Bifrost.

For Shen/JIT v0.20, copy the [example manifest](../examples/port-compose/shen-jit/bifrost-port.json)
to a scratch checkout of the port. It describes the launcher followed by
the thirteen kernel inputs in Makefile order. This example exercises source
generation only. Shen/JIT's own build still drives compilation.

## Automated kernel upgrades

Use the standard Go CLI from this checkout and shen-compose 0.4.0.
Start with a trusted release SHA-256 and a new output directory outside
the repositories. The CLI fetches the versioned ShenOSKernel archive from
Shen-Language/shen-sources. Supply `--archive FILE.tar.gz` for offline use.
Both modes verify the digest, archive entries and extracted VERSION.

To review all profiles directly under a parent directory with the same baseline

```sh
bifrost kernel upgrade 43.9 --sha256 "$SHA256" --out review-439 \
  --previous kernels/43.7 --root ports --all
```

This runs review, composition and byte comparison. Group ports with different
baselines separately or omit --previous to use each upgrade profile's previous
directory. Ports missing a baseline or build integration report a blocked
step when it is needed. Other ports continue. Any blocked port makes the
overall command fail.

### Native build opt-in

A port can add a separate `bifrost-upgrade.json` beside its composition
profile. For example, the Shen/Go adapter uses

```json
{
  "rolling": true,
  "restage": true,
  "baseline": "43.7",
  "digest": "55911dd95b719aa0eaeff8fbd926fcbbb9cfafab04dc01f6e283750b9461e487",
  "stage": ["python3", "scripts/stage-kernel.py"],
  "build": ["make", "upgrade-build"],
  "certify": ["make", "test-all"],
  "probe": ["./shen", "script"],
  "paths": ["kernel", "kl", "cmd/shen", "bifrost-upgrade.json"]
}
```

Use --execute only on trusted repositories. It runs programs from the
checked-out port with your environment and permissions. A fresh local Git
clone isolates changes but does not sandbox commands. Start with clean,
committed inputs. Each clone lives under OUT/ports. The commands run there
as argument arrays with SHEN_KERNEL (version), BIFROST_KERNEL (verified
tree), BIFROST_SHA256 and BIFROST_COMPOSED (the port's output directory).
Treat shared inputs as read-only. Keep changes unstaged and declare the
paths to include. Ignore temporary build artifacts in the port.

After certification, Bifrost checks the composition again and passes the
single generated .shen file to the probe. The exact success line must include
the profile name and requested version. Bifrost stages the changes and
rejects unexpected paths. Inspect them with git diff --cached.

For Shen/Go, set the two expected assertion totals after reviewing the release.
These example values apply only to 43.9.

```sh
export SHEN_SUITE_COUNTS="159 244"
bifrost kernel upgrade 43.9 --sha256 "$SHA256" --execute \
  --out candidate-439 ports/shen-go
git -C candidate-439/ports/shen-go diff --cached --stat
```

### Rolling review baselines

Set `rolling` to true, pin `baseline` and `digest`, and include
`bifrost-upgrade.json` in `paths`. Keep the runtime default in the port.
Bifrost leaves the old review pin available throughout staging and testing.
After the runtime probe passes, it advances the pin in the candidate clone.
The next upgrade uses that pin once you merge the change. A change to the
pin alone fails. An older release or a different digest for the same version
also fails. Use a separate checkout for historical builds.

An exact repeat skips insertion and runs the build, certification and
probe again. Set `restage` to true if your stage command must verify
installed files or reconstruct temporary inputs. It must handle the exact
pin without duplicating registrations. Bifrost reports CURRENT only with
a clean diff. Adapter commands must leave the managed manifest untouched.

### Adapter conformance

From the Bifrost repository, save a trusted release list as releases.json.
This example exercises Go. Supply each port's own prerequisites and use
independently reviewed totals for each release.

```json
[
  {
    "version": "43.9",
    "sha256": "c1f15da146c3b32e901925eacfba957dc7a2ba9908e1a4cc258a4d9e7374f63d",
    "env": {"SHEN_SUITE_COUNTS": "159 244"}
  }
]
```

```sh
go build -o ./bifrost .
python3 scripts/check-upgrade.py --bifrost ./bifrost ../shen-go releases.json "$(mktemp -d)/checks"
```

Append releases in order to check successive upgrades. Optional `archive`
and `previous` entries supply local inputs. The script compares the staged
Git trees and composed bytes from two independent runs, commits one candidate
locally, then verifies a clean installed-release rerun. Each subsequent
release starts from that local commit. It never requests publication.
The output directory retains all clones for inspection.

### Opening pull requests

To run the gates and publish passing ports, repeat with --execute --pr
and a fresh output directory. A mixed run can open PRs for passing ports
even when others fail. Git uses the operator's configured identity and
push credentials. The gh CLI resolves the default branch and creates the
PR with its own current authentication. Verify the intended account with
`gh auth status`. No credentials go in the manifests.

The checkout must match the current GitHub default branch. This implementation
requires direct push access to a github.com origin using HTTPS or git@github.com
SSH syntax. It pushes bifrost/kernel-VERSION without force. There is no
automatic fork, merge, tag or release. If PR creation fails after the push,
the branch remains available for recovery. Inspect the retained candidate clone
and retry with a new output directory. Bifrost reuses the branch only when
its sole parent and entire tree match the new run. It returns an existing
open PR for that commit or retries PR creation. A change in branch contents
or base requires manual review.

### Ports with partial source trees

Ports that only vendor KLambda can replace `previous` with two fields.
`baseline` names a release such as `43.7` and `digest` gives its trusted
lowercase archive SHA-256. Bifrost verifies and shares one baseline per
version and digest within a run. The operator's --previous takes precedence.
For a disconnected run supply both --archive and --previous. The
BIFROST_ARCHIVE environment variable points to the verified candidate
tarball under OUT. Use it when a native build expects an archive.

A profile producing multiple files must specify `probe_file`, a single
generated .shen basename passed to the probe command. Wasm uses this
to verify the actual evaluator input before running the rebuilt runtime.
For an exact baseline version and digest, a clean diff after all checks
reports CURRENT and skips publication.

Set `host_only` to true for a partial implementation whose probe runs
on a reference interpreter. Bifrost labels these checks and their PRs
as host-only. They provide no evidence of native kernel execution.
Joy and Inets use this mode. Set SHEN_REFERENCE to an absolute path to
a compatible CLI built on the candidate. Each port documents any
additional inputs, including the commit, suite totals and toolchain.
