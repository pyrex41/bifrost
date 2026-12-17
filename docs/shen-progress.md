# Controller migration evidence

The build uses Go 1.27 and Shen/Go v1.9.0. Source installs embed a checked-in
Yggdrasil slice. End users do not need a bootstrap host or composer.
Controller regeneration starts from the Yggdrasil revision in
`shen/yggdrasil.rev`. With COMPOSE and YGGDRASIL_HOST set to absolute
paths for shen-compose 0.4.0 and Shen/JIT 0.16, run

```sh
seed=$(mktemp -d)/yggdrasil
shen/bootstrap.sh "$seed"
YGGDRASIL_BIN="$seed" shen/build.sh --check
```

The first command after setup fetches pinned sources. Keep the resulting
seed for offline regeneration. Use --write after changing controller
sources. A clean regeneration with Go blocked and no prior controller
KLambda produced identical files on macOS arm64. The separate
`shen/verify.sh` check uses Go to compare full and sliced builds.
The empty control.kl is the bootstrap loader after static loads are resolved.

Shen controls command selection, flag ordering, line filtering, verdicts,
adapter and installer decisions, statistics and lexical binding comparison.
Go still handles process execution, streams, filesystem access, JSON,
embedding, flag declarations, report formatting, suite orchestration and
parts of installation and validation. Further migration and platform
qualification remain open. The previous release source is cc1a376.

Local checks on 2026-12-15 included 700 judge comparisons and a paired
JIT 0.16 and Scheme 9aa804e matrix on macOS arm64. Both binaries reported
80 passes, two documented divergences and zero failures. Strict user KL
parity passed across those hosts. Upstream Scheme 0.55 differs from that
pinned fork and failed EOF and hush on both binaries. The injected Fibonacci
fault was detected with 10946 in place of 6765. CI and platform execution
must be verified separately.

Shen now selects heavy and named cases, chooses the executor, and computes
the pass count and ordered divergence and failure lists. An absent verdict
counts as a failure. The pinned two-host run still matches the baseline
report byte for byte. The full and sliced JIT matrix reports also matched,
with 337,753 and 20,351 bytes of kernel KLambda respectively.

## Three-host qualification on 2026-12-15

The local matrix used Shen/JIT 0.16, Scheme 9aa804e and Wasm d667435.
Of 82 cases, 68 passed on all three and three showed expected differences
in integer precision or file writes under hush. The namespace fixture
ran on two ports. Ten cases targeted other kernels and ran on none.
The conventional summary includes those ten in its 79 passes. Strict
artifact parity separately repeated each host and compared all three.

Wasm's stock CLI prints string delimiters and every loaded form's result.
Matrix eval removes the outer string quotes. Matrix scripts evaluate the
same read-file forms through shen.shen->kl and eval-kl, suppressing the
loader's value echoes while preserving program output. The final sentinel
is required. Interactive and raw commands still use the port CLI directly.
The GitHub parity job uses upstream Scheme 0.55 only for artifact comparison.

## Paired measurement at 0c2a67b and d58688b

Compared Bifrost cc1a376 and Yggdrasil f05ae38 with the revisions above
on macOS arm64 with Go 1.27.3. Use qualification/build-pair.sh and
qualification/run.py with --repeat 8 and Shen/JIT 0.16 (43.7).
Each build was repeated from separate archives with CGO disabled, stripped
symbols, trimmed paths and VCS stamping disabled. Each pair reproduced
byte for byte. These are fresh processes on a warm machine, including
timing wrapper overhead. Values are medians. RSS is the process peak
reported by time, not summed memory across a process tree.

| Command | Old ms | New ms | Old KiB | New KiB |
|---|---:|---:|---:|---:|
| Bifrost matrix |624.06|632.73|11104|13976|
| Bifrost list |9.41|12.17|6520|10024|
| No ports |9.62|11.16|6512|9928|
| Bad suite |9.21|11.10|5688|9280|
| Yggdrasil check with JIT |36.01|37.25|33552|34400|
| No arguments |9.20|9.35|4864|6104|
| Bad command |9.08|9.73|4904|6096|
| Missing host |10.52|11.83|6560|7616|

All eight comparisons passed across eight repetitions. Both emitted
Fibonacci programs ran and returned 55. Matrix throughput moved from
115.45 to 113.80 executed cases/s (72 executed per run). These samples
do not establish statistical significance or built-in host performance.

