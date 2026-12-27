package kernels

// The CELT pitch pre- and post-filter (libopus comb_filter, float build) on
// a contiguous float32 buffer. The output y is either separate from x (the
// encoder's prefilter) or x[start:] itself (the decoder's postfilter). In
// place, output sample i reads samples back to i - period - 2 that the
// filter has already written, so it is recursive, but with period >= 6 the
// four outputs of a block read only samples before the block, and four
// consecutive outputs can run in lanes.

// CombGains are the six products gain*tap of comb_filter: g00..g02 for
// the old period and tapset, g10..g12 for the new.
type CombGains [6]float32

func combCheck(y, x []float32, start, n, period int) {
	// Every comparison is between values already known to be in range, so
	// no argument can overflow its way past the check.
	if n < 0 || start < 0 || start > len(x) || n > len(x) ||
		period < combMinPeriodForLanes || period > start-2 {
		panic("kernels: comb filter reads before the buffer")
	}
	_, _ = x[start+n-1], y[n-1]
}

// combMinPeriodForLanes keeps a block of four from reading its own outputs.
const combMinPeriodForLanes = 6

// CombConst filters x[start:start+n] into y[:n] with a fixed period. With i
// the position in x:
//
//	x[i] + g0*x[i-p] + g1*(x[i-p+1] + x[i-p-1]) + g2*(x[i-p+2] + x[i-p-2])
//
// each product rounded and the terms added in that order.
func CombConst(y, x []float32, start, n, period int, g0, g1, g2 float32) {
	if n <= 0 {
		return
	}
	combCheck(y, x, start, n, period)
	done := combConstArch(y, x, start, n, period, g0, g1, g2)
	CombConstGeneric(y[done:], x, start+done, n-done, period, g0, g1, g2)
}

// CombConstGeneric is the pure Go reference for CombConst.
func CombConstGeneric(y, x []float32, start, n, period int, g0, g1, g2 float32) {
	for i := 0; i < n; i++ {
		pos := start + i
		b := pos - period
		v := x[pos]
		v += float32(g0 * x[b])
		v += float32(g1 * (x[b+1] + x[b-1]))
		v += float32(g2 * (x[b+2] + x[b-2]))
		y[i] = v
	}
}

// CombOverlap filters x[start:start+n] into y[:n] while crossfading from
// period p0 with gains g[0:3] to period p1 with gains g[3:6] over the
// squared window w[0:n] (f = w*w):
//
//	x[i] + ((1-f)*g00)*x[i-p0] + ((1-f)*g01)*(x[i-p0+1] + x[i-p0-1])
//	    + ((1-f)*g02)*(x[i-p0+2] + x[i-p0-2]) + (f*g10)*x[i-p1]
//	    + (f*g11)*(x[i-p1+1] + x[i-p1-1]) + (f*g12)*(x[i-p1+2] + x[i-p1-2])
func CombOverlap(y, x []float32, start, n, p0, p1 int, g *CombGains, w []float32) {
	if n <= 0 {
		return
	}
	combCheck(y, x, start, n, p0)
	combCheck(y, x, start, n, p1)
	_ = w[n-1]
	done := combOverlapArch(y, x, start, n, p0, p1, g, w)
	combOverlapGeneric(y, x, start, n, p0, p1, g, w, done)
}

// CombOverlapGeneric is the pure Go reference for CombOverlap.
func CombOverlapGeneric(y, x []float32, start, n, p0, p1 int, g *CombGains, w []float32) {
	combOverlapGeneric(y, x, start, n, p0, p1, g, w, 0)
}

func combOverlapGeneric(y, x []float32, start, n, p0, p1 int, g *CombGains, w []float32, from int) {
	for i := from; i < n; i++ {
		pos := start + i
		f := float32(w[i] * w[i])
		omf := float32(1) - f
		b0, b1 := pos-p0, pos-p1
		v := x[pos]
		v += float32(float32(omf*g[0]) * x[b0])
		v += float32(float32(omf*g[1]) * (x[b0+1] + x[b0-1]))
		v += float32(float32(omf*g[2]) * (x[b0+2] + x[b0-2]))
		v += float32(float32(f*g[3]) * x[b1])
		v += float32(float32(f*g[4]) * (x[b1+1] + x[b1-1]))
		v += float32(float32(f*g[5]) * (x[b1+2] + x[b1-2]))
		y[i] = v
	}
}
