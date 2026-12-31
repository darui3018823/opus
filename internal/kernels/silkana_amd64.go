//go:build amd64 && !purego

package kernels

//go:noescape
func ltpResidual32AVX(dst, x, past, b *float32, gain float32, blocks int)

//go:noescape
func decimateFoldAVX2(dst *int16, buf *int32, f *FIRFold, n int, incQ16 int)

//go:noescape
func polyQ16AVX2(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int)

//go:noescape
func burgStepAVX(b *Burg, n int)

func ltpResidual32Arch(dst, x, past []float32, b *[5]float32, gain float32) int {
	blocks := len(dst) / 8
	if !useAVX || blocks == 0 {
		return 0
	}
	ltpResidual32AVX(&dst[0], &x[0], &past[0], &b[0], gain, blocks)
	return blocks * 8
}

func decimateFoldArch(dst []int16, buf []int32, f *FIRFold, incQ16 int32) bool {
	if !useAVX2 {
		return false
	}
	decimateFoldAVX2(&dst[0], &buf[0], f, len(dst), int(incQ16))
	return true
}

func hasSILKAnalysis() bool { return useAVX2 }

func polyQ16Arch(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int) bool {
	if !useAVX2 {
		return false
	}
	polyQ16AVX2(y, p, q, x, dd)
	return true
}

func burgStepArch(b *Burg, n int) bool {
	if !useAVX {
		return false
	}
	if b.subframes == 0 {
		return true
	}
	burgStepAVX(b, n)
	return true
}

func resamplerAR2Arch(outQ8 []int32, in []int16, s *[2]int32, a0, a1 int16) bool { return false }
