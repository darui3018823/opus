//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func deemphasis2NEON(out, x0, x1 *float32, seg, warm int, accum bool, start, end *[4][2]float32)

func deemphasis2Arch(out, x0, x1 []float32, warm int, accum bool, start, end *[4][2]float32) bool {
	if !useNEON {
		return false
	}
	deemphasis2NEON(&out[0], &x0[0], &x1[0], len(x0)/4, warm, accum, start, end)
	return true
}
