//go:build amd64 && !purego

package kernels

//go:noescape
func halfBand2AVX2(dst, src *float32, blocks int, addMask *[8]uint32)

//go:noescape
func firInPlace16AVX(x, coef *float32, order, blocks int)

//go:noescape
func maxAbs64AVX(x *float64, blocks int) float32

//go:noescape
func energy64AVX(x *float64, blocks int) float32

//go:noescape
func absSum32AVX(x *float32, blocks int) float32

// halfBandMask keeps (index 1) or drops (index 0) the previous output.
var halfBandMask = [2][8]uint32{1: {^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0), ^uint32(0)}}

func halfBand2Arch(dst, src []float32, add bool) int {
	// A block at i reads src[2i-1] to src[2i+16].
	blocks := (len(dst) - 2) / 8
	if !useAVX2 || blocks <= 0 {
		return 0
	}
	mask := &halfBandMask[0]
	if add {
		mask = &halfBandMask[1]
	}
	halfBand2AVX2(&dst[1], &src[1], blocks, mask)
	return blocks * 8
}

func firInPlace32Arch(x, coef []float32) int {
	blocks := (len(x) - len(coef)) / 16
	if !useAVX || blocks <= 0 {
		return 0
	}
	firInPlace16AVX(&x[len(x)-16], &coef[0], len(coef), blocks)
	return blocks * 16
}

func maxAbs64Arch(x []float64) (int, float32) {
	blocks := len(x) / 16
	if !useAVX || blocks == 0 {
		return 0, 0
	}
	return blocks * 16, maxAbs64AVX(&x[0], blocks)
}

func energy64Arch(x []float64) (int, float32) {
	blocks := len(x) / 16
	if !useAVX || blocks == 0 {
		return 0, 0
	}
	return blocks * 16, energy64AVX(&x[0], blocks)
}

func absSum32Arch(x []float32) (int, float32) {
	blocks := len(x) / 32
	if !useAVX || blocks == 0 {
		return 0, 0
	}
	return blocks * 32, absSum32AVX(&x[0], blocks)
}
