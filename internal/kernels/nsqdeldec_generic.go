//go:build (!amd64 && !(arm64 && go1.27)) || purego

package kernels

const nsqWorkSize = 0

func hasNSQDelDec() bool { return false }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int { return 0 }
