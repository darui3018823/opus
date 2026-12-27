//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func shapeLPC4NEON(s *ShapeLPC4, c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32)

//go:noescape
func shapeWindow4NEON(dst *[4]float64, x *float64, stride int, w *float32, blocks int)

func hasShapeLPC() bool { return useNEON }

func shapeLPC4Arch(s *ShapeLPC4, c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32) bool {
	if !useNEON {
		return false
	}
	shapeLPC4NEON(s, c, order, warping, chirp)
	return true
}

func shapeWindow4Arch(dst [][4]float64, x []float64, stride int, w []float32) int {
	blocks := len(w) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	shapeWindow4NEON(&dst[0], &x[0], stride, &w[0], blocks)
	return 4 * blocks
}
