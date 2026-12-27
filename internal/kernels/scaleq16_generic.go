//go:build (!amd64 && !(arm64 && go1.27)) || purego

package kernels

func scaleQ16Arch(x []int32, gain int32) int { return 0 }

func scaleRowsQ16Arch(rows [][4]int32, gain int32) int { return 0 }

func scaleInt16Q16Arch(dst []int32, src []int16, gain int32) int { return 0 }
