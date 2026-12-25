//go:build amd64 && !purego

package kernels

//go:noescape
func countBelowAVX2(x *float32, scale float32, blocks int, n *[3]int)

//go:noescape
func downmixMonoAVX(dst *float32, src *float64, blocks int)

//go:noescape
func downmixStereoAVX(dst *float32, src *float64, blocks int)

func countBelowArch(x []float32, scale float32, n *[3]int) int {
	blocks := len(x) / 8
	if !useAVX2 || blocks == 0 {
		return 0
	}
	countBelowAVX2(&x[0], scale, blocks, n)
	return blocks * 8
}

func downmixClampArch(dst []float32, src []float64, stereo bool) int {
	blocks := len(dst) / 8
	if !useAVX || blocks == 0 {
		return 0
	}
	if stereo {
		downmixStereoAVX(&dst[0], &src[0], blocks)
	} else {
		downmixMonoAVX(&dst[0], &src[0], blocks)
	}
	return blocks * 8
}

//go:noescape
func absSumRowsAVX(rows *[5][176]float32, blocks int, sums *[5]float32)

func absSumRowsArch(rows *[5][176]float32, blocks int, sums *[5]float32) bool {
	if !useAVX {
		return false
	}
	absSumRowsAVX(rows, blocks, sums)
	return true
}
