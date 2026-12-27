//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func countBelowNEON(x *float32, scale float32, blocks int, n *[3]int)

func countBelowArch(x []float32, scale float32, n *[3]int) int {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	countBelowNEON(&x[0], scale, blocks, n)
	return blocks * 4
}

//go:noescape
func downmixClampMonoNEON(dst *float32, src *float64, blocks int)

//go:noescape
func downmixClampStereoNEON(dst *float32, src *float64, blocks int)

func downmixClampArch(dst []float32, src []float64, stereo bool) int {
	blocks := len(dst) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	if stereo {
		downmixClampStereoNEON(&dst[0], &src[0], blocks)
	} else {
		downmixClampMonoNEON(&dst[0], &src[0], blocks)
	}
	return blocks * 4
}

//go:noescape
func absSumRowsNEON(rows *[5][176]float32, blocks int, sums *[5]float32)

func absSumRowsArch(rows *[5][176]float32, blocks int, sums *[5]float32) bool {
	if !useNEON {
		return false
	}
	absSumRowsNEON(rows, blocks, sums)
	return true
}
