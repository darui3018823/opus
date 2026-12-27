//go:build amd64 && !purego

package kernels

//go:noescape
func tonalPhaseAVX2(b *TonalBins, re, im *[480]float32)

//go:noescape
func tonalEnergyAVX2(b *TonalBins, re, im *[480]float32)

//go:noescape
func gemm24AVX2(out *float32, w *int8, stride int, x *float32, cols int)

//go:noescape
func gemm8AVX2(out *float32, w *int8, stride int, x *float32, cols int)

func tonalPhaseArch(b *TonalBins, re, im *[480]float32) bool {
	if !useAVX2 {
		return false
	}
	tonalPhaseAVX2(b, re, im)
	return true
}

func tonalEnergyArch(b *TonalBins, re, im *[480]float32) bool {
	if !useAVX2 {
		return false
	}
	tonalEnergyAVX2(b, re, im)
	return true
}

func gemmAccumArch(out []float32, w []int8, rows, stride int, x []float32) int {
	if !useAVX2 {
		return 0
	}
	i := 0
	for ; i+24 <= rows; i += 24 {
		gemm24AVX2(&out[i], &w[i], stride, &x[0], len(x))
	}
	for ; i+8 <= rows; i += 8 {
		gemm8AVX2(&out[i], &w[i], stride, &x[0], len(x))
	}
	return i
}
