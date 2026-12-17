package main

import (
	"context"
	"testing"
)

func TestProbeRunner(t *testing.T) {
	for _, tc := range []struct {
		script string
		ok     bool
	}{
		{"echo BIFROST-PASS sample 43.9", true},
		{"echo BIFROST-PASS sample 43.7", false},
		{"echo BIFROST-PASS sample 43.90", false},
		{"echo BIFROST-PASS other 43.9", false},
		{"echo BIFROST-PASS sample 43.9; exit 1", false},
		{"exit 0", false},
	} {
		r := probeRunner{"sh", []string{"-c", tc.script}, "43.9"}
		if err := r.run(context.Background(), "sample", "probe.shen"); (err == nil) != tc.ok {
			t.Errorf("%s got %v", tc.script, err)
		}
	}
}
