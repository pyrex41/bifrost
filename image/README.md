# Native Shen matrix runner

This Go-free build targets the built-in, non-heavy 43.7 matrix on
Shen/JIT and the pyrex41 Shen/Scheme fork. Use the dynamic Shen/JIT
0.16 release with its lib directory, a C compiler, the Scheme checkout
pinned by adapters.json and shen-compose 0.4.0 for the fault check.

```sh
export BIFROST_SHEN_JIT=/absolute/path/to/shen-jit
export BIFROST_SHEN_SCHEME=/absolute/path/to/shen-scheme
image/build.sh /tmp/bifrost-app
/tmp/bifrost-app/bifrost
/tmp/bifrost-app/bifrost int-mul recursion-fib-file
image/verify.sh
```

Keep the directory together. The shell entry point locates the trusted
installation and creates a private working directory for program files.
The Shen/JIT process module uses its upstream C adapter for subprocess
handles, pipes and signals. The Shen program supplies argv, deadlines,
output limits, normalization, judgment and reporting. The build reads
cases and adapters once, freezing their parsed JSON in the executable.
The two ports are external subjects of the comparison. Neither Go nor
shen-compose is invoked by the installed runner.

The ordered expected.txt fixture records the final verdicts of the
original cc1a376 runner on JIT 0.16 and Scheme 9aa804e. It includes the
72 cases executed on both ports, excluding ten other-kernel rows and
two heavy parity cases. The verifier requires the exact sequence, rejects
a repeated host and a missing selector, and checks the wrong Fibonacci
result produced by the fault layer. The full Go CLI remains the default
for other hosts, suites, heavy cases, report formats and other commands.
This image uses its own simple case-name selection interface.
