//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func haar1NEON(dst, src *float32, blocks int)

//go:noescape
func haar2NEON(dst, src *float32, blocks int)

//go:noescape
func haarRowsNEON(dst, src *float32, stride, pairs int)

//go:noescape
func stereoMergeNEON(x, y *float32, mid, lgain, rgain float32, blocks int)

func haarArch(dst, src []float32, stride int) int {
	blocks := len(src) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	switch {
	case stride == 1:
		haar1NEON(&dst[0], &src[0], blocks)
		return blocks * 8
	case stride == 2:
		haar2NEON(&dst[0], &src[0], blocks)
		return blocks * 8
	case stride%4 == 0:
		haarRowsNEON(&dst[0], &src[0], stride, len(src)/(2*stride))
		return len(src)
	}
	return 0
}

func stereoMergeArch(x, y []float32, mid, lgain, rgain float32) int {
	blocks := len(x) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	stereoMergeNEON(&x[0], &y[0], mid, lgain, rgain, blocks)
	return blocks * 4
}
