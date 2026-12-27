//go:build arm64 && go1.27 && !purego

package kernels

// silkLCG4 holds the 4-lane LCG doubling constants for silkExcitationNEON:
// [0] = [a, a^2, a^3, a^4]
// [1] = [c, a*c+c, a^2*c+a*c+c, a^3*c+a^2*c+a*c+c]
// [2] = [a, a^2, 0, 0]
var silkLCG4 = func() (t [3][4]uint32) {
	a := uint32(silkRandMul)
	c := uint32(silkRandInc)
	p := uint32(1)
	inc := uint32(0)
	for k := range 4 {
		p *= a
		inc = inc*a + c
		t[0][k] = p
		t[1][k] = inc
	}
	t[2][0] = a
	t[2][1] = a * a
	return t
}()

//go:noescape
func silkExcitationNEON(exc *int32, pulses *int16, offsetQ14 int32, seed *int32, lcg *[3][4]uint32, n int)

//go:noescape
func stereoMSToLRNEON(left, right, mid, side *int16, predQ13, deltaQ13 *[2]int32, n int)

func silkExcitationArch(exc []int32, pulses []int16, offsetQ14 int32, seed *int32) int {
	n := len(exc) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	silkExcitationNEON(&exc[0], &pulses[0], offsetQ14, seed, &silkLCG4, n)
	return n
}

func stereoMSToLRArch(left, right, mid, side []int16, predQ13, deltaQ13 *[2]int32) int {
	n := len(left) &^ 3
	if !useNEON || n == 0 {
		return 0
	}
	stereoMSToLRNEON(&left[0], &right[0], &mid[0], &side[0], predQ13, deltaQ13, n)
	return n
}
