# Bifrost

One CLI for every Shen port: run a program, eval an expression, or check that
implementations print the same thing.

It is not a Shen runtime. It launches [shen-cl](https://github.com/Shen-Language/shen-cl),
[shen-go](https://github.com/pyrex41/shen-go),
[shen-rust](https://github.com/pyrex41/shen-rust),
[shen-lua](https://github.com/pyrex41/shen-lua), and the others the way a user
would, then diffs stdout.

The official kernel suites stay in each port. Bifrost asks a different
question: **do the ports agree?**

Port maintainers can [opt into kernel composition](docs/port-compose.md) to review upstream changes and generate specialized Shen sources. The [kernel upgrade workflow](docs/port-compose.md#automated-kernel-upgrades) also supports isolated builds, certification and optional pull requests.

Maintained adapters default to ShenOSKernel 43.7 and keep 43.4:
`SHEN_KERNEL=43.4 bifrost` runs the older one. See
[kernels](docs/kernels.md), [Shen/JIT](docs/shen-jit.md) and
[matrix gaps](docs/matrix.md#known-port-gaps).

## Require a complete comparison

Use `--qualify` when every selected host must participate in every selected
case. For example, with JIT and Scheme installed on the same kernel, run

```sh
bifrost --qualify --impls shen-jit,shen-scheme --only int-mul
bifrost --qualify --impls shen-jit,shen-scheme --heavy --only yggdrasil-shake-parity
```

Select cases for the kernel under test. A skipped or missing cell, an
unavailable requested launcher, repeated selection, missing case or fewer
than two distinct ports fails qualification. Each process must finish
successfully, even when it prints the expected answer before exiting.
Use `--only` for case names. Documented divergences stay
visible. For the heavy comparison the launcher repeats each export and
checks both manifests and user KLambda. The regular matrix remains useful
for exploratory runs with partial coverage.

## Install

```bash
go install github.com/pyrex41/bifrost@latest
# or
nix run github:pyrex41/bifrost -- impls
```

Default paths point to sibling checkouts (`../shen-go`, `../shen-cl`, …).
Use the port’s environment variable to select a particular executable. Nix (`nix run .#env -- all -- bifrost`) is how you
get port toolchains, not just the CLI.

## Use

```bash
bifrost shen-jit                    # open the configured REPL
bifrost shen-go eval -e '(+ 20 22)' # pass native arguments through
bifrost exec shen-wasm --help       # explicit native command
bifrost run prog.shen [--impl shen-go]
bifrost eval -e '(+ 2 3)' [--impl shen-rust]
bifrost repl [--impl shen-cl]
bifrost impls --versions
bifrost use shen-go                 # default port
bifrost                             # run the agreement corpus
```

`--impl` wins, then `./.bifrost-impl`, then `~/.config/bifrost/impl`, then the
first available port (prefers `shen-cl`).

A port name alone starts its configured REPL. With arguments, Bifrost passes
them directly to the port with the terminal attached. Use `exec PORT` to
pass zero arguments or select a name that overlaps a Bifrost verb. Native
commands inherit stdin, stdout and stderr and return the child’s exit code.

### Add a port without rebuilding

Set `BIFROST_ADAPTERS` to an absolute JSON file, or use `./adapters.json`.
Each file replaces the embedded registry. Relative paths start at that file’s
directory. Bifrost reports an unreadable explicit file instead of falling back.

```json
{"my-shen": {
  "env": "MY_SHEN",
  "default_paths": ["bin/my-shen"],
  "eval": ["{bin}", "eval", "-e", "{expr}"],
  "script": ["{bin}", "script", "{file}"],
  "repl": ["{bin}"]
}}
```

Run `bifrost my-shen` or `bifrost eval --impl my-shen -e '(+ 20 22)'`.
Use `launcher` for a command prefix such as `["node"]`. An optional
`local_launcher` resolves relative to the executable when present, as for
WASM’s project-local tsx. A `script_footer` removes one acknowledgement
line from successful normalized script output. Native and raw calls retain it.
Shen/Joy supports bounded images. Use `bifrost shen-joy --version` to
check it, then pass its native image commands.

## THORN proofs

With the Go launcher, use a trusted, self-contained problem with one database and trailing
`(<-kb Goal)` queries. Bifrost uses [shen-thorn v0.1.0](https://github.com/pyrex41/shen-thorn/releases/tag/v0.1.0)
with kernel 43.9 on Apple silicon and Linux x86-64 or arm64.
From the Bifrost root, install it once and try Schubert’s Steamroller.

```sh
SHEN_KERNEL=43.9 bifrost install shen-jit
bifrost prove ../shen-thorn/.deps/kernel/lib/thorn/Problems/schubert.shen --compare
```

If you already built shen-thorn with `make`, set `BIFROST_THORN_DIR` to
the checkout’s absolute path instead. A built Shen/JIT PR 28 checkout
also works with this override.

```sh
bifrost prove problem.shen
bifrost prove problem.shen --compare --optimize
bifrost prove problem.shen --compare --optimize --yggdrasil
bifrost prove problem.shen --optimize --compile ./solve
./solve
```

For `--yggdrasil`, choose a Yggdrasil build that lists 43.9 in
`yggdrasil kernels`. Set `BIFROST_YGGDRASIL_BIN` to its path.

The default runs the prepared prover. `--optimize` enables its per-query
failure cache. Each successful run prints a fresh directory with one
proof per query. An unproved goal returns a nonzero exit code even when
stock agrees. The launcher records separate proof files
and propagates search errors. Relative file access runs in a scratch directory.

`--compare` checks inference counts, equality settings, unproved goals and
proof traces against stock THORN on the same JIT. It tolerates consistent
offsets in generated c/f/x names unless the problem might supply them.
This checks agreement, not mathematical validity or shortest proofs.

`--compile` is a separate operation. It prepares a fixed database and
writes a closed executable to a new path. Run that executable to do the
search. It writes the last proof to `prf.txt` in its working directory.

`--yggdrasil` first exports the single user KLambda file with the THORN
host and checks kernel 43.9. Shen/JIT still supplies the kernel. Set
`BIFROST_YGGDRASIL_BIN` if the new Yggdrasil is outside PATH. The comparison
always uses the original Shen source as its reference.

## Agreement corpus

```bash
go run .                            # FAIL → exit ≠ 0
go run . --impls shen-cl,shen-go,shen-rust
go run . --only hash-agrees-with-equality,freeze-in-lambda
go run . --heavy                    # also Yggdrasil stage-1 byte-identity
```

~70 cases in `cases/*.json` + `programs/*.shen`: arithmetic, lists, strings,
closures, Prolog, trap-error, and ShenOSKernel behavior any port should share
(`integer?`, `=`, intern of `"true"`, hash agreeing with `=`, tuples/vectors,
`put`/`get`, freeze captured by a lambda).

A case is a golden `expect: output` or `expect: agreement` (all ports print
the same normalised string). Details: [docs/matrix.md](docs/matrix.md).

Your own project: add `bifrost.suite.json` and run `bifrost --suite PATH`.
See [docs/suites.md](docs/suites.md).

## Agent skills for writing Shen

Coding agents tend to write Lisp or ML in Shen syntax, or hard-code a rule's outputs instead of
stating the rule. Bifrost carries skills that teach the other way: sequent-calculus types, Prolog,
typed grammars, and when each pays. Every Shen example in them is typechecked on a real port.

```bash
bifrost skills list
bifrost skills install --target claude          # or codex, pi, opencode, all
bifrost skills install --target codex --project .
bifrost skills install --target raw --dir DIR   # Markdown only, for any harness
bifrost skills check --impl shen-jit            # run the skills' examples under (tc +)
```

See [skills/README.md](skills/README.md).

## More

| | |
|---|---|
| CLI | [docs/cli.md](docs/cli.md) |
| Nix | [docs/nix.md](docs/nix.md) |
| Corpus and `--shake` | [docs/matrix.md](docs/matrix.md) |
| Third-party suites | [docs/suites.md](docs/suites.md) |
| Kernel versions | [docs/kernels.md](docs/kernels.md) |
| Canonical port tree | [docs/port-layout.md](docs/port-layout.md) |
| Agent skills | [skills/README.md](skills/README.md) |

[Yggdrasil](https://github.com/pyrex41/yggdrasil) is the companion shaker
(`bifrost --shake` for stand-alone deploy artifacts). It shakes on 43.7 and 43.9,
chosen by the stage-1 host's kernel.

License: Apache-2.0.

## Shen release bundles

Only a v-prefixed tag can publish. A manual run on a branch exercises
qualification without publishing. The release workflow requires the six
standard archive smoke tests and all four POSIX builds. It stages the
Linux and macOS Shen bundles on x86-64 and arm64 as additional assets,
preserving the standard archive names.
For releases containing these assets, download all four `bifrost-posix-*.tar.gz`
files and `posix-checksums.txt` to the same directory. Run
`shasum -a 256 -c posix-checksums.txt`, extract the archive for your
platform and run `./bifrost-single`. You can copy this Go-free executable
alone and rename it to `bifrost`. The release build needs writable temporary storage.
For the original directory launcher, keep the files together and run
`./bifrost`. See [POSIX packaging](docs/posix-bundles.md).
The standard archives use the separate `checksums.txt` file.

### Windows Shen package

Choose `bifrost-shen-windows-x86_64.zip` or `bifrost-shen-windows-arm64.zip`
and verify it against `windows-checksums.txt`.
Copy `bifrost-single.exe` alone and run `.\bifrost-single.exe --list`.
You can rename it to `bifrost.exe`. The executable includes the Shen/JIT
runtime and requires no Go, PowerShell script or separate DLL installation.
On Windows 11 Arm the arm64 package runs natively. The x64 package
also runs under emulation. For the Arm build, CI compiles Shen/JIT 0.16
from the verified source archive using [LLVM-MinGW](https://github.com/mstorsjo/llvm-mingw/releases/tag/20261215)
and uses the x64 composer at build time. The package check verifies the
PE machine type for the runtime, both executables and both DLLs.

The standalone launcher requires a writable temporary directory that
allows executable images and DLLs. It writes a worker, adapters and
arguments there, waits for the worker to finish and removes them. Abrupt
termination or a locked file can leave a `shen-win-*` directory containing
command arguments. Keep the licenses when redistributing. For the directory
version extract the entire ZIP and run `.\bifrost.ps1 --list`.

The Windows qualification job compares two clean builds and tests the
extracted ZIP from a separate Unicode working directory on each supported runner.
Tagged releases require this job alongside the standard and POSIX checks.
