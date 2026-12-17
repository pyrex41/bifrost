package main

import (
	"fmt"
	"testing"
)

func TestGoBenchmarkParser(t *testing.T) {
	out := "BenchmarkVMSumMid-10\t  123\t 4567.5 ns/op\t 0 B/op\t 0 allocs/op\n"
	m := goSampleFields(out)
	if len(m) != 1 || m[0] != "4567.5" {
		t.Fatalf("parsed %#v", m)
	}
}

func TestMedian(t *testing.T) {
	if got, _, _ := shenReportStats([]float64{9, 1, 5}); got != 5 {
		t.Fatalf("odd median = %v", got)
	}
	if got, _, _ := shenReportStats([]float64{9, 1, 5, 3}); got != 4 {
		t.Fatalf("even median = %v", got)
	}
}

func originalBenchMarkdown(r benchReport) string {
	jmed, jlo, jhi := shenReportStats(r.ShenJoyNS)
	gmed, glo, ghi := shenReportStats(r.ShenGoNS)
	ratio := gmed / jmed
	comparison := fmt.Sprintf("shen-go is %.2fx faster than shen-joy", 1/ratio)
	if ratio >= 1 {
		comparison = fmt.Sprintf("shen-joy is %.2fx faster than shen-go", ratio)
	}
	return fmt.Sprintf(`# shen-joy vs shen-go benchmark

Measured %s on %s (%s). Revisions: shen-joy %s, shen-go %s. Go toolchain: %s. Image checksum: %s.

| Runtime | Median ns/op | Min-max ns/op | Samples |
|---|---:|---:|---:|
| shen-joy | %.0f | %.0f-%.0f | %d |
| shen-go | %.0f | %.0f-%.0f | %d |

On this run, %s for this kernel. This is one narrow VM comparison, not a claim about full Shen performance.

Raw ns/op samples: shen-joy [%s]; shen-go [%s].

## Method

The shared workload is a first-order self-tail-recursive sum from 8000 to zero; both return 32004000. It exercises calls, tail calls, locals, integer equality, addition, subtraction, and branching. shen-joy executes %.0f bytecode instructions per operation.

Parsing, image decoding, Shen kernel boot, and process startup are outside the timed regions. shen-joy loads and validates the image once, warms up, then times repeated calls to the allocation-free VM. shen-go uses its Go benchmark BenchmarkVMSumMid, which defines the KLambda function and parses the call before timing repeated Eval operations. The runtime entry APIs differ slightly, so treat the ratio as directional and reproduce it on the deployment CPU.

Reproduce from the Bifrost checkout:

~~~sh
nix run .#env -- shen-go shen-joy -- bifrost bench shen-joy-vs-shen-go --samples %d --iterations 500 --benchtime 500ms
~~~
`, r.GeneratedUTC, r.Machine, r.Platform, shortRev(r.ShenJoyRev), shortRev(r.ShenGoRev), r.GoVersion, r.ImageSHA,
		jmed, jlo, jhi, r.Samples, gmed, glo, ghi, r.Samples, comparison,
		formatSamples(r.ShenJoyNS), formatSamples(r.ShenGoNS), r.ShenJoySteps, r.Samples)
}

func TestBenchMarkdownOracle(t *testing.T) {
	r := benchReport{iterations: 500, duration: "500ms", GeneratedUTC: "today", Machine: "test", Platform: "linux/arm64", Samples: 3, ShenJoyNS: []float64{78, 65, 90}, ShenGoNS: []float64{50, 22, 30}, ShenJoySteps: 12345}
	for i := 0; i < 2; i++ {
		if got, want := renderBenchMarkdown(r), originalBenchMarkdown(r); got != want {
			t.Fatalf("report mismatch %q vs %q", got, want)
		}
		r.ShenJoyNS, r.ShenGoNS = r.ShenGoNS, r.ShenJoyNS
	}
}
