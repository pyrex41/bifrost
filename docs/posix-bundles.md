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
The archive offers two ways to run the same Shen application.

* Copy `bifrost-single` alone, optionally renaming it to `bifrost`. The
  native executable enters the Shen application directly, restoring its
  data in a fresh private directory. Release builds link the filesystem
  and process adapters into this executable. It removes the private
  tree after normal completion or a reported application error.
* Keep the directory together and use `./bifrost` to reuse the installed
  resources without extracting them on every call.

The single-file path needs an absolute, writable TMPDIR
(default /tmp) with enough free space for the application and its working
files. An abrupt termination or machine failure can leave a private
`shen-app-*` directory. The CLI and external tool requirements match the
directory image. Preserve the accompanying licenses when redistributing.
The packaging tool accepts only trusted build trees. It loads their native
adapters and captures ordinary data files up to 32 MiB each. The
composition layer in `compose/layers/pack` excludes the separate application
binary and directory launcher. It supplies the application entry point.
A nested `env` command that calls Bifrost reuses the same executable.
Self-invocation uses proc_pidpath on macOS and /proc/self/exe on Linux.

The builder invokes the pinned host through a relative directory link in
its private workspace. This keeps the installation path out of the saved
module roots. It clears SHEN_JIT_PATH and SHEN_JIT_IMAGE to isolate the
build from local overrides. CI moves the host to a different path for
the second build and removes the link before execution. Both archives
must match on the same runner. Native libraries still depend on the SDK
and compiler used for that target.

## Linking the single-file runtime

Set `SHEN_JIT_SOURCE` to the absolute path of the checksum-pinned Shen/JIT
0.16 source release, including its generated stage-zero inputs. This is
the CI configuration. It requires make and a C compiler. The builder
links the upstream filesystem and process adapters into the runtime.
Shen selects the executable as their symbol source. A shen-compose layer
excludes the two shared libraries from the embedded files. The directory
launcher still uses the shared libraries. To build offline, retain this
source archive alongside the installed compiler and composer.

Leaving the variable unset retains the binary-only build workflow.
That single file also extracts its adapters and needs a temporary directory
that permits executable mappings. A supplied archive with a different
digest fails the build.

## Provisioning the build tools

From the repository root run the following with the target set to
`linux-arm64`, `linux-x86_64`, `macos-arm64` or `macos-x86_64` on
a machine of that architecture.

```sh
tools=$(mktemp -d)/tools
sh scripts/posix-tools.sh "$tools" "$target"
export BIFROST_SHEN_JIT="$tools/jit/shen-jit"
export COMPOSE="$tools/compose/shen-compose"
export SHEN_JIT_SOURCE="$tools/jit-source.tar.gz"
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

The package build reads the shared Shen packer and the default shake
fixture from the Git commit in `shen/yggdrasil.rev`. For offline builds
set `YGGDRASIL_DIR` to a local Git repository containing that commit,
and set `COMPOSE` to the pinned composer. Without an explicit repository
the build tries the sibling checkout and then fetches the pinned commit.
The fixture is used only if the default sibling file is absent and no
`BIFROST_YGGDRASIL_DIR` is configured. Set `BIFROST_YGGDRASIL_BIN` to
the absolute path of the standalone Yggdrasil for shake parity.
