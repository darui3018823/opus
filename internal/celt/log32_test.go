package celt

import (
	"math"
	"testing"
)

// TestScaledLog32MatchesMathLog compares the fast path with math.Log over a
// stride of all positive float32 values. (A stride of 1 passes as well.)
func TestScaledLog32MatchesMathLog(t *testing.T) {
	stride := uint32(1009)
	if testing.Short() {
		stride = 20011
	}
	for _, k := range []float64{1, 1.442695040888963387} {
		check := func(b uint32) {
			x := math.Float32frombits(b)
			got, want := scaledLog32(k, x), float32(k*math.Log(float64(x)))
			if math.Float32bits(got) != math.Float32bits(want) && !(got != got && want != want) {
				t.Fatalf("k %v x %v (%#x): got %v, want %v", k, x, b, got, want)
			}
		}
		for b := uint32(0); b < 0x7f800000; b += stride {
			check(b)
		}
		for d := uint32(0); d < 2000; d++ {
			check(0x3f800000 - d)
			check(0x3f800000 + d)
		}
		for _, b := range []uint32{0x7f7fffff, 0x7f800000, 0x7fc00000, 0x80000000, 0xbf800000, 0x007fffff, 0x00800000} {
			check(b)
		}
	}
}

func TestBandAmplitudesMatchOneBandAtATime(t *testing.T) {
	seed := uint32(1)
	for lm := 0; lm <= 3; lm++ {
		for ch := 1; ch <= 2; ch++ {
			coeffs := make([][]float32, ch)
			for c := range coeffs {
				coeffs[c] = make([]float32, 120<<uint(lm))
				for i := range coeffs[c] {
					seed = celtLCGRand(seed)
					coeffs[c][i] = float32(int32(seed)) / float32(int32(1)<<(seed%31))
				}
			}
			var amp [2][NumBands48000]float32
			bandAmplitudes(&amp, coeffs, lm)
			for c := range coeffs {
				for i := 0; i < NumBands48000; i++ {
					var sum float32
					for _, v := range coeffs[c][int(EBands48000[i])<<uint(lm) : int(EBands48000[i+1])<<uint(lm)] {
						sum += float32(v * v)
					}
					if want := float32(math.Sqrt(float64(float32(1e-27) + sum))); amp[c][i] != want {
						t.Fatalf("lm %d channel %d band %d: got %v, want %v", lm, c, i, amp[c][i], want)
					}
				}
			}
		}
	}
}
