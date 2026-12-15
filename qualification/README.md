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
