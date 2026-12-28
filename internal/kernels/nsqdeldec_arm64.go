//go:build arm64 && go1.27 && !purego

package kernels

// nsqWorkSize includes what it takes to align the working copies.
const nsqWorkSize = 4624 + 16

//go:noescape
func nsqDelDecNEON(d *NSQDelDec, c *nsqCall) (done int)

func hasNSQDelDec() bool { return useNEON }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int {
	if c.order < 8 { // the kernel treats the first pair of rows and the last two apart
		return 0
	}
	return nsqDelDecNEON(d, c)
}
