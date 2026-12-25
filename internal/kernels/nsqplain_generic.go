//go:build !amd64 || purego

package kernels

func (s *NSQPlain) runArch(n int, c *NSQPlainCall) bool { return false }
