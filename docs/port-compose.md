# Opting into kernel composition

A port opts in by committing a file named `bifrost-port.json` to its root.
No Bifrost registry entry or Bifrost runtime dependency is needed. Use the
standard Bifrost CLI (the standalone Shen image does not implement these
commands), shen-compose 0.4.0 on PATH or via COMPOSE, and trusted, already
verified ShenOSKernel source trees containing VERSION. Keep existing archive
pins and checksum verification in your build.

## Contract v1

For example, a port that shares a reader layer and adds its own changes can use

```json
{
  "schema": 1,
  "name": "my-port",
  "groups": [
    {
      "source": "sources",
      "files": ["reader.shen"],
      "layers": ["shared:reader", "port/reader"],
      "only_changed": true,
      "reindent": false
    }
  ]
}
```

Each group selects a directory relative to the kernel root and an ordered
list of input basenames. Layers are directories containing shen-compose
manifests. Paths are relative to the port, except that `shared:reader`
resolves to `--shared DIR` plus `reader`. Pin that shared checkout alongside
the compiler. Layers apply in the order declared. Both optional switches
default to false. Use only_changed for override fragments, or leave it off
for full sources. Output is flat under OUT/NAME, so file names must be
unique across groups. Consume files in manifest order when order matters.

## Upgrading

```sh
set -e
bifrost kernel review --previous kernels/43.7 --kernel kernels/43.9 --shared common ports/my-port
bifrost kernel compose --kernel kernels/43.9 --shared common --out candidate ports/my-port
bifrost kernel check --kernel kernels/43.9 --shared common --out candidate ports/my-port
```

Pass multiple port directories after the flags to process them together.
Review runs --review-against and returns nonzero for affected definitions
or failed edits. Review diagnostics before accepting an upstream change.
Compose stages each port separately and requires a fresh destination.
Check recomposes in temporary storage and compares inventory and bytes.
Failures in one port do not prevent checking the others. Any failure makes
the command exit nonzero. Existing port sources are never patched.

The port compiles the resulting Shen or translates it to KLambda with its
own bootstrap. Run the resulting executable's version probe and Bifrost
matrix before updating supported kernel versions. A clean review does
not certify behavior, native primitives, or a new kernel release.

## Running an upgrade probe

A port can use insert-after to anchor checks to upstream definitions and
only_changed to emit one runnable Shen file. Review will flag edits to the
anchors. For these profiles, check can also run the recomposed file after
verifying its bytes. For example, from the Shen/Go checkout use

```sh
bifrost kernel check --kernel "$CANDIDATE" --out "$out" --runner ./shen --runner-arg script .
```

Bifrost invokes the supplied executable directly, appending the generated
file path after any repeated --runner-arg values. Use a trusted runner
and trusted layers. The process must exit successfully and print an exact
line `BIFROST-PASS NAME VERSION` on stdout. Use the profile name and the
running kernel's (version) in the probe. Bifrost compares that value to
the candidate VERSION. A reference interpreter can test several profiles
in one invocation. That result applies only to the interpreter used.
The runner does not install a kernel or change build defaults.

## Existing ports

For shen-wasm, from its checkout after the normal bootstrap and compose:fetch

```sh
out=$(mktemp -d)
bifrost kernel compose --kernel vendor/shen-43.9 --out "$out" .
BIFROST_COMPOSED="$out/shen-wasm" npm run test:evaluator-compose
```

Use compose:evaluator in place of test:evaluator-compose to regenerate
the checked-in bootstrap inputs. The ordinary Wasm path reads the same
manifest and works without Bifrost.

For Shen/JIT v0.20, copy the [example manifest](../examples/port-compose/shen-jit/bifrost-port.json)
to a scratch checkout of the port. It describes the launcher followed by
the thirteen kernel inputs in Makefile order. This example exercises source
generation only. Shen/JIT's own build still drives compilation.
