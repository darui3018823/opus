package celt

import (
	"math"
	"math/rand"
	"testing"

	"github.com/darui3018823/opus/internal/kernels"
)

// tfBandMetricReference is tf_analysis's loop body as libopus runs it, with
// serial L1 sums and in-place Haar steps.
func tfBandMetricReference(x []float32, lm int, isTransient, narrow bool, bias float32) int {
	l1Metric := func(tmp []float32, LM int) float32 {
		var L1 float32
		for _, v := range tmp {
			L1 += float32(math.Abs(float64(v)))
		}
		return L1 + float32(float32(float32(LM)*bias)*L1)
	}
	tmp := append([]float32{}, x...)
	first := 0
	if isTransient {
		first = lm
	}
	bestL1 := l1Metric(tmp, first)
	bestLevel := 0
	// Check the -1 case for transients.
	if isTransient && !narrow {
		tmp1 := append([]float32{}, tmp...)
		kernels.Haar(tmp1, tmp1, 1<<uint(lm))
		if L1 := l1Metric(tmp1, lm+1); L1 < bestL1 {
			bestL1, bestLevel = L1, -1
		}
	}
	levels := lm
	if !isTransient && !narrow {
		levels++
	}
	for k := 0; k < levels; k++ {
		B := k + 1
		if isTransient {
			B = lm - k - 1
		}
		kernels.Haar(tmp, tmp, 1<<uint(k))
		if L1 := l1Metric(tmp, B); L1 < bestL1 {
			bestL1, bestLevel = L1, k+1
		}
	}
	metric := -2 * bestLevel
	if isTransient {
		metric = 2 * bestLevel
	}
	if narrow && (metric == 0 || metric == -2*lm) {
		metric--
	}
	return metric
}

func TestTFBandMetricMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var lv [tfMaxLevels][maxPVQN]float32
	for trial := 0; trial < 20000; trial++ {
		lm := 1 + r.Intn(3)
		bw := []int{1, 1, 2, 4, 6, 12, 22}[r.Intn(7)]
		x := make([]float32, bw<<uint(lm))
		for i := range x {
			switch trial % 5 {
			case 0: // equal and nearly equal levels
				x[i] = float32(r.Intn(2))
			case 1:
				if i%8 == 0 {
					x[i] = 1 + float32(r.Intn(3))*0x1p-20
				}
			case 2: // silence with a few samples
				if r.Intn(20) == 0 {
					x[i] = float32(r.NormFloat64())
				}
			default:
				x[i] = float32(r.NormFloat64())
			}
		}
		bias := float32(0.04) * max(float32(-0.25), float32(0.5)-r.Float32())
		if trial%3 == 0 {
			bias = 0
		}
		isTransient := r.Intn(2) == 0
		got := tfBandMetric32(&lv, x, len(x), lm, isTransient, bw == 1, bias)
		if want := tfBandMetricReference(x, lm, isTransient, bw == 1, bias); got != want {
			t.Fatalf("trial %d lm %d width %d transient %v: got %d want %d", trial, lm, bw, isTransient, got, want)
		}
	}
}
