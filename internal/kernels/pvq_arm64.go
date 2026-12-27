//go:build arm64 && go1.27 && !purego

package kernels

// pvqPlaceNEON places pulses on the blocks*8 padded lanes at s until none
// are left or a pulse needs the scalar step, and returns how many are left.
//
//go:noescape
func pvqPlaceNEON(s *PVQSearch, blocks, pulses int, xy, yy float32) (left int, xyOut, yyOut float32)

func hasPVQ() bool { return useNEON }

func pvqPlaceArch(s *PVQSearch, n, pulses int, xy, yy float32) (int, float32, float32) {
	return pvqPlaceNEON(s, (n+7)/8, pulses, xy, yy)
}

func pvqLoadArch(s *PVQSearch, x []float32) bool { return false }

func pvqPulsesArch(s *PVQSearch, iy []int32) bool { return false }