| Footprint | Bifrost old → new | Yggdrasil old → new |
|---|---:|---:|
| Executable bytes |3559682 → 4588898|3515778 → 4594898|
| Root Go lines excluding tests |3522 → 3740|1106 → 1173|
| Handwritten application Shen lines |0 → 224|3610 → 3660|

Counts exclude test programs and generated KLambda. Both embed Shen/Go
v1.9.0. This intermediate migration increased native code and binary size.
Bifrost pays a visible cost even on short commands that initialize the VM.
The matrix comparison alone would miss it. Yggdrasil retains its full
kernel for dynamic evaluation. Further reductions remain open.

## Removing duplicate kernel initialization

The controller uses a small set of list operations supplied by Shen/Go's
`InstallKernelFast`. The release embeds only application KLambda. It no
longer loads a kernel and replaces these definitions immediately afterward.
The runtime still contains native list operations. It is not a zero-cost
or pure Shen runtime. The skill expression builder joins strings with
`cn`, avoiding the kernel's `@s` dependency.

`shen/verify.sh` builds the release and two reference executables. With
`-tags referencekernel` the controller instead runs the actual kernel
initialization and leaves the original Shen list functions in place.
Both the 20,435-byte slice and the 337,753-byte full kernel produced
identical JIT matrix reports to the release. The stripped arm64 macOS
release measured 4,572,098 bytes versus 4,505,250 for the slice with
Shen list functions. In two alternating local process-launch trials,
the reference took 8.8 and 13.7 ms median for `-list`, versus 5.8 and
9.4 ms with the existing native functions. The first trial used 40
iterations and the second 20. These figures include launch overhead
and varied substantially with host load. There is no demonstrated
startup gain over the earlier release that used both implementations.

## Go-free two-port run on arm64 macOS

See [the native image](../image/README.md) for the build and scope.
On 2026-12-15 I rotated three commands through three starting positions
on the same machine. Each run launched JIT 0.16 and Scheme 9aa804e and
had to match all 72 ordered verdicts from the original implementation,
including the two known divergences. Times include child launches and
the wrapper. Each command started in a fresh process on a warm system.

| Bifrost revision and build | Seconds per run | Median seconds |
|---|---|---:|
| cc1a376 original |5.731, 6.500, 6.802|6.500|
| 4b387a2 Go launcher with Shen policy |6.141, 6.848, 6.783|6.783|
| c3e3bf3 Shen/JIT image |7.423, 6.700, 6.834|6.834|

The image executable was 3,992,480 bytes plus a 53,360-byte upstream
process adapter, fixtures and a shell launcher. The image performs two
extra identity checks and reports only executed cases. The small sample
does not isolate process overhead or establish a throughput difference.
This run predates the shared hush verdict and cleanup fix.

## Shared report rendering

The image and the default executable both call the report and listing
functions in shen/matrix.shen. On macOS arm64 the full two-port text
matrix matched the original cc1a376 report byte for byte. I parsed the
first JSON object from each executable's --json output using Python's
JSONDecoder.raw_decode. All 82 case objects, available ports and skipped
ports matched with JIT 0.16 and Scheme 9aa804e. JSON whitespace and key
ordering differ. The ten other-kernel rows remain visible for compatibility.
The independent verdict fixture and the JSON participation count require
72 cases with both ports. An all-skipped selection fails in the image.

## Two saved applications, 2026-12-15 macOS arm64

Yggdrasil 6d4f5f6 supports external stage-one hosts from its process-enabled
image. The Bifrost image ran the 43.7 heavy comparison against that image.
The driver observed two Scheme and two JIT calls. Substitution of a
composed, faulty JIT user artifact failed the comparison with identical
kernel and both manifests. The installed applications needed no Go
process. This covers only two external hosts in the saved runner.

The shared parser in aeac811 reduces the Go code in shake.go and handles
generated expressions without evaluating them. The default, full and
sliced controller tests passed, including malformed data and scope changes.
The controller slice was 20,849 bytes against 337,753 bytes full. The
separate joint test passed full and sliced exports using external JIT,
Scheme, Wasm, the built-in worker and the bare saved image. It ran each in
an independent VM and checked both Fibonacci values. See image/README.md
for the standalone verification commands. Release binaries still depend
on Go, and the alternate runner lacks installer, benchmark and broad
adapter coverage.

## Markdown skills

