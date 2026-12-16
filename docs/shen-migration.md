# Shen-first Bifrost and Yggdrasil

Proposal • 2026-12-15 • Bifrost cc1a376 • Yggdrasil f05ae38

## Implementation status

The original proposal and estimates below describe the baseline. The
[implementation ledger](shen-progress.md), [qualification procedures](../qualification/README.md)
and [saved-image guide](../image/README.md) track the implementation.
The default and Go-free distributions have separate acceptance criteria.

* Both repositories can regenerate release KLambda with a source-built
  Yggdrasil seed, Shen/JIT 0.16 and shen-compose 0.4.0. Reuse a prepared
  seed offline. Bifrost pins the exact source revision in shen/yggdrasil.rev.
* Yggdrasil composes in-memory compilation for the built-in and external
  workers. Its saved image adds a frozen kernel and call graph. The
  original disk compiler remains independently selectable in tests.
* The shared Shen controller owns matrix judgments, lexical comparison,
  report construction, export commands and qualification rules. Bifrost
  composes separate trace and fault fixtures. The fault check changes
  the user code while keeping the kernel and both manifests unchanged.
* The joint tests export both applications with full and sliced kernels,
  then replay the exports in fresh VMs. Matching the manifest alone cannot
  qualify a build. Use --qualify for required host and case coverage.
