//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func deinterleave2NEON(dst0, dst1, src *float32, blocks int)

//go:noescape
func deinterleave3NEON(dst0, dst1, dst2, src *float32, blocks int)

//go:noescape
func deinterleave4NEON(dst0, dst1, dst2, dst3, src *float32, blocks int)

//go:noescape
func transpose4NEON(dst0, dst1, dst2, dst3, src *float32, stride, blocks int)

func deinterleaveArch(dst, src []float32, stride, n int) int {
	blocks := n / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	switch stride {
	case 2:
		deinterleave2NEON(&dst[0], &dst[n], &src[0], blocks)
	case 3:
		deinterleave3NEON(&dst[0], &dst[n], &dst[2*n], &src[0], blocks)
	case 4:
		deinterleave4NEON(&dst[0], &dst[n], &dst[2*n], &dst[3*n], &src[0], blocks)
	case 8:
		for c := 0; c < 8; c += 4 {
			transpose4NEON(&dst[c*n], &dst[(c+1)*n], &dst[(c+2)*n], &dst[(c+3)*n], &src[c], stride, blocks)
		}
	default:
		return 0
	}
	return blocks * 4
}

func interleaveArch(dst, src []float32, stride, n int) int { return 0 }
