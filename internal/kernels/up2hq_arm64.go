//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func up2HQNEON(dst, in *int16, n int, s *[6]int32)

//go:noescape
func up2HQ2NEON(dst0, dst1, in0, in1 *int16, n int, s0, s1 *[6]int32)

func up2HQArch(dst, in []int16, s *[6]int32) int {
	if !useNEON || len(in) == 0 {
		return 0
	}
	up2HQNEON(&dst[0], &in[0], len(in), s)
	return len(in)
}

func up2HQ2Arch(dst0, dst1, in0, in1 []int16, s0, s1 *[6]int32) int {
	if !useNEON || len(in0) == 0 {
		return 0
	}
	up2HQ2NEON(&dst0[0], &dst1[0], &in0[0], &in1[0], len(in0), s0, s1)
	return len(in0)
}
