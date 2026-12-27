//go:build arm64 && go1.27 && !purego

package kernels

//go:noescape
func nsqDelDecNEON(d *NSQDelDec, c *nsqCall) (done int)

func hasNSQDelDec() bool { return useNEON }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int { return nsqDelDecNEON(d, c) }
