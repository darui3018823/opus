package kernels

import "math"

// The trellis search of silk_NLSF_del_dec_quant (silk/NLSF_del_dec_quant.c).

const (
	// NLSFMaxOrder is the largest LPC order the search takes.
	NLSFMaxOrder = 16

	nlsfMaxAmp    = 4   // NLSF_QUANT_MAX_AMPLITUDE
	nlsfMaxAmpExt = 10  // NLSF_QUANT_MAX_AMPLITUDE_EXT
	nlsfLevelAdj  = 102 // SILK_FIX_CONST(NLSF_QUANT_LEVEL_ADJ, 10)
	nlsfStates    = 4   // NLSF_QUANT_DEL_DEC_STATES
	nlsfMaxRate   = 280
	nlsfRateStep  = 43
)

// NLSFShape is what the search needs to know about a stage-1 vector.
type NLSFShape struct {
	pred  [NLSFMaxOrder]uint32  // prediction coefficient in the high half
	rates [NLSFMaxOrder][8]byte // rate of index v at v+4, for |v| < 4
	rest  [NLSFMaxOrder]int32   // least rate of all coefficients below
}

// Set fills s for the order len(predQ8) from the prediction coefficients and
// the rate table rows starting at ecIx, of nine rates each.
func (s *NLSFShape) Set(predQ8 []uint8, ecIx []int, ratesQ5 []uint8) {
	var rest int32
	for i, c := range predQ8 {
		row := ratesQ5[ecIx[i]:][:2*nlsfMaxAmp+1]
		s.pred[i] = uint32(c) << 16
		copy(s.rates[i][:], row)
		s.rest[i] = rest
		least := int32(nlsfMaxRate)
		for _, r := range row[1 : 2*nlsfMaxAmp] {
			least = min(least, int32(r))
		}
		rest += least
	}
}

// NLSFSearch holds the input of a search and the survivors of its steps.
type NLSFSearch struct {
	XQ10 [NLSFMaxOrder]int16 // residual to quantise
	WQ5  [NLSFMaxOrder]int32 // error weights, 0 to 32767

	StepQ16    int16 // quantisation step
	InvStepQ6  int16 // its inverse
	MuQ20      int32 // rate weight, 0 to 32767
	Limit      int64 // results of at least this are of no interest
	sel        [NLSFMaxOrder][nlsfStates]uint32
	ind        [NLSFMaxOrder][nlsfStates]int16
	order, end int
}

// Status values of NLSFSearch.Run.
const (
	NLSFFound     = iota // rd is the result, below Limit or not
	NLSFAbandoned        // the result would be at least Limit
	NLSFOverflow         // a cost left the int32 range
)

// Run quantises the first order values of XQ10 (3 to 16) and returns the
// cost of the best path in Q25. It gives up as soon as the cost cannot end
// below Limit, which requires costs that do not overflow; math.MaxInt64
// disables that. NLSFOverflow reports that a cost was negative; the result
// is then undefined.
func (s *NLSFSearch) Run(shape *NLSFShape, order int) (rd int32, status int) {
	_ = s.XQ10[:order][2]
	var best int
	rd, best = nlsfSearchArch(s, shape, order)
	s.order, s.end = order, best
	switch best {
	case -1:
		return 0, NLSFAbandoned
	case -2:
		return 0, NLSFOverflow
	}
	return rd, NLSFFound
}

// Path writes the indices of the path found by the last Run to raw.
func (s *NLSFSearch) Path(raw []int) {
	raw = raw[:s.order]
	p := s.end & 3
	for i := range raw {
		c := s.sel[i][p] & 7
		p = int(c & 3)
		raw[i] = int(s.ind[i][p]) + int(c>>2)
	}
}

// nlsfSearchGeneric returns the cost and state of the best path, or the
// state -1 for an abandoned and -2 for an overflowing search.
//
// The low half of a state holds the candidate (0 to 7) it came from: the
// parent state plus four if the index was rounded up. Its high half is the
// quantised value.
func nlsfSearchGeneric(s *NLSFSearch, shape *NLSFShape, order int) (int32, int) {
	var state [nlsfStates]uint32
	var rd [nlsfStates]int32
	var sign int32
	for i := order - 1; i >= 0; i-- {
		var st [2 * nlsfStates]uint32
		var cost [2 * nlsfStates]int32
		in := int32(s.XQ10[i])
		for j := 0; j < nlsfStates; j++ {
			pred := int32(state[j]) >> 16 * int32(shape.pred[i]>>16) >> 8
			res := min(max(in-pred, math.MinInt16), math.MaxInt16)
			ind := min(max(res*int32(s.InvStepQ6)>>16, -nlsfMaxAmpExt), nlsfMaxAmpExt-1)
			s.ind[i][j] = int16(ind)
			for k := int32(0); k < 2; k++ {
				v := ind + k
				level := v << 10
				a := v
				if v > 0 {
					level -= nlsfLevelAdj
				} else if v < 0 {
					level += nlsfLevelAdj
					a = -v
				}
				rate := int32(nlsfMaxRate + nlsfRateStep*(a-nlsfMaxAmp))
				if a < nlsfMaxAmp {
					rate = int32(shape.rates[i][(v+nlsfMaxAmp)&7])
				}
				out := int16(level*int32(s.StepQ16)>>16 + pred)
				diff := int32(int16(in - int32(out)))
				c := j + int(k)*nlsfStates
				st[c] = uint32(c) | uint32(out)<<16
				cost[c] = rd[j] + diff*diff*s.WQ5[i] + int32(int16(s.MuQ20))*rate
				sign |= cost[c]
			}
		}
		switch i {
		case order - 1: // one state so far
			state = [nlsfStates]uint32{st[0], st[4], st[1], st[5]}
			rd = [nlsfStates]int32{cost[0], cost[4], cost[1], cost[5]}
			s.sel[i] = state
			continue
		case order - 2: // two states so far
			state = [nlsfStates]uint32{st[0], st[1], st[4], st[5]}
			rd = [nlsfStates]int32{cost[0], cost[1], cost[4], cost[5]}
			s.sel[i] = state
			continue
		}

		// Keep the better candidate of every state, then swap the worst
		// kept for the best dropped ones while that helps.
		var high [nlsfStates]uint32
		var keyLow, keyHigh [nlsfStates]int32
		for j := range state {
			a, b := j, j+nlsfStates
			if cost[a] > cost[b] {
				a, b = b, a
			}
			state[j], high[j] = st[a], st[b]
			rd[j], keyLow[j], keyHigh[j] = cost[a], cost[a], cost[b]
		}
		for {
			from, to := 0, 0
			for j := 1; j < nlsfStates; j++ {
				if keyHigh[j] < keyHigh[from] {
					from = j
				}
				if keyLow[j] > keyLow[to] {
					to = j
				}
			}
			if keyHigh[from] >= keyLow[to] {
				break
			}
			state[to], rd[to] = high[from], keyHigh[from]
			keyLow[to], keyHigh[from] = 0, math.MaxInt32
		}
		s.sel[i] = state

		least := int64(min(rd[0], rd[1], rd[2], rd[3]))
		if least+int64(shape.rest[i])*int64(s.MuQ20) >= s.Limit {
			return 0, -1
		}
	}
	if sign < 0 {
		return 0, -2
	}
	best := 0
	for j, v := range rd {
		if v < rd[best] {
			best = j
		}
	}
	return rd[best], best
}
