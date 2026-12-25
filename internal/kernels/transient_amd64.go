//go:build amd64 && !purego

package kernels

//go:noescape
func transientForwardAVX(t *TransientForward, a, b, x, tmpA, tmpB *float32, blocks int, decay, rest float32)

// transientForwardArch runs blocks of four samples of all recursions and
// returns how many it did.
func transientForwardArch(t *TransientForward, a, b, tmpA, tmpB []float32, decay float32, x []float32, lagEnd int) int {
	blocks := min(len(a), lagEnd) / 4
	if !useAVX || blocks <= 0 {
		return 0
	}
	transientForwardAVX(t, &a[0], &b[0], &x[0], &tmpA[0], &tmpB[0], blocks, decay, 1-decay)
	return blocks
}
