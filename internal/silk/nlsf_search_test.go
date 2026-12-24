package silk

import (
	"math"
	"math/rand"
	"sort"
	"testing"
)

// TestNLSFEncodeMatchesReference checks silkNLSFEncode, which stops
// hopeless searches early, against the plain port, on targets near the
// codebook as well as far from it, where the costs overflow.
func TestNLSFEncodeMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for trial := 0; trial < 4000; trial++ {
		cb := nlsfCBWB
		if trial%2 == 0 {
			cb = nlsfCBNBMB
		}
		target := make([]int16, cb.order)
		base := r.Intn(cb.nEntries) * cb.order
		spread := []int{50, 400, 3000, 30000}[r.Intn(4)]
		for i := range target {
			v := int(cb.cb1Q8[base+i])<<7 + r.Intn(2*spread) - spread
			target[i] = int16(min(max(v, 0), math.MaxInt16))
		}
		sort.Slice(target, func(i, j int) bool { return target[i] < target[j] })
		weights := silkNLSFWeightsLaroia(target)
		if trial%5 == 0 {
			for i := range weights {
				weights[i] = int16(1 + r.Intn(math.MaxInt16))
			}
		}
		mu, survivors, signal := int32(1+r.Intn(5000)), 2+r.Intn(15), r.Intn(3)
		gotIdx, got := silkNLSFEncode(target, cb, weights, mu, survivors, signal)
		wantIdx, want := silkNLSFEncodeGeneric(target, cb, weights, mu, survivors, signal)
		if gotIdx != wantIdx {
			t.Fatalf("trial %d: stage-1 index %d, want %d", trial, gotIdx, wantIdx)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("trial %d: indices %v, want %v", trial, got, want)
			}
		}
	}
}

func TestVarQDivisorMatchesDIV32VarQ(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for trial := 0; trial < 200000; trial++ {
		a, b, q := int32(r.Uint32())>>r.Intn(31), int32(r.Uint32()>>1)>>r.Intn(30)|1, r.Intn(32)
		d := newVarQDivisor(b, q)
		if got, want := d.divide(a), silkDIV32VarQ(a, b, q); got != want {
			t.Fatalf("%d / %d in Q%d: got %d want %d", a, b, q, got, want)
		}
	}
}
