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
The targets are Ubuntu 24.04 x86-64 and macOS 15 arm64. A matching
checksum confirms file integrity when obtained from a trusted build.
Packaging needs Python 3 and shasum. Running the image needs neither.
Extract the entire directory and keep its files together.
