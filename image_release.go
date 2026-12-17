//go:build !referencekernel

package main

import "embed"

const referenceKernel = false

//go:embed shen/generated/startup.kl shen/generated/options.kl shen/generated/cli.kl shen/generated/install.kl shen/generated/judge.kl shen/generated/markdown.kl shen/generated/matrix.kl shen/generated/normalize.kl shen/generated/report.kl shen/generated/scope.kl
var controllerImage embed.FS
