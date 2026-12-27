//go:build arm64 && go1.27 && !purego

package kernels

var exp2ConstsNEON = [10]float64{
	-120,
	120,
	128,
	64,
	1.0 / 64,
	exp2C1,
	exp2C2,
	exp2C3,
	exp2C4,
	exp2C5,
}

//go:noescape
func exp2NEON(dst, src *float32, pairs int, frac *[64]float64, consts *[10]float64) int

func exp2Arch(dst, src []float32) int {
	if !useNEON || len(src) < 2 {
		return 0
	}
	return 2 * exp2NEON(&dst[0], &src[0], len(src)/2, &exp2Frac, &exp2ConstsNEON)
}
