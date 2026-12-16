# POSIX image bundles

The optional Go-free bundle is built with the pinned Shen/JIT binary. It contains the Bifrost image, process and filesystem
adapters, launcher, bundled programs and licenses. Build it with

```sh
export BIFROST_SHEN_JIT=/path/to/shen-jit
scripts/build-posix-bundle.sh dist
(cd dist && shasum -a 256 -c checksums.txt)
scripts/verify-posix-bundle.sh dist/bifrost-posix-*.tar.gz
```

The bundle is an additional POSIX distribution path. The Go release remains
the compatibility path for platforms and adapters not included in the image.

CI verifies the dynamic JIT archive against compose/tool.lock, compares
two clean builds on the same runner, checks the archive SHA-256, runs
the extracted launcher and uploads the archive and checksums together.
The targets are Ubuntu 24.04 and macOS 15, each on x86-64 and arm64. A matching
checksum confirms file integrity when obtained from a trusted build.
Packaging needs Python 3 and shasum. Running the image needs neither.
Extract the entire directory and keep its files together.

The builder invokes the pinned host through a relative directory link in
its private workspace. This keeps the installation path out of the saved
module roots. It clears SHEN_JIT_PATH and SHEN_JIT_IMAGE to isolate the
build from local overrides. CI moves the host to a different path for
the second build and removes the link before execution. Both archives
must match on the same runner. Native libraries still depend on the SDK
and compiler used for that target.

## Provisioning the build tools

From the repository root run the following with the target set to
`linux-arm64`, `linux-x86_64`, `macos-arm64` or `macos-x86_64` on
a machine of that architecture.

```sh
tools=$(mktemp -d)/tools
sh scripts/posix-tools.sh "$tools" "$target"
export BIFROST_SHEN_JIT="$tools/jit/shen-jit"
export COMPOSE="$tools/compose/shen-compose"
```

The Intel macOS job uses checksum-pinned source archives and requires
make and a C compiler. It builds the 0.4.0 composer with Shen/JIT 0.19
for the source position reader. The application still builds with 0.16.
The other jobs fetch pinned binaries. Only the application and its runtime
resources enter the archive.

The closed builder also writes to a relative filename before moving the
executable into the requested directory. An absolute output argument made
the saved heap vary with the length of the output path. The image check
compares short and long output paths, and the packaging job varies the
temporary directory and host path together.
