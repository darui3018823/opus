package celt

import (
	"math"
	"testing"
)

// TestDenormaliseBandsHasNoGainFloor checks that a nearly silent band keeps
// its coded energy: the float denormalise_bands of libopus scales by
// celt_exp2_db(MIN32(32.f, lg)) and has an upper limit only. One channel of a
// stereo frame can be this quiet while the other is not, and a floor on the
// gain then adds noise to it.
func TestDenormaliseBandsHasNoGainFloor(t *testing.T) {
	d, err := NewDecoderEx(960, 48000, NumBands48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	d.bandX = make([]float32, 2*d.xStride())
	// 2**lg is exact for these, so no rounding of the exponential is involved.
	for _, lg := range []int{-20, -33, -34, -40, -60, -100, 32, 40} {
		logE := make([]float64, 2*NumBands48000)
		for c := 0; c < 2; c++ {
			for i := 0; i < NumBands48000; i++ {
				logE[c*NumBands48000+i] = float64(lg) - EMean(i)
			}
			X := d.spectrum(c)
			for j := range X {
				X[j] = 0.75
			}
		}
		d.denormaliseBands(logE, 0, NumBands48000)
		want := float32(math.Ldexp(0.75, min(lg, 32)))
		for c := 0; c < 2; c++ {
			for j, got := range d.spectrum(c)[:int(EBands48000[NumBands48000])<<3] {
				if got != want {
					t.Fatalf("lg %d channel %d bin %d: %g, want %g", lg, c, j, got, want)
				}
			}
		}
	}
}
