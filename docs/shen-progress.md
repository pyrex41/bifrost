# Controller migration evidence

The build uses Go 1.27 and Shen/Go v1.9.0. Source installs embed a checked-in
Yggdrasil slice. End users do not need a bootstrap host or composer.
Set YGGDRASIL_HOST to the absolute Shen/JIT 0.16 executable and run
`shen/build.sh --write` after changing controller sources. Run
`shen/verify.sh` to compare full and sliced builds. The empty control.kl
is the bootstrap loader after static loads are resolved.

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
