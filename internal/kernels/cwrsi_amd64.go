//go:build amd64 && !purego

package kernels

//go:noescape
func cwrsiSSE2(y *int32, n, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32)

func cwrsiArch(y []int32, k int, i uint32, rows *[CWRSIRowsLarge][CWRSIRowsSmall]uint32, wide *[CWRSIRowsSmall][CWRSIRowsLarge]uint32, quadMaxK int) (pos, remK int, remI uint32, yy int32, ok bool) {
	if !useSSE {
		return 0, k, i, 0, false
	}
	pos, remK, remI, yy = cwrsiSSE2(&y[0], len(y), k, i, rows, wide, quadMaxK)
	return pos, remK, remI, yy, true
}
