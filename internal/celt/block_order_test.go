package celt

import (
	"math/rand"
	"slices"
	"testing"
)

// TestBlockOrderMatchesHadamard compares the reordering tables of every band
// with the loops of libopus's deinterleave_hadamard and interleave_hadamard.
func TestBlockOrderMatchesHadamard(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for lm := range 4 {
		for band := range NumBands48000 {
			n := int(EBands48000[band+1]-EBands48000[band]) << lm
			for stride := 2; stride <= 16 && n%stride == 0; stride *= 2 {
				for hadamard := range 2 {
					n0 := n / stride
					x := make([]float32, n)
					for i := range x {
						x[i] = r.Float32()
					}
					split, merged := make([]float32, n), make([]float32, n)
					for i := range stride {
						block := i
						if hadamard != 0 {
							block = orderyTable[stride-2+i]
						}
						for j := range n0 {
							split[block*n0+j] = x[j*stride+i]
							merged[j*stride+i] = x[block*n0+j]
						}
					}
					got := make([]float32, n)
					if deinterleaveHadamard(got, x, n0, stride, hadamard); !slices.Equal(got, split) {
						t.Fatalf("lm %d band %d stride %d hadamard %d: deinterleave differs", lm, band, stride, hadamard)
					}
					if interleaveHadamard(got, x, n0, stride, hadamard); !slices.Equal(got, merged) {
						t.Fatalf("lm %d band %d stride %d hadamard %d: interleave differs", lm, band, stride, hadamard)
					}
				}
			}
		}
	}
}
