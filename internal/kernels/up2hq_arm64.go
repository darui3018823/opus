//go:build arm64 && go1.27 && !purego

package kernels

// up2HQASM upsamples n samples using 64-bit integer chains.
//
//go:noescape
func up2HQASM(dst, in *int16, n int, s *[6]int32)

// up2HQ2NEON upsamples n samples (positive multiple of 4) on two channels
// side by side, each in its own 2-lane NEON chain.
//
//go:noescape
func up2HQ2NEON(dst0, dst1, in0, in1 *int16, n int, s0, s1 *[6]int32)

func up2HQArch(dst, in []int16, s *[6]int32) int {
	if !useNEON || len(in) == 0 {
		return 0
	}
	up2HQASM(&dst[0], &in[0], len(in), s)
	return len(in)
}

func up2HQ2Arch(dst0, dst1, in0, in1 []int16, s0, s1 *[6]int32) int {
	n := len(in0) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	up2HQ2NEON(&dst0[0], &dst1[0], &in0[0], &in1[0], n, s0, s1)
	return n
}
