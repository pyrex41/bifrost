# Bifrost Shen composition

This directory is the declarative composition boundary for portable Shen
fixtures used by Bifrost. `compose.shen` reads the checked-in `programs`
directory, applies ordered layers and writes `compose/generated`.

The trace layer counts recursive calls while preserving the value of `fib`. It
is a composition and differential-testing fixture, not a patch to the
production program. The fault layer changes the base case intentionally and is
used to prove that a differential check catches a bad generated program. Run
from the repository root with shen-compose 0.4.0:

```sh
mkdir -p compose/generated compose/fault-generated
shen-compose --config compose/compose.shen
shen-compose --config compose/compose.shen --check
shen-compose --config compose/compose.shen --list
shen-compose --config compose/compose.shen --source programs \
  --review-against programs
shen-compose --config compose/fault-compose.shen
```

CI downloads a pinned release, verifies its SHA256SUMS entry and runs
`--check`, `--list`, and a clean regeneration. Generated files are intentionally
ignored because the source fixture is the reviewable artifact.

## Production profile

The POSIX release uses `closed.shen`. Its number-reader layer specializes
one benchmark expression for Shen/JIT's closed compiler. JSON validation
precedes parsing in both profiles. The closed build reads numbers without
invoking macro expansion. The open reference build uses the ordinary reader.
The compiler rejects the original expression in closed mode because
`read-from-string` reaches evaluation through `shen.unpackage`.

Inspect and regenerate from the repository root with the pinned tool.

```sh
out=$(mktemp -d)
shen-compose --config compose/closed.shen --list
shen-compose --config compose/closed.shen --output "$out"
shen-compose --config compose/closed.shen --output "$out" --check
```

CI corrupts this temporary output to exercise drift detection. The image
tests run both profiles through the same benchmark, deployment, tools,
front-door, skills and project suite checks, then compare complete matrix
reports, including the first JSON line.

## Kernel fault

The kernel-fault layer targets the equality rule in the upstream
`occurrences` function. It deliberately returns two for each matching
item. The stock program counts two matches and the mutated program counts
four. The rule lives only in a scratch copy of the kernel.

Set `BIFROST_KERNEL_COMPILER` to Shen/Scheme 0.51 when running
`image/verify-parity.sh` to include this test. CI pins the compiler
separately from the two ports that export the probe. The test rebuilds
the altered source twice, compares the output and source receipts, then
checks that only sys.kl differs among the sixteen launcher inputs.
Both launchers must accept the stock pair and reject the mixed pair.
A fresh VM then executes each export, checking different results with
identical user code. See `image/verify-kernel.sh` for the full procedure.

The Windows image also applies `compose/windows.shen`. It replaces the
POSIX shell lookup for the LuaRocks fallback with a search for shen.exe
in absolute drive-rooted PATH directories. The shared Shen port and
kernel probes run before accepting the executable. For a UNC share,
quoted PATH component or script launcher, use the explicit adapter
setting or the standard executable. The Windows workflow tests a native
fixture in a Unicode directory, the win32 override and two rejected probes.
