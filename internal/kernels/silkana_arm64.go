//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func ltpResidual32NEON(dst, x, past, b *float32, gain float32, blocks int)

//go:noescape
func decimateFoldNEON(dst *int16, buf *int32, f *FIRFold, n int, incQ16 int)

//go:noescape
func polyQ16NEON(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int)

//go:noescape
func burgStepNEON(b *Burg, n int)

//go:noescape
func resamplerAR2ARM64(outQ8 *int32, in *int16, s *[2]int32, a0, a1 int64, n int)

func ltpResidual32Arch(dst, x, past []float32, b *[5]float32, gain float32) int {
	blocks := len(dst) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	ltpResidual32NEON(&dst[0], &x[0], &past[0], &b[0], gain, blocks)
	return blocks * 4
}

func decimateFoldArch(dst []int16, buf []int32, f *FIRFold, incQ16 int32) bool {
	if !useNEON {
		return false
	}
	decimateFoldNEON(&dst[0], &buf[0], f, len(dst), int(incQ16))
	return true
}

func hasSILKAnalysis() bool { return useNEON }

func polyQ16Arch(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int) bool {
	if !useNEON {
		return false
	}
	polyQ16NEON(y, p, q, x, dd)
	return true
}

func burgStepArch(b *Burg, n int) bool {
	if !useNEON {
		return false
	}
	// The kernel works on whole blocks of four entries; put back the ones
	// after the last entry that Step updates.
	i := n &^ 3
	first, last := [4]float64(b.CFirst[i:i+4]), [4]float64(b.CLast[i:i+4])
	af, ab := [4]float64(b.CAf[i:i+4]), [4]float64(b.CAb[i:i+4])
	burgStepNEON(b, n)
	for k := n & 3; k < 4; k++ {
		b.CFirst[i+k], b.CLast[i+k] = first[k], last[k]
		if k > n&3 {
			b.CAf[i+k], b.CAb[i+k] = af[k], ab[k]
		}
	}
	return true
}

func resamplerAR2Arch(outQ8 []int32, in []int16, s *[2]int32, a0, a1 int16) bool {
	if !useNEON {
		return false
	}
	resamplerAR2ARM64(&outQ8[0], &in[0], s, int64(a0), int64(a1), len(in))
	return true
}