* Bifrost specializes Yggdrasil's parser with shen-compose. Shared Shen
  handles the former Go flag sets, installer decisions, Nix arguments and
  skill publication, including rollback.
  The [regeneration steps](shen-progress.md#shared-options-and-skill-publication)
  cover both generated Shen and KLambda.
* The default release still uses Go for the VM, process boundary and
  substantial orchestration. A Go-free POSIX directory bundle includes
  native process and filesystem support. Its tested platform set is
  smaller than that of the default binary. Keep the default packaging
  until equivalent installation, platform coverage and performance are
  demonstrated.

### Remaining work

Move remaining policy out of the default launchers, reduce startup memory,
and qualify installation and release behavior on each supported platform.
Keep the host precision disagreement visible. A green integration run on
selected cases cannot establish agreement across the full corpus.

## Original decision

Make Shen responsible for every decision that can be tested by replaying data. Keep process supervision and OS integration behind a small host interface. Use [shen-compose v0.4.0](https://github.com/tizoc/shen-compose/releases/tag/v0.4.0) at build time wherever one source needs multiple variants. Keep ordinary definitions in ordinary Shen files. A change common to every variant belongs in the base.

Start with Bifrost's judge and Yggdrasil's command dispatch. Defer changing the kernel supply chain and release packaging until both have independent comparison tests. The main risk is that a broken controller could silently declare all the ports correct.

## Source and build contract

Each repo owns its base, compose.shen, layers/<feature>/manifest.shen and feature files, a pinned tool checksum per builder platform, and a regeneration command. No sibling checkout required. Use a clean staging directory for each profile. Apply common fixes, then one host specialization if needed, then optional diagnostics. Record input hashes, ordered layers, tool version and output hashes. Use --list for review, --review-against on upstream upgrades, --check against committed output, and compare clean output inventories to catch obsolete files. Require a failing test for missing edit targets and an explicit review for overlapping edits.

* Bifrost owns the shared test programs. Generate a traced recursion fixture and a fault-injection variant from programs/fib.shen. Keep the original unchanged. Run every port against the same bytes for an agreement case. Keep expected results independently authored. Never patch the subject to hide a known divergence.
* Yggdrasil owns the portable shaker. Keep yggdrasil.shen as the direct-load entry point and input. Generate a diagnostic copy that reports expanded files and reachable roots to a separate trace sink. Test that disabling tracing preserves normal output. Keep --prune-init, --port-reads and full versus sliced selection as runtime data. Add host layers only for a demonstrated source incompatibility. CLI argv differences belong in launchers.
* For shared probes, Bifrost passes generated files to the released Yggdrasil CLI. If both projects later need the same source fix, publish one pinned layer archive from its owner and test both consumers. Avoid creating a third project now.
* Keep committed generated release inputs where go:embed needs them. Put development variants outside embedded directories. Preserve direct source loading, offline go install from a populated module cache, and release binaries without a composer install. Include every shipped variant in the extraction cache key.
* Yggdrasil consumes pinned KLambda/43.7, not upstream Shen source. Leave scripts/sync-kernel.sh and versions.json authoritative. For a future kernel, reproduce upstream composition and bootstrap in a separate job, verify the file set, provenance, definition order, initialisation and shaken outputs against that release before switching. Never apply Shen edits directly to .kl. Keep Bifrost's 43.4 lane independent.

## Ordered delivery

### 1. Establish the oracle and prove composition (2–3 engineering days)

Capture raw invocation records and existing Go verdicts for all six judge modes, including missing hosts, all skipped, timeout, marker absent despite agreement, known divergence with only one bucket, and invalid inputs. Snapshot CLI stdout, stderr, JSON, exit codes and ordering. For Yggdrasil capture shake, full, check, why and facts including failure paths. Use synthetic fixtures without machine paths or environment secrets. Add the two compose profiles above and regenerate twice from clean directories.

### 2. Move Bifrost decisions into Shen (5–8 days)

Start in matrix.go at judgeCase. Give Shen an ordered list of case specifications and observations (implementation ID, skip state, timeout, exit, stdout and stderr). Initially pass Go-normalized text too. Return per-port statuses, overall verdict and detail. Port output, marker, clean-exit, version, agreement and divergence-table. Preserve the current PASS with skipped detail for an all-skip case, and separately count actual comparisons for qualification.

Use one controller process per batch, independent of the ports being judged. Exchange versioned, length-bounded data files with numeric IDs and byte arrays for arbitrary output. Decode as data only. Never interpolate output into eval. Reject missing, duplicate or unknown results and controller crashes. Test quotes, newlines, Unicode, malformed bytes and oversized output. During shadow runs Go remains authoritative and CI fails on mismatches. After cutover fail visibly on controller failure.

Then move normalization from run.go, suite selection and ordering from matrix.go/runmatrix.go, adapter selection and argument planning, shake comparison policy, benchmark statistics, install planning, skills validation and report formatting. Go retains OS discovery, JSON codecs initially, process trees, clocks, concurrency, stream limits, archive extraction, checksum verification and filesystem writes. Measure cold start, full matrix time and peak memory against the same installed hosts. Keep Go integration tests independent.

### 3. Shrink Yggdrasil's launcher (3–5 days, can overlap step 2)

The 3,610-line Shen file already does the analysis. The three production Go files total 1,106 lines. Consolidate the repeated shake/check/why/facts launch paths in main.go into one host invocation with a constant Shen entry and a data request file. First route shakeExpr and prune.go through a Shen dispatcher. Validate port-read symbols, scope mutable settings per request and keep one fresh host per invocation. Then move check result interpretation, why formatting, manifest augmentation, diagnostic selection and exit classification to Shen. Return a structured status file separate from user output. Go handles early host failures, missing status, extraction, host lookup, launcher syntax and exit propagation. Preserve both eval and driver-file paths.

Run the existing multi-file, dynamic load, init order, pruning, typecheck, reachability and footprint tests. Exercise JIT, Scheme and Wasm individually. Require two distinct compatible hosts for cross-host evidence, plus execution of full and sliced artifacts on a downstream runtime. Record unavailable lanes as UNKNOWN.

### 4. Ship without a new user prerequisite (3–5 days for a prototype)

Prototype a saved Shen/JIT controller executable for Bifrost on macOS arm64 and Linux x86-64. Verify relocation, startup, licensing, target coverage and operation with no Shen on PATH. Test go install, Nix, Windows and release archives separately. A native controller requires per-platform builds. If embedding it breaks source installs, evaluate a portable embedded Shen runtime with the same replay suite before switching defaults. Keep the existing Go release until this is solved. Yggdrasil can use its selected stage-1 host directly.

After parity, delete duplicate production Go policy and retain frozen fixtures and external tests. Roll back by selecting the previous release and its matching generated inputs. A later Shen-native CLI can own argument parsing and the command loop via a small process API. Stop at the OS boundary unless that API proves timeout, cancellation, quoting and clean installation on every supported platform.

## Local feasibility evidence

Verified the macOS arm64 archives against release SHA256SUMS for compose 0.4.0 and JIT 0.16 (kernel 43.7). The sibling JIT binary reported 43.4. In scratch, copy programs/fib.shen and ../yggdrasil/yggdrasil.shen into src, copy ../yggdrasil/KLambda into the scratch root and create empty out, result and layer directories. Use (features "probe") in layer/manifest.shen and this layer/probe.shen.

```shen
(target "fib.shen")
(replace-expressions fib (match (+ (fib (- N 1)) (fib (- N 2)))) (with (let Answer (original-expression) Answer)))
(target "yggdrasil.shen")
(replace-expressions ygg.bootstrap-files (match (ygg.expand-files Files)) (with (let Expanded (original-expression) Expanded)))
```

```sh
shen-compose --source src --file fib.shen --file yggdrasil.shen --layer layer --output out
shen-compose --source src --file fib.shen --file yggdrasil.shen --layer layer --output out --check
for tree in src out; do
  shen-jit eval -l "$tree/fib.shen" -e '(fib 10)'
  shen-jit eval -q -l "$tree/yggdrasil.shen" -e '(yggdrasil.shake ["out/fib.shen"] "result/")'
  mv result "$tree/result"
  mkdir result
done
diff -ru src/result out/result
```

Both programs printed 6765 and returned 55 for fib 10. Both shakers consumed the same composed program. kernel.kl and both manifests matched byte for byte. The final diff intentionally exposes a difference. The extra let shifted fib.kl binders V3925/W3926 to V3926/W3927. Each variant reproduced its own hash twice more. Bifrost shake.go compares only the kernel and machine manifest. Add same-build byte checks for user KL, and across revisions compare lexical bindings with a scope-aware comparator plus execution. Never strip digits globally. Preserve free symbols, quoted data and shadowing. Require explicit acceptance of any byte change.

A separate JIT smoke test of the first output-mode rule set returned [[a pass] [b fail] [c skip] [d fail]] for matching, timed-out matching, skipped and wrong output respectively.

```shen
(define bf.output
  _ [] -> []
  G [[Name skip _] | Rest] -> [[Name skip] | (bf.output G Rest)]
  G [[Name timeout _] | Rest] -> [[Name fail] | (bf.output G Rest)]
  G [[Name ran Text] | Rest] -> [[Name (if (= Text G) pass fail)] | (bf.output G Rest)])
```
