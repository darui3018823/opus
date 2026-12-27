//go:build arm64 && go1.27 && !purego

package kernels

// lpcAnalysis4NEON writes n outputs (n a positive multiple of 4) directly from
// int32 input samples in[0:n+16] (narrowing to int16 in registers), outIn[0:n]
// (the int32 samples at the outputs), and taps.
//
//go:noescape
func lpcAnalysis4NEON(out *int16, in *int32, outIn *int32, taps *[16]int16, n int)

// lpcAnalysisArch computes outputs order..order+n-1 for the largest
// multiple of four n that keeps all 16-tap window loads within in[:length].
// The caller has checked 1 <= order <= 16 and length-order >= 4.
func lpcAnalysisArch(out []int16, in []int32, b []int16, length, order int) int {
	if !useNEON || length < 20 {
		return 0
	}
	n := (length - 16) &^ 3
	if n == 0 {
		return 0
	}
	taps := lpcAnalysisTaps(b, order)
	lpcAnalysis4NEON(&out[order], &in[0], &in[order], &taps, n)
	return n
}
