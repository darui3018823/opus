package kernels

import (
	"math"
	"math/rand"
	"slices"
	"testing"
)

func TestUp2HQMatchesReference(t *testing.T) { runTrials(t, 124, 3000, checkUp2HQ) }

// up2HQReference is silk_resampler_private_up2_HQ in int32 arithmetic.
func up2HQReference(dst, in []int16, s *[6]int32) {
	coefs := [2][3]int16{{1746, 14986, 39083 - 65536}, {6854, 25769, 55542 - 65536}}
	for k, v := range in {
		for c := range coefs {
			u, st := int32(v)<<10, s[3*c:3*c+3]
			for j, coef := range coefs[c] {
				y := u - st[j]
				x := smulwb(y, coef)
				if j == 2 {
					x += y
				}
				u, st[j] = st[j]+x, u+x
			}
			dst[2*k+c] = sat16(((u >> 9) + 1) >> 1)
		}
	}
}

func checkUp2HQ(t *testing.T, r *rand.Rand, trial int) {
	var gotS, wantS [6]int32
	// Loud input of the filter's worst patterns first, to reach large states.
	for block := 0; block < 3; block++ {
		in := make([]int16, r.Intn(170))
		for i := range in {
			switch trial % 4 {
			case 0:
				in[i] = randInt16(r, true)
			case 1:
				in[i] = math.MaxInt16
			case 2:
				in[i] = [2]int16{math.MinInt16, math.MaxInt16}[i&1]
			default:
				in[i] = randInt16(r, false)
			}
		}
		got, want := make([]int16, 2*len(in)+1), make([]int16, 2*len(in)+1)
		got[2*len(in)], want[2*len(in)] = 7, 7
		Up2HQ(got, in, &gotS)
		up2HQReference(want, in, &wantS)
		if !slices.Equal(got, want) || gotS != wantS {
			t.Fatalf("trial %d block %d: n %d state got %v want %v", trial, block, len(in), gotS, wantS)
		}
	}
}

func BenchmarkUp2HQ(b *testing.B) {
	in, dst := make([]int16, 160), make([]int16, 320)
	r := rand.New(rand.NewSource(125))
	for i := range in {
		in[i] = randInt16(r, false)
	}
	var s [6]int32
	b.Run(Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			Up2HQ(dst, in, &s)
		}
	})
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			up2HQGeneric(dst, in, &s)
		}
	})
	b.Run("reference", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			up2HQReference(dst, in, &s)
		}
	})
}

func TestUp2HQ2MatchesReference(t *testing.T) { runTrials(t, 126, 2000, checkUp2HQ2) }

func checkUp2HQ2(t *testing.T, r *rand.Rand, trial int) {
	var gotS0, gotS1, wantS0, wantS1 [6]int32
	for block := 0; block < 3; block++ {
		n := r.Intn(170)
		in0, in1 := make([]int16, n), make([]int16, n)
		for i := range in0 {
			switch trial % 4 {
			case 0:
				in0[i] = randInt16(r, true)
				in1[i] = randInt16(r, false)
			case 1:
				in0[i] = math.MaxInt16
				in1[i] = math.MinInt16
			case 2:
				in0[i] = [2]int16{math.MinInt16, math.MaxInt16}[i&1]
				in1[i] = [2]int16{math.MaxInt16, math.MinInt16}[i&1]
			default:
				in0[i] = randInt16(r, false)
				in1[i] = randInt16(r, true)
			}
		}
		got0, got1 := make([]int16, 2*n+1), make([]int16, 2*n+1)
		want0, want1 := make([]int16, 2*n+1), make([]int16, 2*n+1)
		got0[2*n], got1[2*n], want0[2*n], want1[2*n] = 7, 9, 7, 9
		Up2HQ2(got0, got1, in0, in1, &gotS0, &gotS1)
		up2HQReference(want0, in0, &wantS0)
		up2HQReference(want1, in1, &wantS1)
		if !slices.Equal(got0, want0) || !slices.Equal(got1, want1) || gotS0 != wantS0 || gotS1 != wantS1 {
			t.Fatalf("trial %d block %d: n %d state0 got %v want %v state1 got %v want %v",
				trial, block, n, gotS0, wantS0, gotS1, wantS1)
		}
	}
}

func BenchmarkUp2HQ2(b *testing.B) {
	in0, in1 := make([]int16, 160), make([]int16, 160)
	dst0, dst1 := make([]int16, 320), make([]int16, 320)
	r := rand.New(rand.NewSource(127))
	for i := range in0 {
		in0[i] = randInt16(r, false)
		in1[i] = randInt16(r, false)
	}
	var s0, s1 [6]int32
	b.Run("Up2HQ2/"+Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			Up2HQ2(dst0, dst1, in0, in1, &s0, &s1)
		}
	})
	b.Run("2xUp2HQ/"+Features(), func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			Up2HQ(dst0, in0, &s0)
			Up2HQ(dst1, in1, &s1)
		}
	})
}
