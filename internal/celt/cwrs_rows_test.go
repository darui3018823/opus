package celt

import (
	"math/rand"
	"slices"
	"testing"
)

// TestCWRSRowsMatchWide compares the table-driven index coders with the
// general ones on every codebook of at most 2^32-1 vectors that CELT's band
// sizes and pulse counts can ask for.
func TestCWRSRowsMatchWide(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	books := 0
	for n := 2; n <= maxPVQN; n++ {
		for k := 1; k <= 128; k++ {
			v := cwrsV(n, k)
			if v >= cwrsMax {
				if got := pvqV(n, k); got != uint32(cwrsMax) {
					t.Fatalf("pvqV(%d,%d) = %d, want saturation", n, k, got)
				}
				break
			}
			if got := pvqV(n, k); uint64(got) != v {
				t.Fatalf("pvqV(%d,%d) = %d, want %d", n, k, got, v)
			}
			if !pvqURowsCover(n, k) {
				t.Fatalf("pvqURows does not cover n=%d k=%d", n, k)
			}
			books++
			for trial := 0; trial < 40; trial++ {
				idx := uint32(r.Int63n(int64(v)))
				switch trial {
				case 0:
					idx = 0
				case 1:
					idx = uint32(v - 1)
				}
				want := cwrsiWide(make([]int32, n), n, k, idx)
				got := make([]int32, n)
				for j := range got {
					got[j] = 99
				}
				yy := cwrsiRows(got, k, idx)
				if !slices.Equal(got, want) {
					t.Fatalf("n=%d k=%d idx=%d: %v, want %v", n, k, idx, got, want)
				}
				var wantYY int32
				for _, y := range want {
					wantYY += y * y
				}
				if yy != wantYY {
					t.Fatalf("n=%d k=%d idx=%d: yy=%d, want %d", n, k, idx, yy, wantYY)
				}
				if back := icwrsRows(got, k); back != idx || icwrsWide(n, k, got) != idx {
					t.Fatalf("n=%d k=%d: index %d came back as %d", n, k, idx, back)
				}
			}
		}
	}
	t.Logf("%d codebooks", books)
}
