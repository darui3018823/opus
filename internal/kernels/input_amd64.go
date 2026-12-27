//go:build amd64 && !purego

package kernels

//go:noescape
func preEmphasisAVX2(dst *float32, src *float64, blocks int, coef float32, mem *float32)

//go:noescape
func preEmphasisStereoAVX2(left, right *float32, src *float64, blocks int, coef float32, mem *[2]float32)

//go:noescape
func dcRejectStereoSSE2(dst, src *float64, pairs int, coef, rest, tiny float32, m *[2]float32)

//go:noescape
func stereoEnergiesAVX(src *float64, blocks int, sums *[4]float32)

func preEmphasisArch(dst []float32, src []float64, coef float32, mem *float32) int {
	blocks := len(dst) / 8
	if !useAVX2 || blocks == 0 {
		return 0
	}
	preEmphasisAVX2(&dst[0], &src[0], blocks, coef, mem)
	return blocks * 8
}

func preEmphasisStereoArch(left, right []float32, src []float64, coef float32, mem *[2]float32) int {
	blocks := len(left) / 8
	if !useAVX2 || blocks == 0 {
		return 0
	}
	preEmphasisStereoAVX2(&left[0], &right[0], &src[0], blocks, coef, mem)
	return blocks * 8
}

func dcRejectStereoArch(dst, src []float64, coef, rest, tiny float32, m *[2]float32) int {
	pairs := len(src) / 2
	if !useSSE || pairs == 0 {
		return 0
	}
	dcRejectStereoSSE2(&dst[0], &src[0], pairs, coef, rest, tiny, m)
	return pairs
}

func stereoEnergiesArch(src []float64, sums *[4]float32) int {
	blocks := len(src) / 16
	if !useAVX || blocks == 0 {
		return 0
	}
	stereoEnergiesAVX(&src[0], blocks, sums)
	return blocks * 2
}

//go:noescape
func gain64SSE2(x *float64, blocks int, gain float32)

//go:noescape
func biquadStereoSSE2(dst, src *float64, pairs int, coef *[6]float32, s *[4]float32)

//go:noescape
func biquadMonoAVX(dst, src *float64, blocks int, coef *[6]float32, s *[2]float32)

func gain64Arch(x []float64, g float32) int {
	blocks := len(x) / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	gain64SSE2(&x[0], blocks, g)
	return blocks * 4
}

func biquadStereoArch(dst, src []float64, coef *[6]float32, s *[4]float32) int {
	pairs := len(src) / 2
	if !useSSE || pairs == 0 {
		return 0
	}
	biquadStereoSSE2(&dst[0], &src[0], pairs, coef, s)
	return pairs
}

func biquadMonoArch(dst, src []float64, coef *[6]float32, s *[2]float32) int {
	blocks := len(src) / 4
	if !useAVX || blocks == 0 {
		return 0
	}
	biquadMonoAVX(&dst[0], &src[0], blocks, coef, s)
	return blocks * 4
}
