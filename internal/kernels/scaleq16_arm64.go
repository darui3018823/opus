//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func scaleQ16NEON(x *int32, gain int32, n int)

//go:noescape
func scaleInt16Q16NEON(dst *int32, src *int16, gain int32, n int)

func scaleQ16Arch(x []int32, gain int32) int {
	n := len(x) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	scaleQ16NEON(&x[0], gain, n)
	return n
}

func scaleRowsQ16Arch(rows [][4]int32, gain int32) int {
	if !useNEON || len(rows) == 0 {
		return 0
	}
	scaleQ16NEON(&rows[0][0], gain, len(rows)*4)
	return len(rows)
}

func scaleInt16Q16Arch(dst []int32, src []int16, gain int32) int {
	n := len(src) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	scaleInt16Q16NEON(&dst[0], &src[0], gain, n)
	return n
}
