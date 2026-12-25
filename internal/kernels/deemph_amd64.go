//go:build amd64 && !purego

package kernels

// deemphasis2AVX filters four segments of seg samples side by side. Lane k
// first runs over the warm samples before its segment, from the state
// start[k]; for lane 0, which has none, start[0] is the state of the segment
// itself. On return start and end hold the states at the segments' starts and
// ends. seg and warm are positive and even, and warm <= seg.
//
//go:noescape
func deemphasis2AVX(out, x0, x1 *float32, seg, warm int, accum bool, start, end *[4][2]float32)

func deemphasis2Arch(out, x0, x1 []float32, warm int, accum bool, start, end *[4][2]float32) bool {
	if !useAVX {
		return false
	}
	deemphasis2AVX(&out[0], &x0[0], &x1[0], len(x0)/4, warm, accum, start, end)
	return true
}
