# Native Shen matrix runner

This Go-free build targets the built-in 43.7 matrix and project suites on
Shen/JIT and the pyrex41 Shen/Scheme fork. Use the dynamic Shen/JIT
0.16 release with its lib directory, a C compiler, the Scheme checkout
pinned by adapters.json and shen-compose 0.4.0 for the closed build and fault check.

```sh
export BIFROST_SHEN_JIT=/absolute/path/to/shen-jit
export BIFROST_SHEN_SCHEME=/absolute/path/to/shen-scheme
image/build.sh /tmp/bifrost-app
/tmp/bifrost-app/bifrost
/tmp/bifrost-app/bifrost --impls shen-jit,shen-scheme --only int-mul,recursion-fib-file
/tmp/bifrost-app/bifrost --suite examples/tiny-suite/bifrost.suite.json
/tmp/bifrost-app/bifrost --list --heavy
/tmp/bifrost-app/bifrost --verdicts
image/verify.sh
```

Keep the directory together. The shell entry point locates the trusted
installation and creates a private working directory for program files.
The Shen/JIT process module uses its upstream C adapter for subprocess
handles, pipes and signals. The Shen program supplies argv, deadlines,
output limits, normalization, judgment and reporting. The build reads
cases and adapters once, freezing their parsed JSON in the executable.
The default comparison uses JIT and Scheme. Select other external
subjects with --impls. The installed controller runs without Go or
shen-compose. Individual workloads can require their own tools.

The ordered expected.txt fixture records the final verdicts of the
original cc1a376 runner on JIT 0.16 and Scheme 9aa804e. It includes the
72 cases executed on both ports, excluding ten other-kernel rows and
two heavy parity cases. The verifier requires the exact sequence, rejects
a repeated host and a missing selector, and checks the wrong Fibonacci
result produced by the fault layer. The full Go CLI remains the default
for other hosts and other commands. The --json
option writes a compact JSON object before the matrix. Verification
uses jq to check the per-port observations and participation counts.
The default text report matches the original matrix in matrix.txt,
including ten rows marked ---- for other kernels. Its historical summary
counts those rows as passes. Use --verdicts for the executed cases only.
The image requires at least two participating ports. Supplying case names as positional arguments
also selects the compact verdict format.

The launcher passes the caller directory separately so relative suite paths
work while the process and filesystem adapters load from the installation.
The upstream Shen/JIT filesystem module provides sorted directory entries.
Inline cases take precedence over cases_dir, including an empty array.
The runner resolves root, programs_dir and default_cwd from the manifest
directory and per-case cwd from root. The verifier compares tiny-suite
against original stdout in tiny.txt and requires a missing marker to fail
even when both hosts agree. The native image targets POSIX paths.

For these ports, the image reads the suite's adapters file first,
then BIFROST_ADAPTERS, then the caller's adapters.json, falling back
to the embedded registry. A named suite registry must exist. Launcher
environment paths resolve from the caller, default_paths from the registry
directory. Use trusted projects and registries since they select executable
programs. Matrix and foreground commands share launcher expansion, including the
Node prefix for ShenScript. Listing shows missing binaries. Each selected
port must pass a kernel and identity probe before any case runs.
Shen/Joy supports the bounded benchmark and cannot be selected as a
general-purpose Shen evaluator. A null version command uses the adapter's
eval template and (version). Each ordinary child has a 60 second deadline.
A parity export has 300 seconds. Julia gets 600 seconds and sets
YGGDRASIL_LONG_HOST=1 for the worker because compilation exceeded the
standard deadline on macOS arm64. Use the process-enabled Yggdrasil image
or the default CLI for external exports. Lua uses a positional driver.

## Yggdrasil parity

```sh
export BIFROST_YGGDRASIL_DIR="$PWD/../yggdrasil"
export BIFROST_YGGDRASIL_BIN=/absolute/path/to/yggdrasil
/tmp/bifrost-app/bifrost --heavy --only yggdrasil-shake-parity
image/verify-parity.sh
```

The image runs each host twice into fresh directories. It requires
nonempty kernel, text and S-expression manifests, and every user file
declared in the manifest. Same-host repeats must match exactly. Only
cross-host user code may differ in bound names. The image and the default
binary share the Shen parser and scope comparison. Missing coverage is
fatal. The verification script builds both images from source, checks
the host invocation log, and uses the fault layer to change only JIT's
user KLambda. It verifies that both manifests and kernel remain identical
before substituting the faulty code. The separate joint test executes
artifacts in an independent runtime.

## Three-host runs

Set BIFROST_SHEN_WASM to the pinned shen-wasm-cli.mjs executable and put
its node_modules/.bin on PATH for tsx. Select the three hosts explicitly
with `--impls shen-scheme,shen-jit,shen-wasm`. The default remains the
Scheme and JIT pair. In three-host mode the Wasm namespace capability
skip leaves two observations. With only JIT and Wasm selected that case
fails for insufficient participation.

