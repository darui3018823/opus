//go:build amd64 && !purego

package kernels

//go:noescape
func innerProductF32AVX(x, y *float32, blocks int) float64

//go:noescape
func energyF32AVX(x *float32, blocks int) float64

func innerProductF32Arch(x, y []float32) (int, float64) {
	blocks := len(x) / 4
	if !useAVX || blocks == 0 {
		return 0, 0
	}
	return blocks * 4, innerProductF32AVX(&x[0], &y[0], blocks)
}

func energyF32Arch(x []float32) (int, float64) {
	blocks := len(x) / 4
	if !useAVX || blocks == 0 {
		return 0, 0
	}
	return blocks * 4, energyF32AVX(&x[0], blocks)
}
