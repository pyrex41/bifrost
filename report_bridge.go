package main

import (
	"fmt"
	"github.com/pyrex41/shen-go/kl"
	"strconv"
	"strings"
)

// shenReportStats keeps summary policy in the Shen controller while preserving
// the Go report's JSON and Markdown schemas. The host supplies only numbers.
func shenReportStats(xs []float64) (median, lo, hi float64) {
	items := make([]kl.Obj, len(xs))
	for i, x := range xs {
		items[i] = kl.MakeNumber(x)
	}
	result := shenCall("bf.report.stats", listObjects(items))
	values := kl.ListToSlice(result)
	if len(values) != 3 {
		panic("Shen controller: bf.report.stats returned malformed result")
	}
	return kl.GetNumber(values[0]), kl.GetNumber(values[1]), kl.GetNumber(values[2])
}

func benchmarkCommands(source, image string, samples, iterations int, duration string) [][]string {
	raw := shenCall("bf.report.commands", kl.MakeString(source), kl.MakeString(image), kl.MakeString(strconv.Itoa(samples)), kl.MakeString(strconv.Itoa(iterations)), kl.MakeString(duration))
	var result [][]string
	for _, step := range kl.ListToSlice(raw) {
		result = append(result, stringList(step))
	}
	return result
}

func validJoy(sample joyBenchLine, iterations int) bool {
	return shenCall("bf.report.valid-sample", kl.MakeNumber(sample.NSPerOp), kl.MakeNumber(sample.StepsPerOp), kl.MakeNumber(float64(sample.Iterations)), kl.MakeNumber(float64(iterations))) == kl.True
}

func goSampleFields(text string) []string {
	var lines []kl.Obj
	for _, line := range strings.Split(text, "\n") {
		lines = append(lines, shenStrings(strings.Fields(line)))
	}
	return stringList(shenCall("bf.report.go-samples", listObjects(lines)))
}

func renderBenchMarkdown(r benchReport) string {
	jmed, jlo, jhi := shenReportStats(r.ShenJoyNS)
	gmed, glo, ghi := shenReportStats(r.ShenGoNS)
	speed := kl.ListToSlice(shenCall("bf.report.speed", kl.MakeNumber(jmed), kl.MakeNumber(gmed)))
	comparison := shenCall("bf.report.comparison", speed[0], kl.MakeString(fmt.Sprintf("%.2f", kl.GetNumber(speed[1]))), speed[2])
	meta := shenStrings([]string{r.GeneratedUTC, r.Machine, r.Platform, shortRev(r.ShenJoyRev), shortRev(r.ShenGoRev), r.GoVersion, r.ImageSHA, strconv.Itoa(r.Samples), strconv.Itoa(r.iterations), r.duration})
	num := func(n float64) string { return strconv.FormatFloat(n, 'f', 0, 64) }
	joy := shenStrings([]string{num(jmed), num(jlo), num(jhi), formatSamples(r.ShenJoyNS), num(r.ShenJoySteps)})
	goVM := shenStrings([]string{num(gmed), num(glo), num(ghi), formatSamples(r.ShenGoNS)})
	return kl.GetString(shenCall("bf.report.markdown", meta, joy, goVM, comparison))
}
