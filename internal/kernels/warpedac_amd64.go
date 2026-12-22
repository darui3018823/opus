//go:build amd64 && !purego

package kernels

// warpedAutocorr4AVX runs n samples of the four-lane warped
// autocorrelation, one input per double lane of a YMM register, with
// VSUBPD/VMULPD/VADDPD only.
//
//go:noescape
func warpedAutocorr4AVX(c, s *[MaxShapeOrder + 1][4]float64, x *[4]float64, n, order int, warping float64)

func warpedAutocorr4Arch(c, s *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) bool {
	if !useAVX {
		return false
	}
	warpedAutocorr4AVX(c, s, &x[0], len(x), order, warping)
	return true
}