The original fence parser now lives in skills_oracle_test.go. The shared
Shen parser matched its results on 120 combinations of fence delimiters,
language tags and closing lines. The macOS arm64 saved image checked 27
bundled programs on JIT 0.16 and Scheme 9aa804e with zero failures.
Installation checks covered four home and project targets, raw output,
dry runs, conflict refusal and stale-file replacement including a symlink
to an unrelated directory. The checker rejected malformed Markdown, a
bad typed example and a launcher that printed success before exiting 7.

## VM benchmark

Both controllers now share shen/report.shen for the subprocess arguments,
sample validation, Go benchmark row selection, summary statistics, speed
comparison and Markdown. The standalone image runs the children via
process/io. The Go test retains a separate formatting oracle. Both CLIs
passed image/verify-bench.sh with fixed timings, a misleading row,
an invalid count, a negative or malformed sample, a missing sample and
a failed inspector. The output file matched stdout in each format.

On macOS arm64 both ran two samples of 20 Joy iterations and 50ms Go
benchmarks using Joy d71b230a built with Nix and Shen/Go 4b917056.
Both reported checksum d935564b and 96,012 steps. This checks integration
only. The CLI cannot infer a revision from an arbitrary Joy binary and
reports unknown when no sibling checkout exists. The controller kernel
slice now occupies 21,020 bytes against 337,753 bytes full.

## Wider port verification

The POSIX image now accepts the registry's general-purpose ports, with
an identity check before evaluation. Matrix and foreground calls share
launcher expansion. CI builds Shen/Go from the version already locked by
go.mod. It checks full and sliced exports against JIT, Scheme, Wasm, the
built-in worker and a saved image. The standalone tests require 218
participating cells across Go, Scheme and JIT with heavy checks enabled.
They reject a JIT binary substituted for Go. The pinned Lua checkout
exercises null version fallback, hush, script execution and the positional
driver in the Yggdrasil image.

A local five-port run on macOS arm64 added Common Lisp and Wasm to
Go, Scheme and JIT. Of 365 cells on the matching kernel, 348 passed,
15 represented documented differences and two skipped namespaces on
Go and Wasm. The 84-row table also includes 11 other-kernel rows.
The separate joint test executed all 14 exports from those five external
hosts, the built-in worker and the saved image in both kernel modes.

## Builder compatibility

The POSIX image and default CLI use the target table, argv and comparison
policy from shen/matrix.shen. A deployment comparison fails with zero or
one participant. The original default CLI could report success with no
builder or no buildable targets. Both controllers rejected absent tools,
a single target, a crash, differing stdout and a missing marker in
image/verify-deploy.sh. The pinned historical builder test in
image/verify-builder.sh built and executed both Go and Lua artifacts using
Yggdrasil a5a8b47. Both CLIs returned 6765 for both artifacts. The current
Yggdrasil repository removed these stage-two builders before migration.
Use the current CLI for the separate shake-parity workflow.

## Thirteen-port matrix on macOS arm64

The 43.7 POSIX image run at d25d8cb evaluated 72 non-heavy rows across
13 launchers. Of the 936 cells, 876 passed, 39 recorded known differences,
eight explicitly skipped namespaces and 13 failed in one agreement row.
The C port printed 0.3 for (+ 0.1 0.2). All other ports printed
0.30000000000000004. The original cc1a376 CLI reproduced the disagreement
with C and JIT. Direct probes of both C d64801e and 0.7.0 at 6da7262
returned 0.3. The precision requirement remains in force. This is a
failing matrix.

The run used CL 8c6dcdf, Go v1.9.0, Erlang b8c3501, Rust 8094582,
Lua 2c8c5dc, ShenScript df791da, Scheme 9aa804e, Julia 0951a22 with
Julia 1.12.7, Swift 216346c, Truffle 0c49539 with GraalVM, C d64801e,
JIT 0.16 and Wasm d667435. The benchmark-only Joy VM was excluded.

## Stage-one parity

The default launcher and POSIX image use bf.parity-policy in shen/matrix.shen.
At least two successful exports must agree. The default launcher rejects
duplicate host files and compares the raw kernel and machine manifest.
The MD5 prefixes in the display are informational. For qualification, set
BIFROST_PARITY_USER_KL=1 and select the case for the applicable kernel.
This requires all matching hosts, repeated byte equality on each host,
both manifests and scope-aware user comparison across hosts. The POSIX
image always uses these stronger artifact checks. The default launcher
retains historical skip reporting for absent repositories and unmatched
kernels outside strict mode. Such reports provide no qualification evidence.

