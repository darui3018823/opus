//go:build !(arm64 && go1.27) || purego

package kernels

func lpcInvPredGainQ12Arch(aQ12 []int16, order int) (int32, bool) { return 0, false }
