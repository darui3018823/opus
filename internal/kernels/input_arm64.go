//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func preEmphasisNEON(dst *float32, src *float64, coef float32, mem *float32, blocks int)

//go:noescape
func preEmphasisStereoNEON(left, right *float32, src *float64, coef float32, mem *[2]float32, blocks int)

//go:noescape
func dcRejectStereoNEON(dst, src *float64, coef, rest, tiny float32, m *[2]float32, pairs int)

//go:noescape
func stereoEnergiesNEON(src *float64, groups int, sums *[4]float32)

//go:noescape
func gain64NEON(x *float64, gain float32, blocks int)

//go:noescape
func biquadStereoNEON(dst, src *float64, coef *[6]float32, s *[4]float32, pairs int)

//go:noescape
func biquadMonoNEON(dst, src *float64, coef *[6]float32, s *[2]float32, blocks int)

func preEmphasisArch(dst []float32, src []float64, coef float32, mem *float32) int {
	blocks := len(dst) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	preEmphasisNEON(&dst[0], &src[0], coef, mem, blocks)
	return blocks * 4
}

func preEmphasisStereoArch(left, right []float32, src []float64, coef float32, mem *[2]float32) int {
	blocks := len(left) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	preEmphasisStereoNEON(&left[0], &right[0], &src[0], coef, mem, blocks)
	return blocks * 4
}

func dcRejectStereoArch(dst, src []float64, coef, rest, tiny float32, m *[2]float32) int {
	pairs := len(src) / 2
	if !useNEON || pairs == 0 {
		return 0
	}
	dcRejectStereoNEON(&dst[0], &src[0], coef, rest, tiny, m, pairs)
	return pairs
}

func stereoEnergiesArch(src []float64, sums *[4]float32) int {
	groups := len(src) / 8
	if !useNEON || groups == 0 {
		return 0
	}
	stereoEnergiesNEON(&src[0], groups, sums)
	return groups
}

func gain64Arch(x []float64, g float32) int {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	gain64NEON(&x[0], g, blocks)
	return blocks * 4
}

func biquadStereoArch(dst, src []float64, coef *[6]float32, s *[4]float32) int {
	pairs := len(src) / 2
	if !useNEON || pairs == 0 {
		return 0
	}
	biquadStereoNEON(&dst[0], &src[0], coef, s, pairs)
	return pairs
}

func biquadMonoArch(dst, src []float64, coef *[6]float32, s *[2]float32) int {
	blocks := len(src) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	biquadMonoNEON(&dst[0], &src[0], coef, s, blocks)
	return blocks * 4
}
