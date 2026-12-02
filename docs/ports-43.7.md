# 43.7 integration qualification

2026-11-30, macOS arm64. For each kernel, a fresh set of port clones was
installed with `bifrost install` at the adapter's pin (or the default branch
where there is none), then the corpus ran across them. `SHEN_KERNEL` was unset
for 43.7 and `43.4` for 43.4.

| port | revision | |
|---|---|---|
| shen-go | `56bba02` (v1.9.0) | pinned |
| shen-lua | `2c8c5dc` (v0.14.0) | pinned |
| shen-rust | `8094582` | pinned |
| shen-c | `d64801e` | pinned |
| shen-jit | `8eef996` (v0.13) on 43.7, `246e4f9` (v0.5) on 43.4 | pinned |
| shen-cl | `2b0e305` | default branch |
| shen-erl | `b8c3501` | default branch |
| ShenScript | `81c2959` | default branch |
| shen-swift | `1d92d86` | default branch |
| shen-truffle | `a3cda85` | default branch |
| shen-julia | `cd4990a` | default branch |
| shen-joy | `8930045` | built with `scripts/build.sh` |

| check | 43.7 | 43.4 |
|---|---|---|
| corpus, 12 adapters | 78 pass, 3 known divergences, 1 fail | same |
| `--heavy` Yggdrasil stage 1, ten hosts | byte-identical | byte-identical |

The one failure on each is `float-add-imprecise`: shen-c prints `(+ 0.1 0.2)` as
`0.3`, as it did on [43.4](ports-43.4.md). The heavy check skips shen-julia as a
host (too slow) and shen-joy cannot host it.

The first 43.4 run reported the shen-julia install as failed: the kernel check
read compile messages along with the version. It now reads the last line, and a
fresh clone then installed.

Not run in this round: shen-scheme, `--shake`, Linux and Windows (CI covers the
unit tests, Shen/JIT and shen-c there).

## shen-scheme, added later

shen-scheme pinned at `9aa804e` (pyrex41/shen-scheme#15: upstream 0.55 with
`SHEN_KERNEL`), installed through `bifrost install` on macOS arm64, then moved to
43.4 and rebuilt by the same command.

| check | 43.7 | 43.4 |
|---|---|---|
| corpus, shen-scheme only | 81 pass, 1 known divergence, 0 fail | same |
| Yggdrasil stage 1 against Shen/JIT | byte-identical | byte-identical |

On the first switch to 43.4, the Shen/JIT 0.5 host rebuilt in its 0.13 checkout
did not run, and the checks that used it failed. Building it again the same way
worked, and the 43.4 column is from that run. The cause is not known.

## shen-cl on the official repository, added later

2026-12-02, macOS arm64, SBCL 2.6.7. shen-cl installs from
Shen-Language/shen-cl at `2abac34`, the head of
[#73](https://github.com/Shen-Language/shen-cl/pull/73), on 43.7, and from
pyrex41/shen-cl at `2eff0cd` (v3.4.0) on 43.4. One clean directory was
installed with `bifrost install` on 43.7, moved to 43.4 and moved back.

| check | 43.7 (official) | 43.4 (fork) |
|---|---|---|
| corpus, shen-cl only | 81 pass, 1 known divergence, 0 fail | same |
| Yggdrasil stage 1 against Shen/JIT | byte-identical | byte-identical |

`--ref 2eff0cd96555d7866e33e02b0c820b2f2c1e831f` with the fork's `--git` then
rebuilt the fork on 43.7.

The official build lacks some fork fixes ([install](install.md)). Checked here:
a 100,000-deep non-tail recursion runs on the fork and exhausts the stack on
the official build.

Not run: Linux and Windows installs.
