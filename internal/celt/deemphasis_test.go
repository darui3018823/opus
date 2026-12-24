package celt

import (
	"math/rand"
	"testing"
)

// TestDeemphasisMatchesLibopusFloat checks emitFrame, for every channel count,
// downsampling and accumulation mode, against libopus's deemphasis() in float32
// operation order.
func TestDeemphasisMatchesLibopusFloat(t *testing.T) {
	const (
		n         = 120
		coef      = float32(0.850006103515625)
		verySmall = float32(1e-30)
	)
	for _, channels := range []int{1, 2} {
		for _, downsample := range []int{1, 2, 3, 4, 6} {
			for _, accum := range []bool{false, true} {
				d, err := NewDecoder(n, 48000, channels)
				if err != nil {
					t.Fatalf("NewDecoder: %v", err)
				}
				d.SetDownsample(downsample)
				d.SetAccumulate(accum)
				r := rand.New(rand.NewSource(3))
				var mem [2]float32
				for frame := 0; frame < 40; frame++ {
					want := make([]float32, n/downsample*channels)
					for c := 0; c < channels; c++ {
						x := d.postFilter[c].frame(n)[:n]
						for i := range x {
							x[i] = float32(r.NormFloat64() * 10000)
							y := x[i] + verySmall
							y += mem[c]
							if accum && downsample == 1 {
								y = x[i] + mem[c]
								y += verySmall
							}
							mem[c] = coef * y
							if i%downsample == 0 {
								want[i/downsample*channels+c] = y * (1.0 / 32768)
							}
						}
						d.postFilter[c].advance(n)
					}
					got := d.emitFrame(n)
					if len(got) != len(want) {
						t.Fatalf("length %d, want %d", len(got), len(want))
					}
					for i := range want {
						if got[i] != want[i] {
							t.Fatalf("ch %d down %d accum %v frame %d: [%d] = %g, want %g", channels, downsample, accum, frame, i, got[i], want[i])
						}
					}
					for c := 0; c < channels; c++ {
						if d.preemphMem[c] != mem[c] {
							t.Fatalf("channel %d memory = %g, want %g", c, d.preemphMem[c], mem[c])
						}
					}
				}
			}
		}
	}
}
