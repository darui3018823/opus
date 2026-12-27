//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func tonalPhaseNEON(b *TonalBins, re, im *[480]float32)

//go:noescape
func tonalEnergyNEON(b *TonalBins, re, im *[480]float32)

//go:noescape
func gemm24NEON(out *float32, w *int8, stride int, x *float32, cols int)

//go:noescape
func gemm8NEON(out *float32, w *int8, stride int, x *float32, cols int)

func tonalPhaseArch(b *TonalBins, re, im *[480]float32) bool {
	if !useNEON {
		return false
	}
	tonalPhaseNEON(b, re, im)
	return true
}

func tonalEnergyArch(b *TonalBins, re, im *[480]float32) bool {
	if !useNEON {
		return false
	}
	tonalEnergyNEON(b, re, im)
	return true
}

func gemmAccumArch(out []float32, w []int8, rows, stride int, x []float32) int {
	if !useNEON {
		return 0
	}
	i := 0
	for ; i+24 <= rows; i += 24 {
		gemm24NEON(&out[i], &w[i], stride, &x[0], len(x))
	}
	for ; i+8 <= rows; i += 8 {
		gemm8NEON(&out[i], &w[i], stride, &x[0], len(x))
	}
	return i
}
