//go:build arm64 && go1.27 && !purego

package kernels

// lpcSynthNEON writes the outputs s[0:4*blocks], whose history is below s,
// and returns how many blocks it finished: it stops at a block that comes
// near the limits of int32. The taps past order, which is at least
// lpcSynthMinOrder, must be zero.
//
//go:noescape
func lpcSynthNEON(s, res *int32, a *[SynthOrder]int16, order, blocks int) int

func lpcSynthArch(s, res []int32, a []int16) int {
	if !useNEON {
		return 0
	}
	var taps [SynthOrder]int16
	copy(taps[:], a)
	i, n := 0, len(res)&^3
	for {
		i += 4 * lpcSynthNEON(&s[SynthOrder+i], &res[i], &taps, len(a), (n-i)/4)
		if i == n {
			return n
		}
		lpcSynthGeneric(s[i:], res[i:i+4], a)
		if i += 4; i == n {
			return n
		}
	}
}
