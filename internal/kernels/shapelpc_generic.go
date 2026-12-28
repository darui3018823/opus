//go:build !(arm64 && go1.27) || purego

package kernels

func hasShapeLPC() bool { return false }

func shapeLPC4Arch(s *ShapeLPC4, c *[MaxShapeOrder + 1][4]float64, order int, warping, chirp float32) bool {
	return false
}

func shapeWindow4Arch(dst [][4]float64, x []float64, stride int, w []float32) int { return 0 }
