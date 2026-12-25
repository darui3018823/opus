//go:build amd64 && !purego

package kernels

// ltpSynth8AVX2 computes n outputs, a positive multiple of 8. s is the
// history and out = &s[lag+2], which it writes as it goes. b holds the taps
// scaled by 1<<16.
//
//go:noescape
func ltpSynth8AVX2(s, exc, res, out *int32, b *[5]int32, n int)

//go:noescape
func scaleQ16AVX2(x *int32, gain int32, n int)

//go:noescape
func gainToInt16AVX2(dst *int16, src *int32, gainQ10 int32, n int)

func ltpSynthArch(s, exc, res []int32, lag int, b *[5]int16) int {
	if !useAVX2 {
		return 0
	}
	var taps [5]int32
	for k, v := range b {
		taps[k] = int32(v) << 16
	}
	n := len(exc) &^ 7
	ltpSynth8AVX2(&s[0], &exc[0], &res[0], &s[lag+2], &taps, n)
	return n
}

func scaleQ16Arch(x []int32, g int32) int {
	if !useAVX2 {
		return 0
	}
	n := len(x) &^ 7
	scaleQ16AVX2(&x[0], g, n)
	return n
}

func gainToInt16Arch(dst []int16, src []int32, gainQ10 int32) int {
	if !useAVX2 {
		return 0
	}
	n := len(src) &^ 7
	gainToInt16AVX2(&dst[0], &src[0], gainQ10, n)
	return n
}
