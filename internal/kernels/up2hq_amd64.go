//go:build amd64 && !purego

package kernels

// up2HQAVX upsamples n samples, a positive multiple of four.
//
//go:noescape
func up2HQAVX(dst, in *int16, s *[6]int32, n int)

func up2HQArch(dst, in []int16, s *[6]int32) int {
	if !useAVX || len(in) < 4 {
		return 0
	}
	n := len(in) &^ 3
	up2HQAVX(&dst[0], &in[0], s, n)
	return n
}
