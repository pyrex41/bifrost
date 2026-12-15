# Paired CLI measurements

From the Bifrost repository root, use two directories containing binaries
named bifrost and yggdrasil. Use a pinned Shen/JIT 0.16 host.

```sh
python3 qualification/run.py --baseline ../baseline --candidate ../candidate \
  --host /absolute/path/to/shen-jit --output ../paired.json
```

The harness compares bounded command output and exit codes, records elapsed
time and peak RSS where available, and runs each emitted Fibonacci slice
in a separate Shen/Go VM. It requires fib 10 to return 55 and compares
kernel and manifest hashes. Run on a Unix host with Go 1.27 and Python 3.
Reports contain local paths and should remain outside the repository.

## Rebuilding the pair

Run `YGGDRASIL_DIR=/absolute/path/to/yggdrasil qualification/build-pair.sh ../pair`
from Bifrost. The output directory must be new. The script archives both
baseline commits and both checkout heads, builds each twice in different
directories and compares the binaries. It needs git, jq, tar and access to
the pinned upstream kernel. Use ../pair/baseline and ../pair/candidate as
the measurement inputs. The runner alternates execution order, checks the
candidate in a clean working directory and supplies the old CLI's relative
programs directory for paired measurements. The matrix throughput count
excludes cells skipped because of kernel mismatch or missing capability.
