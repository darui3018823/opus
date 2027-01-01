//go:build amd64 && !purego

package kernels

var (
	useAVX2   = useAVX && cpuHasAVX2()
	usePOPCNT = cpuHasPOPCNT()
)

func cpuHasAVX2() bool {
	maxID, _, _, _ := cpuid(0, 0)
	if maxID < 7 {
		return false
	}
	_, ebx7, _, _ := cpuid(7, 0)
	return ebx7&(1<<5) != 0
}

func cpuHasPOPCNT() bool {
	maxID, _, _, _ := cpuid(0, 0)
	if maxID < 1 {
		return false
	}
	_, _, ecx1, _ := cpuid(1, 0)
	return ecx1&(1<<23) != 0
}

// pvqIndex is the bin number of every lane.
var pvqIndex = func() (t [PVQMaxN]uint32) {
	for j := range t {
		t[j] = uint32(j)
	}
	return t
}()

// pvqPlaceAVX2 places pulses on the blocks*8 padded lanes at s until none
// are left or a pulse needs the scalar step, and returns how many are left.
//
//go:noescape
func pvqPlaceAVX2(s *PVQSearch, blocks, pulses int, xy, yy float32) (left int, xyOut, yyOut float32)

func hasPVQ() bool { return useAVX2 && usePOPCNT }

func pvqPlaceArch(s *PVQSearch, n, pulses int, xy, yy float32) (int, float32, float32) {
	return pvqPlaceAVX2(s, (n+7)/8, pulses, xy, yy)
}

//go:noescape
func pvqLoadAVX2(s *PVQSearch, x *float32, n int)

//go:noescape
func pvqPulsesAVX2(s *PVQSearch, iy *int32, n int)

func pvqLoadArch(s *PVQSearch, x []float32) bool {
	if !useAVX2 {
		return false
	}
	pvqLoadAVX2(s, &x[0], len(x))
	return true
}

func pvqPulsesArch(s *PVQSearch, iy []int32) bool {
	if !useAVX2 {
		return false
	}
	_ = s.Y[len(iy)-1]
	pvqPulsesAVX2(s, &iy[0], len(iy))
	return true
}
