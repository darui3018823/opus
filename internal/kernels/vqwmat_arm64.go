//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func vqwmatScoresNEON(out *int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols *[5][8]int32, groups int)

func vqwmatScoresArch(out []int32, xxQ17 *[25]int32, negxXQ24 *[5]int32, cbCols [][5][8]int32) bool {
	if !useNEON {
		return false
	}
	vqwmatScoresNEON(&out[0], xxQ17, negxXQ24, &cbCols[0], len(cbCols))
	return true
}
