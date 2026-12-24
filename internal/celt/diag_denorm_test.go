package celt

import (
	"fmt"
	"math"

	"github.com/darui3018823/opus/internal/entcode"
)

func applyFineEnergyLogE(dec *entcode.Decoder, logE []float64, numBands, channels int, eBits []int) {
	for i := 0; i < numBands; i++ {
		fb := eBits[i]
		if fb <= 0 {
			continue
		}
		for c := 0; c < channels; c++ {
			q2 := int(dec.DecodeBits(uint(fb)))
			offset := (float64(q2)+0.5)/float64(int(1)<<fb) - 0.5
			logE[c*numBands+i] += offset
		}
	}
}

func applyFinalFineEnergyLogE(dec *entcode.Decoder, logE []float64, numBands, channels int, eBits, finePriority []int, bitsLeft int) {
	for prio := 0; prio < 2; prio++ {
		for i := 0; i < numBands && bitsLeft >= channels; i++ {
			if eBits[i] >= MaxFineEnergy || finePriority[i] != prio {
				continue
			}
			for c := 0; c < channels; c++ {
				q2 := int(dec.DecodeBits(1))
				offset := (float64(q2) - 0.5) * math.Exp2(float64(-eBits[i]-1))
				logE[c*numBands+i] += offset
				bitsLeft--
			}
		}
	}
}

// denormalizedMDCT scales each band of the channels in X, frameLen
// coefficients apart, by its decoded amplitude.
func denormalizedMDCT(frameLen, numBands, channels, lm int, X []float32, logE []float64) [][]float64 {
	M := 1 << uint(lm)
	out := make([][]float64, channels)
	for c := range out {
		out[c] = make([]float64, frameLen)
		for i := 0; i < numBands; i++ {
			g := float32(logEAmplitude(logE[c*numBands+i], i))
			for j := M * int(EBands48000[i]); j < M*int(EBands48000[i+1]); j++ {
				out[c][j] = float64(X[c*frameLen+j] * g)
			}
		}
	}
	return out
}

func logEAmplitude(meanSubtractedLogE float64, band int) float64 {
	return math.Exp2(meanSubtractedLogE + EMean(band))
}

func dumpDenormalizedMDCT(coeffs [][]float64, numBands, lm int) {
	M := 1 << uint(lm)
	for c := range coeffs {
		for i := 0; i < numBands; i++ {
			n := M * int(EBands48000[i+1]-EBands48000[i])
			start := M * int(EBands48000[i])
			fmt.Printf("[XD] ch=%d band=%d N=%d", c, i, n)
			for j := 0; j < n && start+j < len(coeffs[c]); j++ {
				fmt.Printf(" X[%d]=%.9g", j, coeffs[c][start+j])
			}
			fmt.Println()
		}
	}
}
