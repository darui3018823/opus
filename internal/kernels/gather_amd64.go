//go:build amd64 && !purego

package kernels

// transpose4SSE turns rows of four values, stride apart in src, into columns:
// dst[c*n+i] = src[i*stride+c] for c < 4 and i < 4*blocks.
//
//go:noescape
func transpose4SSE(dst, src *float32, n, stride, blocks int)

// deinterleave2SSE writes src[2*i] to dst[i] and src[2*i+1] to dst[n+i] for
// i < 4*blocks.
//
//go:noescape
func deinterleave2SSE(dst, src *float32, n, blocks int)

func deinterleaveArch(dst, src []float32, stride, n int) int {
	blocks := n / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	switch stride {
	case 2:
		deinterleave2SSE(&dst[0], &src[0], n, blocks)
	case 4, 8:
		for c := 0; c < stride; c += 4 {
			transpose4SSE(&dst[c*n], &src[c], n, stride, blocks)
		}
	default:
		return 0
	}
	return blocks * 4
}
