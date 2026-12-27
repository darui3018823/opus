package kernels

import "math"

// PVQMaxN is the longest vector PVQPulses handles in one call.
const PVQMaxN = 176

// PVQSearch is op_pvq_search's working storage. X holds the target's
// magnitudes and Y twice the pulse count of every bin, both padded to a
// multiple of eight lanes by Load.
type PVQSearch struct {
	X, Y [PVQMaxN]float32
	neg  [PVQMaxN]int32 // -1 where the target is below zero, else 0
}

// Load starts a search for the target x without pulses. Only values below
// zero change their sign (not -0 or NaN), as with "if v < 0 { v = -v }". In
// the lanes after x, a zero magnitude over an infinite energy scores zero,
// so padding is never picked.
func (s *PVQSearch) Load(x []float32) {
	n := len(x)
	if n > PVQMaxN {
		panic("kernels: bad PVQ length")
	}
	if n == 0 || pvqLoadArch(s, x) {
		return
	}
	// Branch-free: the signs of a band are close to random.
	mag, neg := s.X[:n], s.neg[:n]
	for j, v := range x {
		var m int32
		if v < 0 {
			m = -1
		}
		neg[j] = m
		mag[j] = math.Float32frombits(math.Float32bits(v) ^ uint32(m)&(1<<31))
	}
	clear(s.Y[:n])
	for j := n; j&7 != 0; j++ {
		s.X[j] = 0
		s.Y[j] = float32(math.Inf(1))
	}
}

// Pulses writes the pulse counts of the search with the signs of the target.
func (s *PVQSearch) Pulses(iy []int32) {
	n := len(iy)
	if n == 0 || pvqPulsesArch(s, iy) {
		return
	}
	y, neg := s.Y[:n], s.neg[:n]
	for j := range iy {
		m := neg[j]
		iy[j] = (int32(y[j])>>1 ^ m) - m
	}
}

// Place adds pulses one at a time, each on the bin that maximises
// (xy+X[j])^2 / (yy+Y[j]), as the greedy loop of libopus op_pvq_search_c
// does, and returns the updated yy. xy and yy are the correlation and the
// energy of the pulses placed so far. Load must have been called with n bins.
//
// The scalar loop keeps the first bin that wins a cross-multiplied
// comparison against the running best. That order only matters when two bins
// score almost the same, so the vector kernel divides, takes the maximum of
// all lanes, and accepts it only if every other lane is smaller by more than
// the rounding error of the scalar comparison. Otherwise, and for NaN,
// infinite or tiny scores, it stops and the scalar step places that pulse.
func (s *PVQSearch) Place(n, pulses int, xy, yy float32) float32 {
	if n <= 0 || n > PVQMaxN {
		panic("kernels: bad PVQ length")
	}
	for pulses > 0 {
		if hasPVQ() {
			pulses, xy, yy = pvqPlaceArch(s, n, pulses, xy, yy)
			if pulses == 0 {
				break
			}
		}
		xy, yy = s.placeOneGeneric(n, xy, yy)
		pulses--
	}
	return yy
}

// placeOneGeneric is one iteration of op_pvq_search_c's greedy loop.
func (s *PVQSearch) placeOneGeneric(n int, xy, yy float32) (float32, float32) {
	x, y := s.X[:n], s.Y[:n]
	y = y[:len(x)]
	// The squared magnitude term gets added anyway, so we might as well add
	// it outside the loop.
	yy += 1
	bestID := 0
	// Approximate score: we maximise Rxy/sqrt(Ryy) (we're guaranteed that
	// Rxy is positive because the sign is pre-computed).
	rxy := xy + x[0]
	bestNum := float32(rxy * rxy)
	bestDen := yy + y[0]
	for j := 1; j < len(x); j++ {
		rxy = xy + x[j]
		ryy := yy + y[j]
		rxy = float32(rxy * rxy)
		// num/den >= best_num/best_den without any division.
		if float32(bestDen*rxy) > float32(ryy*bestNum) {
			bestDen = ryy
			bestNum = rxy
			bestID = j
		}
	}
	xy += x[bestID]
	yy += y[bestID]
	y[bestID] += 2
	return xy, yy
}
