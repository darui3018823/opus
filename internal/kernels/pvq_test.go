package kernels

import (
	"math"
	"math/rand"
	"strconv"
	"testing"
)

// pvqPlaceReference is op_pvq_search_c's greedy loop, one scalar step per
// pulse.
func pvqPlaceReference(s *PVQSearch, n, pulses int, xy, yy float32) float32 {
	for ; pulses > 0; pulses-- {
		xy, yy = s.placeOneGeneric(n, xy, yy)
	}
	return yy
}

func checkPVQPlace(t *testing.T, x []float32, counts []int, pulses int) {
	t.Helper()
	n := len(x)
	var got, want PVQSearch
	var xy, yy float32
	for j, v := range x {
		c := float32(counts[j])
		got.X[j] = v
		got.Y[j] = 2 * c
		xy += float32(v * c)
		yy += float32(c * c)
	}
	want = got
	got.Pad(n)
	gotYY := got.Place(n, pulses, xy, yy)
	wantYY := pvqPlaceReference(&want, n, pulses, xy, yy)
	if !sameBits(gotYY, wantYY) {
		t.Fatalf("n=%d pulses=%d: yy=%v, want %v", n, pulses, gotYY, wantYY)
	}
	for j := range x {
		if !sameBits(got.Y[j], want.Y[j]) {
			t.Fatalf("n=%d pulses=%d bin %d: y=%v, want %v (x=%v)", n, pulses, j, got.Y[j], want.Y[j], x)
		}
	}
}

// pvqTestVector draws magnitudes of several kinds: Laplacian-like audio,
// coarse values with many exact ties, near ties a few ulp apart, sparse
// vectors, and special values.
func pvqTestVector(r *rand.Rand, n, kind int) []float32 {
	x := make([]float32, n)
	base := float32(r.Float64())
	var e float64
	for j := range x {
		switch kind {
		case 0:
			x[j] = float32(r.ExpFloat64())
		case 1:
			x[j] = float32(r.Intn(4)) / 4
		case 2:
			x[j] = math.Float32frombits(math.Float32bits(base) + uint32(r.Intn(6)))
		case 3:
			if r.Intn(8) == 0 {
				x[j] = float32(r.Float64())
			}
		case 4:
			x[j] = float32(math.Abs(float64(specialFloat32(r))))
		case 5:
			x[j] = []float32{0, 1, float32(math.NaN()), float32(math.Inf(1)), 1e-30, 1e-20}[r.Intn(6)]
		case 6:
			// Within a few hundred ulp: around the kernel's margin.
			x[j] = math.Float32frombits(math.Float32bits(base) + uint32(r.Intn(1200)))
		}
		e += float64(x[j]) * float64(x[j])
	}
	if kind < 4 && e > 0 {
		g := float32(1 / math.Sqrt(e))
		for j := range x {
			x[j] *= g
		}
	}
	return x
}

func TestPVQPlaceMatchesGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(1))
		for n := 1; n <= PVQMaxN; n++ {
			for trial := 0; trial < 140; trial++ {
				x := pvqTestVector(r, n, trial%7)
				counts := make([]int, n)
				if trial%3 == 0 {
					for j := range counts {
						if x[j] < 4 { // not NaN
							counts[j] = r.Intn(1 + int(8*x[j]))
						}
					}
				}
				checkPVQPlace(t, x, counts, r.Intn(n+4))
			}
		}
	})
}

func BenchmarkPVQPlace(b *testing.B) {
	for _, n := range []int{8, 12, 16, 24, 48, 144} {
		r := rand.New(rand.NewSource(1))
		x := pvqTestVector(r, n, 0)
		var s PVQSearch
		copy(s.X[:], x)
		run := func(name string, f func(*PVQSearch, int, int, float32, float32) float32) {
			b.Run(name, func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					clear(s.Y[:n])
					s.Pad(n)
					f(&s, n, 4, 0, 0)
				}
			})
		}
		run("kernel/"+strconv.Itoa(n), (*PVQSearch).Place)
		run("generic/"+strconv.Itoa(n), pvqPlaceReference)
	}
}
