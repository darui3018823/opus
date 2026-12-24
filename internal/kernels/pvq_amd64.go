//go:build amd64 && !purego

package kernels

var useAVX2 = useAVX && cpuHasAVX2()

func cpuHasAVX2() bool {
	maxID, _, _, _ := cpuid(0, 0)
	if maxID < 7 {
		return false
	}
	_, ebx7, _, _ := cpuid(7, 0)
	return ebx7&(1<<5) != 0
}

// pvqPlaceAVX2 places pulses on the blocks*8 padded lanes at s until none
// are left or a pulse needs the scalar step, and returns how many are left.
//
//go:noescape
func pvqPlaceAVX2(s *PVQSearch, blocks, pulses int, xy, yy float32) (left int, xyOut, yyOut float32)

func hasPVQ() bool { return useAVX2 }

func pvqPlaceArch(s *PVQSearch, n, pulses int, xy, yy float32) (int, float32, float32) {
	return pvqPlaceAVX2(s, (n+7)/8, pulses, xy, yy)
}
