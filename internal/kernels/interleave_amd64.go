//go:build amd64 && !purego

package kernels

//go:noescape
func interleave2SSE(dst, src *float32, n, blocks int)

//go:noescape
func interleave4SSE(dst, src *float32, n, stride, blocks int)

// interleaveArch writes the passed elements of the interleaved rows.
func interleaveArch(dst, src []float32, stride, n int) int {
	blocks := n / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	if stride == 2 {
		interleave2SSE(&dst[0], &src[0], n, blocks)
		return blocks * 4
	}
	if stride%4 != 0 {
		return 0
	}
	for k := 0; k < stride; k += 4 {
		interleave4SSE(&dst[k], &src[k*n], n, stride, blocks)
	}
	return blocks * 4
}
