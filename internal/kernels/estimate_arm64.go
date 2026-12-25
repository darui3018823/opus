//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func dotEstimateNEON(x, y *float32, blocks int, sums *[2]float32)

//go:noescape
func stereoAbsEstimateNEON(l, r *float32, blocks int, sums *[2]float32)

func dotEstimateArch(x, y []float32, sums *[2]float32) int {
	blocks := len(x) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	dotEstimateNEON(&x[0], &y[0], blocks, sums)
	return blocks * 8
}

func stereoAbsEstimateArch(l, r []float32, sums *[2]float32) int {
	blocks := len(l) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	stereoAbsEstimateNEON(&l[0], &r[0], blocks, sums)
	return blocks * 8
}
