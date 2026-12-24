//go:build amd64 && !purego

package kernels

//go:noescape
func nsqDelDecAVX2(d *NSQDelDec, c *nsqCall) (done int)

func hasNSQDelDec() bool { return useAVX2 }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int { return nsqDelDecAVX2(d, c) }
