//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func ltpSynthNEON(s, exc, res *int32, out *int32, b *[5]int16, n int)

//go:noescape
func gainToInt16NEON(dst *int16, src *int32, gainQ10 int32, n int)

func ltpSynthArch(s, exc, res []int32, lag int, b *[5]int16) int {
	n := len(exc) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	ltpSynthNEON(&s[0], &exc[0], &res[0], &s[lag+2], b, n)
	return n
}

func gainToInt16Arch(dst []int16, src []int32, gainQ10 int32) int {
	n := len(src) &^ 7
	if !useNEON || n == 0 {
		return 0
	}
	gainToInt16NEON(&dst[0], &src[0], gainQ10, n)
	return n
}
