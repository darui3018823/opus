package silk

import (
	"math/rand"
	"slices"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

// TestEncodePulsesRoundTrip codes pulses of all sizes, also those that need
// scaling down, and a frame that does not fill its last block.
func TestEncodePulsesRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(92))
	d, err := NewDecoder(16000, 1)
	if err != nil {
		t.Fatal(err)
	}
	for trial := range 2000 {
		n := []int{80, 120, 160, 240, 320}[r.Intn(5)]
		e := &Encoder{frameSize: n}
		pulses := make([]int16, n)
		size := 1 + r.Intn([]int{1, 3, 10, 40, 1000}[r.Intn(5)])
		for i := range pulses {
			if r.Intn(4) == 0 {
				pulses[i] = int16(r.Intn(2*size+1) - size)
			}
		}
		signalType, quantOffset := r.Intn(3), r.Intn(2)
		enc := entcode.NewEncoder(16384)
		e.encodePulses(enc, pulses, signalType, quantOffset)
		rng := enc.GetRng()
		enc.Flush()
		dec := entcode.NewDecoder(enc.Bytes())
		if got := d.decodePulses(dec, signalType, quantOffset, n); !slices.Equal(got, pulses) {
			t.Fatalf("trial %d: decoded %v, want %v", trial, got, pulses)
		}
		if dec.GetRng() != rng {
			t.Fatalf("trial %d: final ranges differ", trial)
		}
	}
}

func TestSelectPulseRateLevel(t *testing.T) {
	r := rand.New(rand.NewSource(93))
	for range 2000 {
		blocks := make([]pulseBlock, 1+r.Intn(20))
		for i := range blocks {
			blocks[i].sum, blocks[i].nLShifts = r.Int31n(silkMaxPulses+1), max(0, r.Intn(6)-4)
		}
		for row := range silkRateLevelsBitsQ5 {
			best, bestBits := 0, int32(1<<30)
			for level, bits := range silkRateLevelsBitsQ5[row] {
				for i := range blocks {
					s := blocks[i].sum
					if blocks[i].nLShifts > 0 {
						s = silkMaxPulses + 1
					}
					bits += silkPulsesPerBlockBitsQ5[level][s]
				}
				if bits < bestBits {
					best, bestBits = level, bits
				}
			}
			if got := selectPulseRateLevel(row, blocks); got != best {
				t.Fatalf("level %d, want %d", got, best)
			}
		}
	}
}
