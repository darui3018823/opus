//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func innerProductF32NEON(x, y *float32, blocks int) float64

//go:noescape
func energyF32NEON(x *float32, blocks int) float64

func innerProductF32Arch(x, y []float32) (int, float64) {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0, 0
	}
	return blocks * 4, innerProductF32NEON(&x[0], &y[0], blocks)
}

func energyF32Arch(x []float32) (int, float64) {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0, 0
	}
	return blocks * 4, energyF32NEON(&x[0], blocks)
}
