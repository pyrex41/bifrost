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

## Full and sliced execution across hosts

The composition workflow runs the integration test below with absolute
paths in BIFROST_SHEN_JIT, BIFROST_SHEN_SCHEME, BIFROST_SHEN_WASM, BIFROST_SHEN_GO,
BIFROST_YGGDRASIL_BIN, BIFROST_YGGDRASIL_IMAGE and BIFROST_YGGDRASIL_DIR.
The Wasm launcher's tsx must be on PATH.

```sh
export BIFROST_SHEN_GO="$(mktemp -d)/shen-go"
go build -o "$BIFROST_SHEN_GO" github.com/pyrex41/shen-go/cmd/shen
go test -tags joint -count=1 -v -timeout 30m -run '^Test(SavedImageParity|MemoryBootstrap|ControllerBootstrap|ShakerBootstrap)$' .
```

TestControllerBootstrap exports the actual Bifrost controller in full
and sliced modes from each host. A fresh VM initializes each emitted
kernel, checks the ordered module inventory against `testdata/controller.modules`,
loads every listed file and checks routing, hexadecimal flag parsing, three
parity outcomes, median calculation and two verdicts. Generated user
code must also agree with the release input under lexical renaming.

TestShakerBootstrap exports the composed Yggdrasil engine on the same
hosts in both modes. Each engine must match the release source's
compiled KLambda under lexical renaming, then shake Fibonacci in a
fresh VM. All second-generation artifacts must match byte for byte.
A separate VM executes those artifacts. These probes exercise the Shen
controllers independently of the release launchers.

TestSavedImageParity requires four distinct external launchers, the embedded worker
and a separately built Go-free Yggdrasil image. Each produces full and
sliced Fibonacci artifacts. Within each mode the kernels and both
manifests must match byte for byte. Bifrost compares the user code with
lexical binding information. A fresh Shen/Go process then loads each
emitted kernel, runs its initializer and evaluates the user KLambda.
It checks both the program's own output (6765) and a separate call (55).
The verifier does not install the host's accelerated kernel functions.
This is execution evidence for Fibonacci. The worker and independent
execution process share the Shen/Go VM implementation.


Set BIFROST_EXTRA_HOSTS to a space-separated list of additional environment
variable names, such as BIFROST_SHEN_CL. Each must hold an absolute path
to a distinct executable. Missing paths and unsuccessful exports fail the test.
For Julia, set BIFROST_EXTRA_HOSTS=BIFROST_SHEN_JULIA and run each
test separately to keep the per-test deadline independent. Set
`-timeout 70m` for TestShakerBootstrap with Julia. The test gives the
Julia worker 30 minutes for each self-export. The POSIX launcher uses
YGGDRASIL_LONG_HOST=self for a slightly shorter child deadline.

TestMemoryBootstrap compares the in-memory compiler in the pinned saved
image with the original external bootstrap on JIT. Each build starts in
its own source directory. The test covers the application's self-export
and every top-level test source, including a multi-file load and the
expected initialization-order refusal. Successful exports must have
valid user records and nonempty files. The test compares the kernel and
both manifests byte for byte and normalizes lexical bindings in each
user module. It does not execute every program in this corpus.

The test builds the original external compiler with Yggdrasil's
scripts/build-reference.sh overlay. Each source starts with a sentinel
in its sibling .kl file. The test requires the original compiler to
replace the sentinel and the composed compiler to preserve it. This
also detects an accidentally shared compiler in the two comparisons.

### Independent stage-2 replay

Run `qualification/replay-swift.sh` with absolute paths in
`BIFROST_SHEN_SWIFT` (release build of pyrex41/shen-swift at
216346c9ae08e6bd3678dbeb3a6ba8db33e72c1c), `BIFROST_YGGDRASIL_DIR`
(the pinned checkout) and `BIFROST_YGGDRASIL_IMAGE` (its bare image).
The image generates both full and sliced KLambda. Swift boots each emitted
kernel, executes eleven controller assertions and uses the exported shaker
to compile Fibonacci. It then boots each resulting Fibonacci kernel and
executes its program. The test compares stdout and both downstream trees.
The test appends only KLambda entry calls and assertions to user code.
It does not need Go or a preloaded Shen/Go kernel.