Set BIFROST_PARITY_JULIA=1 to include Julia in the default parity run.
Each Julia export gets ten minutes. image/verify-parity.sh exercises both
launchers against real JIT and Scheme builds and requires exit 1 for
independent changes to user code and the text manifest.

The shared Shen export plan supplies host arguments, deadlines and
environment overrides to both launchers. The shake_files field must
encode a single entry point. Invalid JSON or multiple entry points
fail the comparison. A single entry point may load additional sources.

## Cross-port controller replay

The controller at 965cbf6 was exported from the composed Yggdrasil
compiler in both modes on all 13 general-purpose hosts listed above.
The 12-host run also included the saved image and its built-in worker,
producing 28 verified exports. A separate run included Julia and the
four standard hosts, with 14 exports including the two local workers.
These runs overlap. All eight controller modules agreed with the release
inputs under lexical renaming. Independent VM probes checked command
routing, parity decisions, medians and verdicts. The C floating-point
disagreement in the application matrix remains open.

The later --qualify option enforces selected host and case coverage.
It is tested independently against missing, repeated and unavailable
selections, a single port, duplicate executables, a mismatched kernel
and the composed user-code and text-manifest faults. The pre-option
13-port run does not establish coverage for subsequent source revisions.

## Independent replay and closed POSIX builds

The Swift stage-2 test builds both kernels from the pinned bare image.
It runs controller assertions, calls the emitted shaker and executes
the resulting Fibonacci program. See [replay instructions](../qualification/README.md).
On macOS arm64 the full and sliced exports yielded identical downstream
files. A Linux Swift 6.4.3 trial failed when compiling the pinned
Shen/Swift Runner subclass of Thread. The macOS bundle job owns Swift
replay. Linux keeps the four-host export comparison and Shen/Go replay.

A wrapper that printed 42 and then exited 17 initially passed int-mul
under the default launcher's --qualify flag. Both launchers now reject
this case and record the child status. The shared Shen process check
also rejects timeouts and incomplete captures. Ordinary exploratory
runs retain their historical treatment of negative examples.

The closed Bifrost image requires explicit retention of filesystem and
process foreign procedures. The remaining evaluator dependency came
from benchmark parsing. Using read-from-string-unprocessed on validated
JSON numbers removed it. On macOS arm64, the same sources produced
4,932,368 bytes open and 904,872 bytes closed, excluding the two shared
libraries and data. Both executables produced identical qualification
reports for int-mul and recursion-fib-file across thirteen hosts.
Yggdrasil's bare image cannot make this switch directly. Its closed
build traced yggdrasil.check through shen.assumetypes and declare to
shen-jit.eval-kl.

Ten alternating trials on 2026-12-15 used the macOS arm64 system time
utility around fresh wrapper invocations with a warm filesystem. The
open and closed images used the same controller sources as da5d503.
Each command had to produce identical stdout on every trial. The machine
was also running other qualification work. These figures describe this
run and do not establish a statistically significant throughput change.

| Invocation | Open median ms | Closed median ms | Open peak RSS median KiB | Closed peak RSS median KiB |
|---|---:|---:|---:|---:|
| --list | 64.9 | 59.6 | 10,048 | 6,048 |
| --impls shen-jit,shen-scheme | 7,073.0 | 6,862.5 | 60,640 | 60,640 |

The two adapter libraries total 88,200 bytes on this machine. The closed
executable and these libraries fit in 993,072 bytes before adding fixtures,
licenses and the shell entry point. This measurement applies to the POSIX
bundle. It excludes the Shen hosts selected for comparison.

## Cross-port qualification on 2026-12-16

The default launcher from 13e340b and the byte-identical closed POSIX
build from the composed reader trial ran 70 selected cases with
`--qualify` on all thirteen 43.7 ports above. Both reported 67 passing
cases, three documented divergences and no failures. Across 910 cells,
all verdicts matched. The Rust EOF banner went to stderr and appeared
only in the default launcher's combined capture. The Wasm EOF banner
included different startup times. The normalized text in all other cells
matched.

The selection came from image/expected.txt with two explicit exclusions.
The namespace test skips eight ports. The float agreement case still
fails for Shen/C. The full exploratory reports from the earlier open
image and closed build matched byte for byte on this machine, including
the failure. These commands report the two populations separately.

