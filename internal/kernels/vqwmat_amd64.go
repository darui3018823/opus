//go:build amd64 && !purego

package kernels

//go:noescape
func vqwmatScoresAVX2(out *int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols *[5][8]int32, groups int)

func vqwmatScoresArch(out []int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols [][5][8]int32) bool {
	if !useAVX2 {
		return false
	}
	vqwmatScoresAVX2(&out[0], xxQ17, negxXQ24, &cbCols[0], len(cbCols))
	return true
}
