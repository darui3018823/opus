//go:build amd64 && !purego

package kernels

// up2HQAVX upsamples n samples, a positive multiple of four.
//
//go:noescape
func up2HQAVX(dst, in *int16, s *[6]int32, n int)

// up2HQ2AVX2 upsamples n samples on two channels, n a positive multiple of four.
//
//go:noescape
func up2HQ2AVX2(dst0, dst1, in0, in1 *int16, s0, s1 *[6]int32, n int)

func up2HQArch(dst, in []int16, s *[6]int32) int {
	if !useAVX || len(in) < 4 {
		return 0
	}
	n := len(in) &^ 3
	up2HQAVX(&dst[0], &in[0], s, n)
	return n
}

func up2HQ2Arch(dst0, dst1, in0, in1 []int16, s0, s1 *[6]int32) int {
	if len(in0) < 4 {
		return 0
	}
	n := len(in0) &^ 3
	if useAVX2 {
		up2HQ2AVX2(&dst0[0], &dst1[0], &in0[0], &in1[0], s0, s1, n)
		return n
	}
	if useAVX {
		up2HQAVX(&dst0[0], &in0[0], s0, n)
		up2HQAVX(&dst1[0], &in1[0], s1, n)
		return n
	}
	return 0
}
