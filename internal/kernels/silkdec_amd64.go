//go:build amd64 && !purego

package kernels

// silkExcitationAVX2 handles n samples, a positive multiple of 8, and
// advances seed. lcg points to silkLCG.
//
//go:noescape
func silkExcitationAVX2(exc *int32, pulses *int16, offsetQ14 int32, seed *int32, lcg *[3][8]uint32, n int)

// stereoMSToLRAVX2 handles n samples, a positive multiple of 8.
//
//go:noescape
func stereoMSToLRAVX2(left, right, mid, side *int16, predQ13, deltaQ13 *[2]int32, n int)

// silkLCG has the constants for eight steps of the generator at once, with a
// its multiplier: row 0 holds a^(k+1) and row 1 the increments accumulated
// over k+1 steps; row 2 starts with a, a^2 and a^4.
var silkLCG = func() (t [3][8]uint32) {
	mul, inc := uint32(1), uint32(0)
	for k := range t[0] {
		mul *= silkRandMul
		inc = inc*silkRandMul + silkRandInc
		t[0][k], t[1][k] = mul, inc
	}
	t[2][0], t[2][1], t[2][2] = t[0][0], t[0][1], t[0][3]
	return t
}()

func silkExcitationArch(exc []int32, pulses []int16, offsetQ14 int32, seed *int32) int {
	if !useAVX2 {
		return 0
	}
	n := len(exc) &^ 7
	silkExcitationAVX2(&exc[0], &pulses[0], offsetQ14, seed, &silkLCG, n)
	return n
}

func stereoMSToLRArch(left, right, mid, side []int16, predQ13, deltaQ13 *[2]int32) int {
	if !useAVX2 {
		return 0
	}
	n := len(left) &^ 7
	stereoMSToLRAVX2(&left[0], &right[0], &mid[0], &side[0], predQ13, deltaQ13, n)
	return n
}
