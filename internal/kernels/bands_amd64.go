//go:build amd64 && !purego

package kernels

//go:noescape
func haar1SSE(dst, src *float32, blocks int)

//go:noescape
func haar2SSE(dst, src *float32, blocks int)

//go:noescape
func haarRowsSSE(dst, src *float32, stride, pairs int)

//go:noescape
func stereoMergeSSE(x, y *float32, mid, lgain, rgain float32, blocks int)

func haarArch(dst, src []float32, stride int) int {
	blocks := len(src) / 8
	if !useSSE || blocks == 0 {
		return 0
	}
	switch {
	case stride == 1:
		haar1SSE(&dst[0], &src[0], blocks)
		return blocks * 8
	case stride == 2:
		haar2SSE(&dst[0], &src[0], blocks)
		return blocks * 8
	case stride%4 == 0:
		haarRowsSSE(&dst[0], &src[0], stride, len(src)/(2*stride))
		return len(src)
	}
	return 0
}

func stereoMergeArch(x, y []float32, mid, lgain, rgain float32) int {
	blocks := len(x) / 4
	if !useSSE || blocks == 0 {
		return 0
	}
	stereoMergeSSE(&x[0], &y[0], mid, lgain, rgain, blocks)
	return blocks * 4
}
