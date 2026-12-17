# Shen/Lua adapter handoff

Work only in shen-lua. Implement the native upgrade adapter for the standard
Bifrost CLI on the local kernel-upgrade branch in
`../bifrost-upgrade`. Read `docs/port-compose.md` there.
Use the Go adapter in `../port-layers/shen-go` as an
example. Preserve ongoing changes and use a clean, isolated checkout.

1. Add or reuse a root `bifrost-port.json` and port-owned shen-compose
   0.4.0 layers. Anchor meaningful checks to the upstream definitions Lua
   replaces or depends on. Emit one executable probe that exercises the
   Lua port and prints `BIFROST-PASS shen-lua VERSION` using (version)
   only after all assertions pass.
2. Add `bifrost-upgrade.json` with a verified previous baseline, stage,
   build, certify, probe and narrowly scoped paths. Use the verified
   BIFROST_KERNEL, BIFROST_ARCHIVE, BIFROST_SHA256, SHEN_KERNEL and
   BIFROST_COMPOSED inputs. Reuse the port's actual bootstrap, generated
   files, native overrides and test harness. Keep the default and old
   kernels working where selectable. Avoid a per-version allowlist.
3. Reject an incomplete suite, wrong runtime, stale output, missing
   toolchain or unsupported changes. Keep expected totals independent of
   the observed run. Never substitute a reference runtime for the Lua probe.
4. Commit the adapter locally, then run the following from the clean Lua
   repository with a freshly built Bifrost and shen-compose 0.4.0 on PATH.

```sh
export SHEN_RELEASE_COMMIT=27b73d288dfc82e198173b6d7b6689a1cfcb0011
export SHEN_SUITE_COUNTS="159 244" SHEN_BARE_COUNT=156
bifrost kernel upgrade 43.9 --execute --out "$(mktemp -d)/candidate" \
  --sha256 c1f15da146c3b32e901925eacfba957dc7a2ba9908e1a4cc258a4d9e7374f63d .
```

Inspect the staged diff in the candidate clone, repeat to verify determinism,
and confirm the previous build still works. Report commits, tests, counts
and blockers. Leave publication to the operator. Do not use --pr, push,
tag or release. Do not edit Bifrost or other ports.
