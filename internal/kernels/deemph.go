package kernels

import "math"

const (
	deemphCoef  = 27853.0 / 32768 // the filter of CELT's 48 kHz mode
	deemphSmall = 1e-30           // VERY_SMALL
	deemphScale = 1.0 / 32768

	// deemphWarm is how many samples before its start a segment is begun
	// with a zero state. The filter forgets: a wrong state fades by
	// deemphCoef a sample and, about 100 samples later, it usually disappears
	// in the rounding altogether.
	deemphWarm = 144

	// deemphMin is the shortest frame that is split.
	deemphMin = 480
)

// Deemphasis2 is the full-rate deemphasis of a stereo CELT frame. For each
// channel c, with v its next input:
//
//	y = v + 1e-30 + mem[c]            (accum: y = v + mem[c] + 1e-30)
//	mem[c] = 0.85 * y
//	out[2*i+c] = y / 32768
//
// Every sample waits for the one before it, so the accelerated version runs
// four segments of the frame at once, the later ones from guessed states. A
// segment whose guess, bit for bit, is not the state in which its predecessor
// ended is computed again; so the result is always that of the serial loop.
func Deemphasis2(out, x0, x1 []float32, mem *[2]float32, accum bool) {
	n := len(x0)
	x1 = x1[:n]
	out = out[:2*n]
	seg := n / 4
	// In silence a restarted filter need not meet the old state again.
	if n < deemphMin || n%8 != 0 || x0[seg] == 0 && x1[seg] == 0 {
		deemphasis2Generic(out, x0, x1, mem, accum)
		return
	}
	// The segments' states: at the start of the warm-up, then at the start of
	// the segments, and at their ends.
	warm := min(deemphWarm, seg)
	var start, end [4][2]float32
	start[0] = *mem
	if warm == seg {
		start[1] = *mem // its warm-up is the whole first segment
	}
	if !deemphasis2Arch(out, x0, x1, warm, accum, &start, &end) {
		deemphasis2Generic(out, x0, x1, mem, accum)
		return
	}
	*mem = end[0]
	for k := 1; k < 4; k++ {
		if bitsEqual(start[k][0], mem[0]) && bitsEqual(start[k][1], mem[1]) {
			*mem = end[k]
			continue
		}
		deemphasis2Generic(out[2*k*seg:2*(k+1)*seg], x0[k*seg:(k+1)*seg], x1[k*seg:(k+1)*seg], mem, accum)
	}
}

func bitsEqual(a, b float32) bool { return math.Float32bits(a) == math.Float32bits(b) }

func deemphasis2Generic(out, x0, x1 []float32, mem *[2]float32, accum bool) {
	// The channels run side by side, so that the CPU can overlap their chains.
	m0, m1 := mem[0], mem[1]
	x1 = x1[:len(x0)]
	out = out[:2*len(x0)]
	if accum {
		for i, v0 := range x0 {
			y0 := v0 + m0
			y1 := x1[i] + m1
			y0 += deemphSmall
			y1 += deemphSmall
			m0 = float32(deemphCoef * y0)
			m1 = float32(deemphCoef * y1)
			o := out[2*i : 2*i+2 : 2*i+2]
			o[0] = y0 * deemphScale
			o[1] = y1 * deemphScale
		}
	} else {
		for i, v0 := range x0 {
			y0 := v0 + deemphSmall
			y1 := x1[i] + deemphSmall
			y0 += m0
			y1 += m1
			m0 = float32(deemphCoef * y0)
			m1 = float32(deemphCoef * y1)
			o := out[2*i : 2*i+2 : 2*i+2]
			o[0] = y0 * deemphScale
			o[1] = y1 * deemphScale
		}
	}
	mem[0], mem[1] = m0, m1
}
