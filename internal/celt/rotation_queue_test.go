package celt

import (
	"math/rand"
	"slices"
	"testing"
)

// TestRotationQueueMatchesExpRotation checks that the queue leaves every
// vector as the rotation of it alone does, whatever is paired.
func TestRotationQueueMatchesExpRotation(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var rc rotationCache
	var q rotationQueue
	lengths := []int{2, 3, 4, 8, 11, 16, 22, 44, 88, 176}
	for trial := range 3000 {
		spread := r.Intn(4)
		var got, want [][]float32
		for range r.Intn(9) {
			x := make([]float32, lengths[r.Intn(len(lengths))])
			for i := range x {
				x[i] = float32(r.NormFloat64())
			}
			w := slices.Clone(x)
			k := 1 + r.Intn(len(x))
			expRotation(w, len(w), -1, 1, k, spread, &rc)
			q.add(x, k, spread, &rc)
			got, want = append(got, x), append(want, w)
		}
		q.flush()
		for i := range got {
			if !slices.Equal(got[i], want[i]) {
				t.Fatalf("trial %d: vector %d of %d (length %d) differs", trial, i, len(got), len(got[i]))
			}
		}
	}
}
