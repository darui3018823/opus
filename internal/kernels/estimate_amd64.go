//go:build amd64 && !purego

package kernels

//go:noescape
func dotEstimateAVX(x, y *float32, blocks int, sums *[2]float32)

//go:noescape
func stereoAbsEstimateAVX(l, r *float32, blocks int, sums *[2]float32)

func dotEstimateArch(x, y []float32, sums *[2]float32) int {
	blocks := len(x) / 8
	if !useAVX || blocks == 0 {
		return 0
	}
	dotEstimateAVX(&x[0], &y[0], blocks, sums)
	return blocks * 8
}

func stereoAbsEstimateArch(l, r []float32, sums *[2]float32) int {
	blocks := len(l) / 8
	if !useAVX || blocks == 0 {
		return 0
	}
	stereoAbsEstimateAVX(&l[0], &r[0], blocks, sums)
	return blocks * 8
}

//go:noescape
func energyEstimatesAVX(x, y *float32, n int, sums *[2]float32)

//go:noescape
func midSideEstimatesAVX(x, y *float32, n int, sums *[2]float32)

func energyEstimatesArch(x, y []float32, midSide bool, sums *[2]float32) int {
	n := len(x) &^ 3
	if !useAVX || n == 0 {
		return 0
	}
	if midSide {
		midSideEstimatesAVX(&x[0], &y[0], n, sums)
	} else {
		energyEstimatesAVX(&x[0], &y[0], n, sums)
	}
	return n
}
