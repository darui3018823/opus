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

// The remaining Phase 7 kernels still fall back to the pure Go references.
func lpcSynthArch(s, res []int32, a []int16) int { return 0 }

func fir24Arch(y, x []float32, num *[PLCOrder]float32) int { return 0 }

func iir24Arch(x, z []float32, den *[PLCOrder]float32) bool { return false }
