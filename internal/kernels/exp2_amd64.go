//go:build amd64 && !purego

package kernels

// exp2AVX2 is Exp2 on blocks of four values. It stops at a block in which it
// fails for a value and returns the number of blocks done.
//
//go:noescape
func exp2AVX2(dst, src *float32, blocks int, frac *[64]float64) int

func exp2Arch(dst, src []float32) int {
	if !useAVX2 || len(src) < 4 {
		return 0
	}
	return 4 * exp2AVX2(&dst[0], &src[0], len(src)/4, &exp2Frac)
}