```sh
ports=shen-cl,shen-go,shen-erl,shen-rust,shen-lua,ShenScript,shen-scheme,shen-julia,shen-swift,shen-truffle,shen-c,shen-jit,shen-wasm
common=$(awk '$2!="float-add-imprecise" && $2!="namespace-externals-expression"{print $2}' image/expected.txt | paste -sd, -)
SHEN_KERNEL=43.7 bifrost --qualify --impls "$ports" --only "$common" --json
SHEN_KERNEL=43.7 bifrost --impls "$ports" --json
```

The source-level kernel fault changes only sys.kl among sixteen runtime
modules. Two rebuilt trees matched. Both Bifrost launchers accepted the
unmodified pair and rejected the mixed pair. Fresh Shen/Go and Shen/Swift
runs of the emitted kernel with identical program code printed count=2
for the baseline and count=4 for the injected error. The Swift kernel
fault replay was a separate local experiment. CI uses Shen/Go for that
probe and Swift for the independent full and sliced application replay.

## Shared judge diagnostics

The Shen judge now interprets optional divergence pins and formats failure
diagnostics in both launchers. A missing table entry is distinct from an
empty string. An undocumented table cannot turn agreement into a failure.
The default launcher retains byte quoting and bucket ordering. The image
uses JSON quoting and its existing Shen bucket sorter.

On macOS arm64 the 700 judge comparisons, five hush checks, full and
sliced controller verification and open and closed image suites passed.
A project suite with a stale table passed until the case declared a known
divergence, then identified the port and stale value. The composed fault
reported 10946 instead of 6765. The closed executable measured 910,096
bytes with the relative toolchain path. The kernel slice stayed at
21,020 bytes.

## Launcher discovery and skills evidence

The controller now orders environment and registry candidates, selects the LuaRocks fallback, maps OS keys (including Windows to win32) and formats a missing-launcher diagnostic. Go uses native path resolution. The POSIX image accepts an absolute path from `command -v shen` only after the port and kernel probes succeed. This optional fallback requires a shell. Explicit adapter paths work without the probe.

Both launchers use Shen to read skill markers and render each result. The earlier substring test could accept an echoed command. Records now occupy a whole trimmed line. Shen/JIT can both print a marker and return its value, so identical records are permitted. Conflicting records and successful text followed by a failing process are rejected. The ordinary fixtures are compared with the old checker in `skills_oracle_test.go`. Malformed concatenated markers intentionally differ from its substring semantics. The process adapters still supply timeouts and stream limits.

Use the pinned bootstrap for byte comparisons of generated inputs. Different hosts allocate different variable names. The joint tests compare those exports with lexical scope preserved and replay them downstream.

## Streaming Markdown

On macOS arm64 the Go-free skills listing reached 221,296 KiB peak RSS when each file was accumulated one byte at a time, exploded, and split into lines. The image now reads only through the description for listing. The checker reads the whole document line by line. The same header state machine and byte-based display limit run in both applications. The original listing and 27-block output are the fixtures for JIT and Scheme. A direct timing check after the change reported roughly 6.7 MiB peak RSS for listing.

The joint comparison caught a non-ASCII source literal in the listing code. Wasm exported the UTF-8 ellipsis as separately encoded bytes. The two launchers now supply that glyph to the shared controller. The lexical comparison remains strict about literal values.

## Shared options and skill publication

The Bifrost command schemas live in `shen/cli.shen`. The argument parser
comes from the pinned Yggdrasil source. The layer in
`compose/layers/options` removes the shaker-specific commands, keeps the
generic flag grammar and specializes help, aliases and benchmark numbers.
The generated `shen/options.shen` is checked in for offline use. From the
repository root, use these commands to reproduce it and the controller.

```sh
export YGGDRASIL_DIR=/path/to/yggdrasil
export COMPOSE=/path/to/shen-compose
export YGGDRASIL_BIN=/path/to/seed
shen/options.sh --check
shen/build.sh --check
go test -run 'TestShen(CommandFlags|Count)|TestSkill' .
```

Use `--write` on the first two scripts in that order for intentional
updates. The source checkout must contain the commit in `shen/yggdrasil.rev`.
The options script fetches that commit when no local checkout or explicit
path is available. Neither the composer nor the seed runs at application
startup.

All former Go flag sets use the Shen decoder. Go's flag package serves as
a test oracle. Shen validates signed 64-bit counts as decimal digit lists,
including binary, octal and hexadecimal inputs. This avoids precision loss
on floating-point hosts. The image still limits actual benchmark counts
to positive fixnums. Its matrix and environment commands retain their
own option sets. The native and image launchers preserve their historical
handling of the argument separator.

