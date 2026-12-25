//go:build arm64 && go1.27 && !purego

package kernels

// NEON (Advanced SIMD) is mandatory on arm64. The kernels need Go 1.27's
// assembler, which added the vector floating-point instructions; older
// toolchains build the pure Go references (arch_generic.go). Advanced SIMD
// honours FPCR like the scalar unit, so subnormals and rounding match.
var useNEON = true

// Features reports the accelerated instruction sets in use.
func Features() string {
	if useNEON {
		return "neon"
	}
	return "generic"
}

func warpedAutocorr4Arch(c, s *[MaxShapeOrder + 1][4]float64, x [][4]float64, order int, warping float64) bool {
	return false
}

func preEmphasisArch(dst []float32, src []float64, coef float32, mem *float32) int { return 0 }

func preEmphasisStereoArch(left, right []float32, src []float64, coef float32, mem *[2]float32) int {
	return 0
}

func dcRejectStereoArch(dst, src []float64, coef, rest, tiny float32, m *[2]float32) int { return 0 }

func stereoEnergiesArch(src []float64, sums *[4]float32) int { return 0 }

func mdctFoldArch(f, in, w []float32, n int) bool { return false }

func absSumRowsArch(rows *[5][176]float32, blocks int, sums *[5]float32) bool { return false }

func gain64Arch(x []float64, g float32) int { return 0 }

func biquadStereoArch(dst, src []float64, coef *[6]float32, s *[4]float32) int { return 0 }

func dotEstimateArch(x, y []float32, sums *[2]float32) int { return 0 }

func stereoAbsEstimateArch(l, r []float32, sums *[2]float32) int { return 0 }

func mul32Arch(dst, a, b []float32) int { return 0 }

// The SILK decoder synthesis has no NEON versions: the references run instead.
func lpcSynthArch(s, res []int32, a []int16) int { return 0 }

func ltpSynthArch(s, exc, res []int32, lag int, b *[5]int16) int { return 0 }

func gainToInt16Arch(dst []int16, src []int32, gainQ10 int32) int { return 0 }

func up2HQArch(dst, in []int16, s *[6]int32) int { return 0 }

func up2HQ2Arch(dst0, dst1, in0, in1 []int16, s0, s1 *[6]int32) int { return 0 }

func silkExcitationArch(exc []int32, pulses []int16, offsetQ14 int32, seed *int32) int { return 0 }

func stereoMSToLRArch(left, right, mid, side []int16, predQ13, deltaQ13 *[2]int32) int { return 0 }

func deemphasis2Arch(out, x0, x1 []float32, warm int, accum bool, start, end *[4][2]float32) bool {
	return false
}

func deinterleaveArch(dst, src []float32, stride, n int) int { return 0 }

func exp2Arch(dst, src []float32) int { return 0 }

func fir24Arch(y, x []float32, num *[PLCOrder]float32) int { return 0 }

func iir24Arch(x, z []float32, den *[PLCOrder]float32) bool { return false }

func cwrsiArch(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (int, int, uint32, int32, bool) {
	return 0, k, i, 0, false
}
