package celt

import (
	"bytes"
	"math"
	"math/rand"
	"slices"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

// TestThetaMemoMatchesFullSecondPass compares the theta RDO with one whose
// second pass derives every angle and pulse vector again.
func TestThetaMemoMatchesFullSecondPass(t *testing.T) {
	r := rand.New(rand.NewSource(9))
	shared, plain := new(quantAllBandsScratch), new(quantAllBandsScratch)
	plain.noMemo = true
	for trial := range 1500 {
		lm := r.Intn(4)
		short := r.Intn(2) == 0
		frame := int(EBands48000[NumBands48000]) << lm
		intensity := r.Intn(NumBands48000 + 1)
		size := 20 + r.Intn(500)
		spread := r.Intn(4)

		x := make([]float32, 2*frame)
		bandE := make([]float64, 2*NumBands48000)
		tfRes := make([]int, NumBands48000)
		pulses := make([]int, NumBands48000)
		for i := range NumBands48000 {
			lo, hi := int(EBands48000[i])<<lm, int(EBands48000[i+1])<<lm
			corr := r.Float64()
			for c := range 2 {
				sum := 0.0
				band := x[c*frame+lo : c*frame+hi]
				for j := range band {
					v := r.NormFloat64()
					if c == 1 {
						v = corr*float64(x[lo+j]) + (1-corr)*v
					}
					band[j] = float32(v)
					sum += v * v
				}
				g := float32(1 / math.Sqrt(sum+1e-20))
				for j := range band {
					band[j] *= g
				}
				bandE[c*NumBands48000+i] = math.Exp(4 * r.NormFloat64())
			}
			tfRes[i] = max(r.Intn(4)-3+boolToInt(short)*r.Intn(lm+1), -lm)
			pulses[i] = size * 64 * (hi - lo) / frame
		}

		encode := func(qs *quantAllBandsScratch) ([]byte, uint32, []byte) {
			enc := entcode.NewEncoder(size)
			masks := make([]byte, 2*NumBands48000)
			in := slices.Clone(x)
			quantAllBandsImpl(enc, bandE, 0, NumBands48000, in[:frame], in[frame:], masks, pulses, short, spread,
				false, intensity, tfRes, size*64, 0, lm, NumBands48000, 1, false, 10, nil, qs)
			rng := enc.GetRng()
			return slices.Clone(enc.Bytes()), rng, masks
		}
		got, gotRng, gotMasks := encode(shared)
		want, wantRng, wantMasks := encode(plain)
		if !bytes.Equal(got, want) || gotRng != wantRng || !bytes.Equal(gotMasks, wantMasks) {
			t.Fatalf("trial %d (lm %d, short %v, %d bytes, intensity %d): the packets differ", trial, lm, short, size, intensity)
		}
	}
}
