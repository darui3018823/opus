package celt

import (
	"bytes"
	"math/rand"
	"slices"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

// TestCoarseEnergyFastMatchesSlow codes random frames with the counted
// passes and with quant_coarse_energy's own order of steps.
func TestCoarseEnergyFastMatchesSlow(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	fast, intraFrames := 0, 0
	const trials = 20000
	for trial := range trials {
		C, lm := 1+r.Intn(2), r.Intn(4)
		start, end := 0, 1+r.Intn(21)
		if r.Intn(4) == 0 && end > 17 {
			start = 17
		}
		const stride = 21
		eBands, old := make([]float64, C*stride), make([]float64, C*stride)
		spread := []float64{0.3, 2, 8}[r.Intn(3)]
		for i := range eBands {
			old[i] = float64(float32(-6 + 12*r.Float64()))
			eBands[i] = float64(float32(old[i] + spread*r.NormFloat64()))
			if r.Intn(40) == 0 {
				eBands[i] = -28
			}
		}
		budget := 8 * (4 + r.Intn(80))
		var enc [2]entcode.Encoder
		var olds, errs [2][]float64
		for v := range enc {
			enc[v].Reset(budget / 8)
			enc[v].Encode(1, 2, uint32(3+trial%9))
			olds[v], errs[v] = slices.Clone(old), make([]float64, len(old))
		}
		tell := enc[0].ECTell()
		if tell+3 > budget {
			continue
		}
		maxDecay := []float32{16, 3, 1}[r.Intn(3)]
		bias := int32(r.Intn(60) - 20)
		var e Encoder
		coded, fastIntra := e.coarseEnergyFast(&enc[0], start, end, eBands, olds[0], budget, errs[0], C, lm, maxDecay, bias, stride)
		if !coded {
			if !slices.Equal(olds[0], old) || slices.ContainsFunc(errs[0], func(v float64) bool { return v != 0 }) || enc[0].ECTell() != tell {
				t.Fatalf("trial %d: not coded, but the state changed", trial)
			}
			continue
		}
		fast++
		slowIntra := e.coarseEnergySlow(&enc[1], start, end, eBands, olds[1], budget, tell, errs[1], C, lm, maxDecay, bias, stride)
		if fastIntra {
			intraFrames++
		}
		if fastIntra != slowIntra || enc[0].GetRng() != enc[1].GetRng() || !slices.Equal(olds[0], olds[1]) || !slices.Equal(errs[0], errs[1]) {
			t.Fatalf("trial %d: intra %v, want %v; state or energies differ", trial, fastIntra, slowIntra)
		}
		enc[0].Flush()
		enc[1].Flush()
		if !bytes.Equal(enc[0].Bytes(), enc[1].Bytes()) {
			t.Fatalf("trial %d: different symbols", trial)
		}
	}
	t.Logf("%d of %d frames coded, %d of them intra", fast, trials, intraFrames)
	if fast < trials/4 || intraFrames < trials/50 {
		t.Errorf("only %d frames coded, %d of them intra", fast, intraFrames)
	}
}
