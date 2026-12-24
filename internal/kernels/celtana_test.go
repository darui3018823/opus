package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestCountBelowMatchesDefinition(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(91))
		for trial := 0; trial < 500; trial++ {
			x := make([]float32, r.Intn(200))
			fillFloat32(r, x, trial%3 == 0)
			scale := float32(r.Intn(180))
			if trial%3 == 1 {
				scale = float32(math.Exp(r.NormFloat64() * 4))
			}
			var want [3]int
			for _, v := range x {
				e := float32(v*v) * scale
				for k, limit := range []float32{0.25, 0.0625, 0.015625} {
					if e < limit {
						want[k]++
					}
				}
			}
			if got := CountBelow(x, scale); got != want {
				t.Fatalf("trial %d n %d: got %v want %v", trial, len(x), got, want)
			}
		}
	})
}

func TestDownmixClampMatchesDefinition(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(92))
		for trial := 0; trial < 400; trial++ {
			channels := 1 + trial%2
			n := r.Intn(100)
			src := make([]float64, n*channels)
			for i := range src {
				src[i] = r.NormFloat64() * []float64{0.3, 1.5}[trial/2%2]
				if r.Intn(10) == 0 {
					src[i] = []float64{0, math.Copysign(0, -1), math.NaN(), math.Inf(1), math.Inf(-1), 1e300, 1e-300, 2, -2}[r.Intn(9)]
				}
			}
			got, want := make([]float32, n+1), make([]float32, n+1)
			for i := range want[:n] {
				v := float32(src[channels*i]) * 32768
				if channels == 2 {
					v += float32(float32(src[2*i+1]) * 32768)
				}
				switch {
				case v < -65536:
					v = -65536
				case v > 65536:
					v = 65536
				case v != v:
					v = 0
				}
				if channels == 2 {
					v = float32(0.5) * v
				}
				want[i] = v
			}
			DownmixClamp(got[:n], src, channels == 2)
			if i := sameSlices(got, want); i >= 0 {
				t.Fatalf("trial %d: sample %d is %v, want %v", trial, i, got[i], want[i])
			}
		}
	})
}

func TestPVQLoadAndPulses(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(93))
		for trial := 0; trial < 1000; trial++ {
			n := 1 + r.Intn(PVQMaxN)
			x := make([]float32, n)
			fillFloat32(r, x, trial%2 == 0)
			var s PVQSearch
			for j := range s.X {
				s.X[j], s.Y[j] = 5, 6
			}
			s.Load(x)
			for j := 0; j < (n+7)&^7; j++ {
				wx, wy := float32(0), float32(math.Inf(1))
				if j < n {
					wx, wy = x[j], 0
					if wx < 0 {
						wx = -wx
					}
				}
				if !sameBits(s.X[j], wx) || !sameBits(s.Y[j], wy) {
					t.Fatalf("n %d lane %d: %v over %v, want %v over %v", n, j, s.X[j], s.Y[j], wx, wy)
				}
			}
			iy := make([]int32, n+1)
			iy[n] = 77
			for j := range x {
				s.Y[j] = float32(2 * r.Intn(300))
			}
			s.Pulses(iy[:n])
			for j, v := range x {
				want := int32(s.Y[j]) / 2
				if v < 0 {
					want = -want
				}
				if iy[j] != want {
					t.Fatalf("n %d: pulse %d is %d, want %d", n, j, iy[j], want)
				}
			}
			if iy[n] != 77 {
				t.Fatal("wrote past the end")
			}
		}
	})
}

// fftFirst4Reference is the scalar code of the stage: kf_bfly4 for m == 1.
func fftFirst4Reference(f []float32) {
	for ; len(f) > 0; f = f[8:] {
		type c struct{ r, i float32 }
		var a [4]c
		for k := range a {
			a[k] = c{f[2*k], f[2*k+1]}
		}
		s0 := c{a[0].r - a[2].r, a[0].i - a[2].i}
		a[0] = c{a[0].r + a[2].r, a[0].i + a[2].i}
		s1 := c{a[1].r + a[3].r, a[1].i + a[3].i}
		a[2] = c{a[0].r - s1.r, a[0].i - s1.i}
		a[0] = c{a[0].r + s1.r, a[0].i + s1.i}
		s1 = c{a[1].r - a[3].r, a[1].i - a[3].i}
		a[1] = c{s0.r + s1.i, s0.i - s1.r}
		a[3] = c{s0.r - s1.i, s0.i + s1.r}
		for k := range a {
			f[2*k], f[2*k+1] = a[k].r, a[k].i
		}
	}
}

func fftRadix2Reference(f []float32) {
	const tw = float32(0.7071067812)
	for ; len(f) > 0; f = f[16:] {
		a, b := f[:8], f[8:16]
		t := [8]float32{0: b[0], 1: b[1], 2: (b[2] + b[3]) * tw, 3: (b[3] - b[2]) * tw,
			4: b[5], 5: -b[4], 6: (b[7] - b[6]) * tw, 7: -(b[7] + b[6]) * tw}
		for i := range t {
			a[i], b[i] = a[i]+t[i], a[i]-t[i]
		}
	}
}

func TestFFTSmallStagesMatchReference(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(94))
		for trial := 0; trial < 600; trial++ {
			groups, size := r.Intn(40), 8+8*(trial%2)
			got := make([]float32, groups*size+1)
			fillFloat32(r, got, trial%4 >= 2)
			want := append([]float32(nil), got...)
			if size == 8 {
				FFTFirst4(got, groups)
				fftFirst4Reference(want[:groups*size])
			} else {
				FFTRadix2(got, groups)
				fftRadix2Reference(want[:groups*size])
			}
			if i := sameSlices(got, want); i >= 0 {
				t.Fatalf("size %d groups %d: float %d is %v, want %v", size, groups, i, got[i], want[i])
			}
		}
	})
}
