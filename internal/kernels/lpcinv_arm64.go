//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func lpcInvPredGainQ12NEON(aQ12 *int16, order int) int32

func lpcInvPredGainQ12Arch(aQ12 []int16, order int) (int32, bool) {
	if !useNEON || order&1 != 0 || order > 24 {
		return 0, false
	}
	return lpcInvPredGainQ12NEON(&aQ12[0], order), true
}
