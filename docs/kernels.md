# Kernel versions

Support accumulates: a new community ShenOSKernel is added, and the ones
already supported stay. The general-purpose default remains 43.7.

| kernel | adapters |
|---|---|
| 43.9 | Shen/JIT via shen-thorn v0.1.0 and Shen/Lua |
| 43.7 (default) | every adapter |
| 43.4 | every adapter |

What ran on each: [43.7 qualification](ports-43.7.md), [43.4](ports-43.4.md).

## Choosing one

Set `SHEN_KERNEL`. Bifrost applies it to every adapter, and the ports' builds
and launchers read the same variable.

```bash
bifrost                                   # 43.7
SHEN_KERNEL=43.4 bifrost                  # 43.4
SHEN_KERNEL=43.9 bifrost eval --impl shen-jit -e '(version)'
SHEN_KERNEL=43.4 bifrost install shen-go --force
```

For the ordinary 43.9 launcher use `BIFROST_SHEN_JIT_439` or the sibling
`shen-thorn/.deps/jit/shen-jit`. The [prove command](../README.md#thorn-proofs)
selects the prepared 43.9 image independently of the matrix kernel.

An adapter without the selected kernel is skipped, with the reason.
`bifrost impls` shows each adapter's selected kernel and
`bifrost impls --versions` asks each launcher.

Some ports compile the kernel in (shen-go, shen-cl, shen-erl, shen-rust, shen-c,
ShenScript, shen-jit): after switching, reinstall with `--force`, or point the
port's `BIFROST_*` variable at a build of the other kernel. The others
(shen-lua, shen-julia, shen-swift, shen-truffle) choose at run time.

`bifrost install` asks an existing launcher for its kernel: one on another
kernel, such as an earlier release, is rebuilt at the adapter's pin. A port
without a pin is built from the checkout as it stands, so update that checkout
if install then reports the wrong kernel.

## In `adapters.json`

`kernel` is the default. `kernels` lists the others; each value is merged over
the adapter when selected, and is `{}` when the port needs nothing but the
variable. shen-go adds a build tag and shen-jit pins an older release.

To add a kernel, move each supported adapter's `kernel` to the new one, add the
old default to its `kernels`, and add the version cases in `cases/cli.json`.

The releases that support only 43.4 stay installable with `--ref`, for example
`bifrost install shen-rust --ref v0.1.2`.
