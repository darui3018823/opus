//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func fir24NEON(y, x *float32, num *[PLCOrder]float32, blocks int)

//go:noescape
func iir24NEON(x, z *float32, den *[PLCOrder]float32, blocks int)

func fir24Arch(y, x []float32, num *[PLCOrder]float32) int {
	blocks := len(y) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	fir24NEON(&y[0], &x[0], num, blocks)
	return blocks * 4
}

func iir24Arch(x, z []float32, den *[PLCOrder]float32) bool {
	if !useNEON {
		return false
	}
	if len(x) > 0 {
		iir24NEON(&x[0], &z[0], den, len(x)/4)
	}
	return true
}
