//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func i16ToF32NEON(dst *float32, src *int16, blocks int)

//go:noescape
func interleaveI16NEON(dst *float32, l, r *int16, blocks int)

//go:noescape
func withinUnitNEON(x *float32, blocks int) bool

func i16ToF32Arch(dst []float32, src []int16) int {
	blocks := len(src) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	i16ToF32NEON(&dst[0], &src[0], blocks)
	return blocks * 8
}

func interleaveI16Arch(dst []float32, l, r []int16) int {
	blocks := len(l) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	interleaveI16NEON(&dst[0], &l[0], &r[0], blocks)
	return blocks * 8
}

func withinUnitArch(x []float32) (int, bool) {
	blocks := len(x) / 16
	if !useNEON || blocks == 0 {
		return 0, true
	}
	return blocks * 16, withinUnitNEON(&x[0], blocks)
}

//go:noescape
func interleavePCM16NEON(dst, l, r *int16, blocks int)

func interleavePCM16Arch(dst, l, r []int16) int {
	blocks := len(l) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	interleavePCM16NEON(&dst[0], &l[0], &r[0], blocks)
	return blocks * 8
}

func addF32Arch(dst, src []float32) int { return 0 }
