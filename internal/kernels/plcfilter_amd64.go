//go:build amd64 && !purego

package kernels

// fir24AVX computes 16*blocks outputs of FIR24.
//
//go:noescape
func fir24AVX(y, x *float32, num *[PLCOrder]float32, blocks int)

func fir24Arch(y, x []float32, num *[PLCOrder]float32) int {
	blocks := len(y) / 16
	if !useAVX || blocks == 0 {
		return 0
	}
	fir24AVX(&y[0], &x[0], num, blocks)
	return blocks * 16
}

// iir24AVX filters 4*blocks samples in place; z starts with the negated
// history and has room for the negated outputs.
//
//go:noescape
func iir24AVX(x, z *float32, den *[PLCOrder]float32, blocks int)

func iir24Arch(x, z []float32, den *[PLCOrder]float32) bool {
	if !useAVX {
		return false
	}
	if len(x) > 0 {
		iir24AVX(&x[0], &z[0], den, len(x)/4)
	}
	return true
}
