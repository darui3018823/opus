package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func (b *TonalBins) fields() [][]float32 {
	return [][]float32{
		b.Angle[:], b.DAngle[:], b.D2Angle[:], b.Noisiness[:], b.Tonality[:], b.Tonality2[:],
		b.Energy[:], b.Scaled[:], b.Tonal[:], b.Noisy[:],
	}
}

func sameTonalBins(t *testing.T, stage string, trial int, a, b *TonalBins) {
	t.Helper()
	fb := b.fields()
	for k, fa := range a.fields() {
		if i := sameSlices(fa, fb[k]); i >= 0 {
			t.Fatalf("%s trial %d field %d bin %d: got %v want %v", stage, trial, k, i, fa[i], fb[k][i])
		}
	}
}

func TestTonalBinsMatchGeneric(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(91))
		var a, b TonalBins
		var re, im [480]float32
		for trial := 0; trial < 600; trial++ {
			special := trial%4 == 3
			fillFloat32(r, re[:], special)
			fillFloat32(r, im[:], special)
			if trial%8 == 0 {
				// Bins around fast_atan2f's lower limit, and exact zeros.
				for i := range re {
					re[i] *= 1e-9
					if r.Intn(4) == 0 {
						im[i] = 0
					} else {
						im[i] *= 1e-9
					}
				}
			}
			if trial%50 == 0 {
				a, b = TonalBins{}, TonalBins{} // drop the NaN history
			}
			TonalPhase(&a, &re, &im)
			tonalPhaseGeneric(&b, &re, &im)
			sameTonalBins(t, "phase", trial, &a, &b)
			if trial%5 == 4 {
				fillFloat32(r, a.Tonality[1:241], true)
				fillFloat32(r, a.Tonality2[1:241], true)
				b.Tonality, b.Tonality2 = a.Tonality, a.Tonality2
			}
			TonalEnergy(&a, &re, &im)
			tonalEnergyGeneric(&b, &re, &im)
			b.Tonal[239] = float32(b.Scaled[239] * pick(0 > b.Tonality[239], 0, b.Tonality[239]))
			sameTonalBins(t, "energy", trial, &a, &b)
		}
	})
}

func TestTonalPhaseLargeAngleAndSpecials(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		vals := []float32{
			0, float32(math.Copysign(0, -1)),
			0.5, -0.5, 1.5, -1.5, 2.5, -2.5,
			1e6, -1e6, 3e9, -3e9, 1e20, -1e20,
			float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()),
			math.Float32frombits(1), math.Float32frombits(0x80000001),
		}
		var a, b TonalBins
		var re, im [480]float32
		for i := range re {
			re[i] = float32(i%7-3) * 0.5
			im[i] = float32(i%5-2) * 0.25
		}
		for i := 1; i <= tonalLast; i++ {
			a.Angle[i] = vals[i%len(vals)]
			a.DAngle[i] = vals[(i*3)%len(vals)]
			a.D2Angle[i] = vals[(i*5)%len(vals)]
		}
		b = a
		TonalPhase(&a, &re, &im)
		tonalPhaseGeneric(&b, &re, &im)
		sameTonalBins(t, "phase-specials", 0, &a, &b)
	})
}

func TestGemmAccumMatchesGeneric(t *testing.T) { runTrials(t, 92, 500, checkGemmAccum) }

func checkGemmAccum(t *testing.T, r *rand.Rand, trial int) {
	rows, cols := 1+r.Intn(60), 1+r.Intn(40)
	if trial%2 == 0 {
		rows = []int{24, 32, 8, 2}[trial/2%4]
	}
	stride := rows + r.Intn(50)
	w := make([]int8, (cols-1)*stride+rows)
	for i := range w {
		w[i] = int8(r.Intn(256))
	}
	x, a := make([]float32, cols), make([]float32, rows+1)
	fillFloat32(r, x, trial%5 == 0)
	fillFloat32(r, a, trial%7 == 0)
	b := append([]float32(nil), a...)
	GemmAccum(a, w, rows, stride, x)
	gemmAccumGeneric(b, w, rows, stride, x, 0)
	if i := sameSlices(a, b); i >= 0 {
		t.Fatalf("trial %d rows %d cols %d: out[%d] got %v want %v", trial, rows, cols, i, a[i], b[i])
	}
}

func BenchmarkTonalPhase(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	var s TonalBins
	var re, im [480]float32
	fillFloat32(r, re[:], false)
	fillFloat32(r, im[:], false)
	b.Run("kernel", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			TonalPhase(&s, &re, &im)
		}
	})
	b.Run("generic", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			tonalPhaseGeneric(&s, &re, &im)
		}
	})
}
