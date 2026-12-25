//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func cwrsiNEON(y *int32, n, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32)

func cwrsiArch(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (int, int, uint32, int32, bool) {
	if !useNEON {
		return 0, k, i, 0, false
	}
	pos, rk, ri, yy := cwrsiNEON(&y[0], len(y), k, i, rows, wide, quadMaxK)
	return pos, rk, ri, yy, true
}
