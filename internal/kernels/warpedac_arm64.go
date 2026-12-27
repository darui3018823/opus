//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func warpedAutocorr4NEON(c, s *[MaxShapeOrder + 1][4]float64, x *[4]float64, n, order int, warping float64)

func warpedAutocorr4Arch(c, s *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) bool {
	if !useNEON {
		return false
	}
	warpedAutocorr4NEON(c, s, &x[0], len(x), order, warping)
	return true
}
