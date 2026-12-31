package kernels

// Kernels of the SILK encoder's analysis: the LTP residual, Burg's method,
// the polynomials of the LPC to NLSF conversion and the input downsampler.

// HasSILKAnalysis reports whether DecimateFold and PolyQ16 have vector
// versions on this CPU. Without them, plain loops at the callers are faster.
func HasSILKAnalysis() bool { return hasSILKAnalysis() }

// LTPResidual32 sets, for i < len(dst),
//
//	dst[i] = (x[i] - b[0]*past[i+4] - b[1]*past[i+3] - ... - b[4]*past[i]) * gain
//
// subtracting in this order.
func LTPResidual32(dst, x, past []float32, b *[5]float32, gain float32) {
	n := len(dst)
	if n == 0 {
		return
	}
	x, past = x[:n], past[:n+4]
	for i := ltpResidual32Arch(dst, x, past, b, gain); i < n; i++ {
		w := past[i:][:5]
		v := x[i] - float32(b[0]*w[4])
		v -= float32(b[1] * w[3])
		v -= float32(b[2] * w[2])
		v -= float32(b[3] * w[1])
		v -= float32(b[4] * w[0])
		dst[i] = v * gain
	}
}

// FIRFold is a symmetric FIR filter of order 24 or 36, with the first half
// of its coefficients, for DecimateFold.
type FIRFold struct {
	order int
	coef  [24]int32
}

// Set prepares the filter with coefficients coef[0] to coef[order/2-1]. It
// reports whether the order is supported.
func (f *FIRFold) Set(coef []int16, order int) bool {
	if order != 24 && order != 36 {
		return false
	}
	*f = FIRFold{order: order}
	for i, c := range coef[:order/2] {
		f.coef[i] = int32(c)
	}
	return true
}

// DecimateFold filters buf at the positions 0, incQ16, 2*incQ16, ... in Q16:
// with w the samples from the integer part of the position on, dst[i] is
//
//	sum over j of (w[j]+w[order-1-j])*coef[j] >> 16
//
// in wrapping 32-bit arithmetic, rounded from Q6 and saturated.
func DecimateFold(dst []int16, buf []int32, f *FIRFold, incQ16 int32) {
	if len(dst) == 0 {
		return
	}
	if f.order == 0 || incQ16 < 0 || (incQ16 > 0 && int64(len(dst)-1) > (1<<31-1)/int64(incQ16)) {
		panic("kernels: DecimateFold without a filter or position out of range")
	}
	last := int64(len(dst)-1) * int64(incQ16)
	buf = buf[:int(last>>16)+f.order]
	if decimateFoldArch(dst, buf, f, incQ16) {
		return
	}
	half := f.order / 2
	coef := f.coef[:half]
	for i := range dst {
		w := buf[int(int32(i)*incQ16>>16):][:f.order]
		var res int32
		for j, c := range coef {
			res += int32(int64(w[j]+w[len(w)-1-j]) * int64(c) >> 16)
		}
		res = (res>>5 + 1) >> 1
		dst[i] = int16(min(max(res, -32768), 32767))
	}
}

// PolyQ16 evaluates two polynomials of degree dd <= 8 with coefficients in
// Q16 at four points each: p at x[0] to x[3] and q at x[4] to x[7]. x is in
// Q16, and every step is y = p[n] + (y*x >> 16) in wrapping 32-bit
// arithmetic.
func PolyQ16(y *[8]int32, p, q *[9]int32, x *[8]int32, dd int) {
	if dd < 0 || dd > 8 {
		panic("kernels: PolyQ16 degree out of range")
	}
	if polyQ16Arch(y, p, q, x, dd) {
		return
	}
	for i := range y {
		c := p
		if i >= 4 {
			c = q
		}
		v := c[dd]
		for n := dd - 1; n >= 0; n-- {
			v = c[n] + int32(int64(v)*int64(x[i])>>16)
		}
		y[i] = v
	}
}

// BurgOrder is the largest order Burg supports.
const BurgOrder = 24

// Burg holds the correlations of silk_burg_modified_FLP, for up to four
// subframes. Entries past the current order are zero.
type Burg struct {
	CFirst, CLast [BurgOrder + 8]float64 // rows of the correlation matrix
	CAf, CAb      [BurgOrder + 8]float64 // C * Af, C * flipud(Af)
	Af            [BurgOrder + 8]float64

	// The first and last samples of the subframes. Sample i of subframe s
	// is headT[i][s] and head[s][BurgOrder-1-i], the i-th from its end
	// tailT[i][s] and tail[s][BurgOrder-1-i]. Zeros follow.
	headT, tailT [BurgOrder][4]float64
	head, tail   [4][BurgOrder + 8]float32

	subframes int
}

// Load clears b and takes the edges of the subframes from x, which holds
// nb subframes of n samples.
func (b *Burg) Load(x []float32, n, nb, order int) {
	if nb < 0 || nb > 4 || order < 0 || order > BurgOrder {
		panic("kernels: Burg shape out of range")
	}
	*b = Burg{subframes: nb}
	for s := 0; s < nb; s++ {
		xs := x[s*n:][:n]
		first, last := xs[:order], xs[n-order:]
		for i, v := range first {
			b.headT[i][s] = float64(v)
			b.head[s][BurgOrder-1-i] = v
		}
		copy(b.tail[s][BurgOrder-order:], last)
		for i, v := range last {
			b.tailT[order-1-i][s] = float64(v)
		}
	}
}

// Step updates the first n entries of CFirst and CLast and the first n+1 of
// CAf and CAb for the prediction order n.
func (b *Burg) Step(n int) {
	if n < 0 || n >= BurgOrder || b.subframes < 0 || b.subframes > 4 {
		panic("kernels: Burg order out of range")
	}
	if burgStepArch(b, n) {
		return
	}
	for s := 0; s < b.subframes; s++ {
		head, tail := b.head[s][BurgOrder-1-n:][:n+1], b.tail[s][BurgOrder-1-n:][:n+1]
		xn, xlast := head[0], tail[0]
		tmp1, tmp2 := float64(xn), float64(xlast)
		cf, cl, af := b.CFirst[:n], b.CLast[:n], b.Af[:n]
		for k := range af {
			h, t := head[k+1], tail[k+1]
			cf[k] -= float64(float32(xn * h))
			cl[k] -= float64(float32(xlast * t))
			tmp1 += float64(float64(h) * af[k])
			tmp2 += float64(float64(t) * af[k])
		}
		caf, cab := b.CAf[:n+1], b.CAb[:n+1]
		for k, h := range head {
			caf[k] -= float64(tmp1 * float64(h))
			cab[k] -= float64(tmp2 * float64(tail[k]))
		}
	}
}

// ResamplerAR2 runs silk_resampler_private_AR2 over in, writing Q8 outputs to
// outQ8 and updating the two-element IIR state s in place.
func ResamplerAR2(outQ8 []int32, in []int16, s *[2]int32, a0, a1 int16) {
	if len(in) == 0 {
		return
	}
	outQ8 = outQ8[:len(in)]
	if resamplerAR2Arch(outQ8, in, s, a0, a1) {
		return
	}
	ca0, ca1 := int64(a0), int64(a1)
	s0, s1 := s[0], s[1]
	for k, v := range in {
		out32 := s0 + int32(v)<<8
		outQ8[k] = out32
		x := int64(out32 << 2)
		s0 = s1 + int32((x*ca0)>>16)
		s1 = int32((x * ca1) >> 16)
	}
	s[0], s[1] = s0, s1
}
