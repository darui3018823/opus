package celt

import (
	"math/rand"
	"testing"
)

// TestAllocSearchMatchesBisection compares allocLimits.search, from every
// first guess, with the bisections of libopus's clt_compute_allocation and
// interp_bits2pulses.
func TestAllocSearchMatchesBisection(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var levels [numAllocLevels]int
	for trial := range 60000 {
		lm, ch, trim := r.Intn(4), 1+r.Intn(2), r.Intn(11)
		start := 17 * r.Intn(2)
		end := start + 1 + r.Intn(NumBands48000-start)
		l := new(allocLimits)
		l.set(end, lm, ch, trim)
		offsets := make([]int, NumBands48000)
		if r.Intn(3) != 0 {
			for j := start; j < end; j++ {
				if r.Intn(4) == 0 {
					offsets[j] = r.Intn(1 + l.cap[j])
				}
			}
		}
		total := r.Intn(1 << uint(1+r.Intn(17)))

		floor := ch << 3
		sum := func(bits func(j int) int) int {
			psum, done := 0, false
			for j := end - 1; j >= start; j-- {
				if b := bits(j); b >= l.thresh[j] || done {
					done = true
					psum += min(b, l.cap[j])
				} else if b >= floor {
					psum += floor
				}
			}
			return psum
		}
		lo, hi := 1, numAllocLevels-1
		for lo <= hi {
			mid := (lo + hi) >> 1
			if sum(func(j int) int { return l.level[mid][j] + offsets[j] }) > total {
				hi = mid - 1
			} else {
				lo = mid + 1
			}
		}
		lo--
		levels[lo]++

		var bits1, bits2 [NumBands48000]int
		level, step := l.search(offsets, start, end, ch, total, 1+trial%(numAllocLevels-1), bits1[:], bits2[:])
		loF, hiF := 0, 1<<AllocSteps
		for range AllocSteps {
			mid := (loF + hiF) >> 1
			if sum(func(j int) int { return bits1[j] + mid*bits2[j]>>AllocSteps }) > total {
				hiF = mid
			} else {
				loF = mid
			}
		}
		if level != lo || step != loF {
			t.Fatalf("trial %d (lm %d ch %d trim %d bands %d-%d total %d): level %d step %d, want %d %d",
				trial, lm, ch, trim, start, end, total, level, step, lo, loF)
		}
	}
	for l, n := range levels {
		if n == 0 {
			t.Errorf("level %d never reached", l)
		}
	}
}
