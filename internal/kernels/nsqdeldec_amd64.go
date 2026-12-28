//go:build amd64 && !purego

package kernels

// nsqWorkSize includes what it takes to align the working copies.
const nsqWorkSize = 2784 + 32

//go:noescape
func nsqDelDecAVX2(d *NSQDelDec, c *nsqCall) (done int)

func hasNSQDelDec() bool { return useAVX2 }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int { return nsqDelDecAVX2(d, c) }
