//go:build amd64 && !purego

package kernels

//go:noescape
func scaleSSE(dst, src *float32, gain float32, blocks int)

//go:noescape
func scaleInt32SSE(dst *float32, src *int32, gain float32, blocks int)

func scaleArch(dst, src []float32, g float32) int {
	blocks := len(src) / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	scaleSSE(&dst[0], &src[0], g, blocks)
	return blocks * 4
}

func scaleInt32Arch(dst []float32, src []int32, g float32) int {
	blocks := len(src) / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	scaleInt32SSE(&dst[0], &src[0], g, blocks)
	return blocks * 4
}
