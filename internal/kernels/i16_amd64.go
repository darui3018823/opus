//go:build amd64 && !purego

package kernels

//go:noescape
func i16ToF32SSE2(dst *float32, src *int16, blocks int)

//go:noescape
func interleaveI16SSE2(dst *float32, l, r *int16, blocks int)

//go:noescape
func withinUnitSSE2(x *float32, blocks int) bool

func i16ToF32Arch(dst []float32, src []int16) int {
	blocks := len(src) / 8
	if !useSSE || blocks == 0 {
		return 0
	}
	i16ToF32SSE2(&dst[0], &src[0], blocks)
	return blocks * 8
}

func interleaveI16Arch(dst []float32, l, r []int16) int {
	blocks := len(l) / 8
	if !useSSE || blocks == 0 {
		return 0
	}
	interleaveI16SSE2(&dst[0], &l[0], &r[0], blocks)
	return blocks * 8
}

func withinUnitArch(x []float32) (int, bool) {
	blocks := len(x) / 16
	if !useSSE || blocks == 0 {
		return 0, true
	}
	return blocks * 16, withinUnitSSE2(&x[0], blocks)
}

//go:noescape
func interleavePCM16SSE2(dst, l, r *int16, blocks int)

func interleavePCM16Arch(dst, l, r []int16) int {
	blocks := len(l) / 16
	if !useSSE || blocks == 0 {
		return 0
	}
	interleavePCM16SSE2(&dst[0], &l[0], &r[0], blocks)
	return blocks * 16
}

//go:noescape
func addF32SSE(dst, src *float32, blocks int)

func addF32Arch(dst, src []float32) int {
	blocks := len(src) / 16
	if !useSSE || blocks == 0 {
		return 0
	}
	addF32SSE(&dst[0], &src[0], blocks)
	return blocks * 16
}
