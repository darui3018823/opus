//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func scaleNEON(dst, src *float32, gain float32, blocks int)

//go:noescape
func scaleInt32NEON(dst *float32, src *int32, gain float32, blocks int)

func scaleArch(dst, src []float32, g float32) int {
	blocks := len(src) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	scaleNEON(&dst[0], &src[0], g, blocks)
	return blocks * 4
}

func scaleInt32Arch(dst []float32, src []int32, g float32) int {
	blocks := len(src) / 4
	if !useNEON || blocks == 0 {
		return 0
	}
	scaleInt32NEON(&dst[0], &src[0], g, blocks)
	return blocks * 4
}

//go:noescape
func sum32NEON(dst, a, b *float32, blocks int)

func sum32Arch(dst, a, b []float32) int {
	blocks := len(dst) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	sum32NEON(&dst[0], &a[0], &b[0], blocks)
	return blocks * 8
}

//go:noescape
func mul32NEON(dst, a, b *float32, blocks int)

func mul32Arch(dst, a, b []float32) int {
	blocks := len(dst) / 8
	if !useNEON || blocks == 0 {
		return 0
	}
	mul32NEON(&dst[0], &a[0], &b[0], blocks)
	return blocks * 8
}
