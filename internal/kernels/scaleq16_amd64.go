//go:build amd64 && !purego

package kernels

//go:noescape
func scaleQ16AVX2(x *int32, gain int64, blocks int)

//go:noescape
func scaleInt16Q16AVX2(dst *int32, src *int16, gain int64, blocks int)

func scaleQ16Arch(x []int32, gain int32) int {
	blocks := len(x) / 8
	if !useAVX2 || blocks == 0 {
		return 0
	}
	scaleQ16AVX2(&x[0], int64(gain), blocks)
	return blocks * 8
}

func scaleRowsQ16Arch(rows [][4]int32, gain int32) int {
	blocks := len(rows) / 2
	if !useAVX2 || blocks == 0 {
		return 0
	}
	scaleQ16AVX2(&rows[0][0], int64(gain), blocks)
	return blocks * 2
}

func scaleInt16Q16Arch(dst []int32, src []int16, gain int32) int {
	blocks := len(src) / 8
	if !useAVX2 || blocks == 0 {
		return 0
	}
	scaleInt16Q16AVX2(&dst[0], &src[0], int64(gain), blocks)
	return blocks * 8
}
