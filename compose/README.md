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
