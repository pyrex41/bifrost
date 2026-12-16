//go:build referencekernel

package main

import "embed"

const referenceKernel = true

//go:embed shen/generated/*.kl
var controllerImage embed.FS