Both skill installers ask the same Shen controller which files to copy,
when to replace a destination and when to recover. Go supplies a scoped
filesystem callback, and Shen/JIT supplies the equivalent Shen operations.
A failed copy or backup leaves the old skill in place. If placing the new
tree fails, the controller requests restoration before cleanup. A failed
restore keeps the private backup for recovery. This protocol covers
reported failures during one install. It does not coordinate concurrent
writers or guarantee recovery after a crash.

### Deployment reports

Both launchers pass normalized target results to the same Shen decision and reporting code. It ignores unavailable targets, rejects comparisons with fewer than two participants and preserves individual successful cells when a build fails. Go still quotes arbitrary output bytes. The image uses its JSON encoder. Run `go test -run TestDeployment .` and `image/verify.sh` for exact disagreement, missing marker, unavailable toolchain and failed build diagnostics.

### Mutable installers and Nix environments

Both launchers use `shen/install.shen` to decide when to reuse a launcher,
require force, check backend prerequisites, validate Git inputs, skip a
guarded fetch and verify the installed launcher. Go retains PATH lookup,
version probes and process execution. It checks a new launcher's version
for Git builds, Lua and explicit kernel selections. The Shen/JIT image
checks all new launchers with a probeable kernel. Its foreground process
preserves child exit codes. A failed backend returns 1 in the Go CLI.

The shared environment parser stops at the command separator. Shen builds
the Nix arguments from validated directories. The pack layer supplies the
standalone executable for recursive calls, including a shell named bifrost.

Run `shen/verify.sh` for the full and sliced controllers and `image/verify.sh`
for open and closed builds. The controller kernel occupies 21,031 bytes.
The installer fixtures use a local Git repository and recording executables.
They exercise recipe semantics without installing third-party software.

For real installs, `sh image/verify-builder.sh` also runs
`image/verify-installs.shen` against both launchers. It uses the pinned
Shen/Go and Shen/Lua checkouts as local Git sources, restricts Git to file
transport and disables Go module downloads during each test. Each profile
gets a separate temporary home. The test checks the installed commit,
kernel and arithmetic after a fresh install, reuse, switching from 43.7 to
43.4 and back, and forced installation. Go rebuilds on a kernel change.
Lua selects the kernel at runtime. A broken Go executable prints 43.7 and
exits 9 to check that a plausible version cannot hide a failed probe.
A missing Git source exercises the two launchers’ distinct exit codes.

### Startup and independent module replay

The default build initially loads only the primitive definitions in
`shen/startup.shen`. Routing, skill headers and listing work before the
remaining modules are loaded. General controller calls use a definition
index and a Shen dependency traversal to load the requested definitions
under the VM lock. Reference builds initialize
the selected kernel unconditionally. `TestRouterColdStart` uses a new
process so an earlier test cannot supply a missing definition.

The previous independent Go and Swift replays omitted `options.kl`.
Their routing probes still worked because they never parsed a flag. Both
now check the ordered user files against `qualification/testdata/controller.modules`
and run the actual option parser. A hexadecimal samples argument must
decode to decimal 17. The empty control module is included in the inventory.

### Loading the compatibility controller

The release bridge indexes generated definitions by name. The primitive
Shen function `bf.link` walks the KLambda forms returned by the reader
and requests referenced definitions before evaluation. Removing each
entry on first read handles recursion and shared dependencies. Only
trusted build outputs enter the reader. User arguments remain data.
This assumes named references. Dynamic symbol construction must supply
explicit roots or use the complete reference build.

`TestDefinitionIndex` compares every indexed form with a full read.
`TestLinkClosure` recomputes the reachable definitions independently
for each root. The reference build continues to load all modules and
initialize the kernel.

### Adapter commands and output

The compatibility launcher passes templates, arguments and resolved
script paths to Shen. Missing version and REPL templates differ from
empty templates. The standalone image uses the same argument expansion
and launcher prefix rules, with its own path resolution. Values are
inserted once. The command is never interpreted as a shell string.
The frozen adapter comparison covers 3,600 combinations including
quoted filenames, repeated prefixes and tokens within values.

Both profiles discard JVM startup notices for JAVA_TOOL_OPTIONS,
_JAVA_OPTIONS and JDK_JAVA_OPTIONS in normalized output. Raw output
retains those lines. The capability marker is recognized only at the
start of a trimmed line.
