//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func lag8NEON(x, y *float32, lags *int, blocks int, sums *float32)

//go:noescape
func lag64x4NEON(x, y *float32, groups int, sums *float64)

//go:noescape
func lag64x8NEON(x, y *float32, groups int, sums *float64)

//go:noescape
func lpcRes16NEON(dst, s, coef *float32, order, blocks int)

func lagProductsArch(x, y []float32, lags []int, sums []float32) int {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	for k := 0; k < len(lags); k += lagGroup {
		l, s, m := lagPad(lags[k:], sums[k:])
		lag8NEON(&x[0], &y[0], &l[0], blocks, &s[0])
		if m > 8 {
			lag8NEON(&x[0], &y[0], &l[8], blocks, &s[8])
		}
		copy(sums[k:], s[:m])
	}
	return blocks * 4
}

func lagProducts64Arch(x, y []float32, groups int, sums []float64) int {
	if !useNEON {
		return 0
	}
	k := 0
	for ; k+8 <= len(sums); k += 8 {
		lag64x8NEON(&x[0], &y[k], groups, &sums[k])
	}
	if k+4 <= len(sums) {
		lag64x4NEON(&x[0], &y[k], groups, &sums[k])
		k += 4
	}
	return k
}

func lpcResidual32Arch(dst, s, coef []float32) int {
	blocks := len(dst) / 16
	if !useNEON || blocks == 0 {
		return 0
	}
	lpcRes16NEON(&dst[0], &s[len(coef)], &coef[0], len(coef), blocks)
	return blocks * 16
}

func transientForwardArch(t *TransientForward, a, b, tmpA, tmpB []float32, decay float32, x []float32, lagEnd int) int {
	return 0
}
