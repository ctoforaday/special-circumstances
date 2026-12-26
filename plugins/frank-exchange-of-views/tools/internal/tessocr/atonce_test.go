package tessocr

import (
	"runtime"
	"testing"
)

// TestAtOnceFollowsTheCPUs: a machine with fewer than four CPUs reads that many pages at once, and one
// with more reads four.
func TestAtOnceFollowsTheCPUs(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	for cpus, want := range map[int]int{1: 1, 2: 2, 4: 4, 16: 4} {
		runtime.GOMAXPROCS(cpus)
		if got := AtOnce(); got != want {
			t.Errorf("with %d CPUs AtOnce is %d, want %d", cpus, got, want)
		}
	}
}
