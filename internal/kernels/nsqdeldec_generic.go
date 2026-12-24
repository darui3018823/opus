//go:build !amd64 || purego

package kernels

func hasNSQDelDec() bool { return false }

func nsqDelDecArch(d *NSQDelDec, c *nsqCall) int { return 0 }
