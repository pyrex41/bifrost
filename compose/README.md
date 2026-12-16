# Check a portable Shen change

From the Bifrost root, use shen-compose 0.4.0 to check both generated
programs against the original programs/fib.shen. Omit the check flag to
regenerate. The launcher has no composition dependency.

    shen-compose --config compose/compose.shen --check
    shen-compose --config compose/fault-compose.shen --check
    bifrost --suite compose/probe.json --impls shen-jit,shen-scheme,shen-wasm

Expect exit 1. Each available host should pass the instrumented control
with 6765 and fail the mutated base case with 10946. Check the participant
list. A missing host provides no evidence of agreement.
