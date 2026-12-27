package kernels

import (
	"math/rand"
	"testing"
)

func TestNLSFVQErrorsMatchesScalar(t *testing.T) { runTrials(t, 101, 400, checkNLSFVQErrors) }

func checkNLSFVQErrors(t *testing.T, r *rand.Rand, trial int) {
	order := []int{10, 16}[trial%2]
	nEntries := 1 + r.Intn(32)
	target := make([]int16, order)
	for i := range target {
		target[i] = int16(r.Intn(32768))
	}
	cb8 := make([]uint8, nEntries*order)
	cbW := make([]int16, nEntries*order)
	for i := range cb8 {
		cb8[i] = uint8(r.Intn(256))
		cbW[i] = int16(1 + r.Intn(6000))
	}
	want := make([]int64, nEntries)
	for idx := 0; idx < nEntries; idx++ {
		var sum, pred int64
		base := idx * order
		for m := order - 1; m >= 0; m-- {
			diff := int64(int32(target[m]) - (int32(cb8[base+m]) << 7))
			diffw := diff * int64(cbW[base+m])
			d := diffw - (pred >> 1)
			if d < 0 {
				d = -d
			}
			sum += d
			pred = diffw
		}
		want[idx] = sum
	}
	got := make([]int64, nEntries)
	NLSFVQErrors(got, target, cb8, cbW, order)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("trial %d order %d entry %d: got %d, want %d", trial, order, i, got[i], want[i])
		}
	}
}