The three.txt fixture records the default CLI's three-port matrix at
0d331d9. With Wasm configured, verify-parity.sh compares that text,
requires 215 participating cells, and verifies the three-host repeated
shake. Wasm script output must end with the adapter completion marker.

## Running a single implementation

The standalone image also supports the following commands.

```sh
/tmp/bifrost-app/bifrost impls --versions
/tmp/bifrost-app/bifrost eval --impl shen-jit -e '(+ 2 3)'
/tmp/bifrost-app/bifrost run programs/fib.shen --impl shen-scheme
/tmp/bifrost-app/bifrost repl --impl shen-jit
/tmp/bifrost-app/bifrost use --project shen-jit
```

The last command writes .bifrost-impl in the caller directory. Without
--project the pin uses XDG_CONFIG_HOME/bifrost/impl or ~/.config/bifrost/impl.
An explicit --impl takes priority over the project and global pins.
The command router, active port selection, normalization and impls table
are shared with the default executable. REPL launches inherit terminal
streams. Eval and run capture stdout and stderr separately and append
stderr to stdout. --raw disables normalization. The image reads POSIX
templates and applies the platform and SHEN_KERNEL overrides before
discovery. The live three-port verification uses kernel 43.7.

## Skills

```sh
/tmp/bifrost-app/bifrost skills list
/tmp/bifrost-app/bifrost skills check --impl shen-jit
/tmp/bifrost-app/bifrost skills check --impl shen-scheme --dir ./skills
/tmp/bifrost-app/bifrost skills install --target all --project . --dry-run
/tmp/bifrost-app/bifrost skills install --target raw --dir ./docs shen-types
```

The bundle includes the skills directory. Markdown fence parsing, block
accumulation, driver expressions, typecheck verdicts and destination
selection are shared with the default CLI. Checking executes the selected
examples on a real host. Only check trusted sources. A failed process
cannot pass by printing a success marker.

The POSIX installer stages regular files in the destination parent,
limits each file to 16 MiB and skips symlinks. Existing destinations
require --force. Replacement moves the old directory aside until the
staged tree has been placed. A dry run creates no directories.
The list and per-block fixtures record output from cc1a376. Tests compare
both live ports to the fixtures, including rejection and untyped blocks.

## Port tools

The POSIX image supports install, env and build. The two binaries share
port ordering, package manager arguments, Git checkout steps and recipe
expansion in shen/install.shen. The standalone installer probes the
selected kernel before reusing a launcher and after installing it. Use
trusted adapter registries since build steps run programs on your machine.
The env command invokes Nix with the selected port toolchains. Build
forwards the request to a Yggdrasil launcher that provides build or run.
The current shaker-only Yggdrasil release lacks those subcommands.

image/verify-tools.sh uses a private Git repository to exercise a fresh
clone, existing checkout, new tag, explicit commit, tool arguments with
spaces, and a nested kernel override. The Brew, npm, LuaRocks, Nix and
build delegation checks record argv in local stand-ins. They do not
establish that a third-party package installs successfully.

## Benchmark

Run `bifrost bench shen-joy-vs-shen-go --samples 2 --iterations 20 --benchtime 50ms`
for a quick execution check. Set BIFROST_SHEN_JOY to the Joy executable
and BIFROST_SHEN_GO_DIR to a Shen/Go checkout. The image includes
sum-mid.sjk. This workload needs the external Go toolchain to measure
Shen/Go. The image itself runs without Go. Add --json for machine-readable
samples or --output PATH to save a copy of stdout. JSON whitespace differs
between the two CLIs. Each child has a 180 second limit in the POSIX image.

## Offline parity from two extracted bundles

Use the POSIX Yggdrasil bundle containing tests/fib.shen. From any directory
set BIFROST_SHEN_JIT and BIFROST_SHEN_SCHEME to the external launchers
under comparison, then run

```sh
export BIFROST_YGGDRASIL_DIR=/absolute/path/to/extracted/yggdrasil-bundle
/absolute/path/to/bifrost-bundle/bifrost --qualify --heavy \
  --impls shen-jit,shen-scheme --only yggdrasil-shake-parity
```

Unset BIFROST_YGGDRASIL_BIN and YGGDRASIL_BIN if they point elsewhere.
The directory supplies both the launcher and the fixture. This command
requires neither repository, Go nor shen-compose.

### Closed and open builds

The default build applies `compose/closed.shen` before invoking Shen/JIT in closed mode. The builder follows calls
from `bf.image-main` and retains the foreign procedures declared by the
pinned filesystem and process libraries. The program passes user expressions
to the selected host. Benchmark number tokens pass through JSON validation
and the unprocessed reader so they need no macro expansion or evaluator.

Use `image/build.sh /tmp/bifrost-open --open` for the reference profile.
`image/verify.sh` builds both profiles, compares the two-port verdicts and
checks that the closed executable is smaller. Only the closed version goes
in the POSIX archive. Both profiles need the adapter libraries beside the
image. The Go distribution uses a separate embedded runtime.
