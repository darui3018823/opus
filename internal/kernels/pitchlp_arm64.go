//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func halfBand2NEON(dst, src *float32, blocks int, addMask uint32)

//go:noescape
func firInPlace16NEON(x, coef *float32, order, blocks int)

func halfBand2Arch(dst, src []float32, add bool) int {
	// A block at i reads src[2i-1] to src[2i+8].
	blocks := (len(dst) - 2) / 4
	if !useNEON || blocks <= 0 {
		return 0
	}
	var mask uint32
	if add {
		mask = ^uint32(0)
	}
	halfBand2NEON(&dst[1], &src[1], blocks, mask)
	return blocks * 4
}

func firInPlace32Arch(x, coef []float32) int {
	blocks := (len(x) - len(coef)) / 16
	if !useNEON || blocks <= 0 {
		return 0
	}
	firInPlace16NEON(&x[len(x)-16], &coef[0], len(coef), blocks)
	return blocks * 16
}

func maxAbs64Arch(x []float64) (int, float32) { return 0, 0 }

func energy64Arch(x []float64) (int, float32) { return 0, 0 }

func absSum32Arch(x []float32) (int, float32) { return 0, 0 }
