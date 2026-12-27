package kernels

// ToneLags are the lags of the sums TransientForward gathers for
// tone_detect.
var ToneLags = [8]int{0, 1, 2, 4, 8, 16, 32, 64}

// TransientForward is the state of the serial recursions the CELT encoder
// runs over the pre-emphasised frame before anything else:
// transient_analysis' high-pass filter and forward masking pass for two
// channels, and the lag sums of tone_detect. Each of them advances once per
// one or two addition latencies, so running them in one loop costs no more
// than the slowest.
type TransientForward struct {
	H0, H1 [2]float32 // high-pass filter memory
	Mem    [2]float32 // forward masking memory
	Mean   [2]float32 // sum of the energies
	Lag    [8]float32 // sums of x[i]*x[i+ToneLags[k]]
}

// Run processes the channels a and b, which may be the same slice, from a
// zero state and sets t to the state after the last of the len(tmpA) sample
// pairs. For pair i of channel a, with y0 and y1 the outputs of the high-pass
// filter (1 - 2*z^-1 + z^-2) / (1 - z^-1 + .5*z^-2) (zero for the first six
// pairs, as the memory is not propagated),
//
//	e = y0*y0 + y1*y1;  Mean += e;  Mem = e + (1-decay)*Mem;  tmpA[i] = decay*Mem
//
// and likewise for b and tmpB. Lag receives the sums over i < lagEnd, added
// in index order.
func (t *TransientForward) Run(a, b, tmpA, tmpB []float32, decay float32, x []float32, lagEnd int) {
	*t = TransientForward{}
	n := len(tmpA)
	a, b, tmpB = a[:2*n], b[:2*n], tmpB[:n]
	if lagEnd < 0 || lagEnd > 0 && lagEnd > len(x)-ToneLags[len(ToneLags)-1] {
		panic("kernels: lag sums out of range")
	}
	const skip = 6 // pairs with zeroed output
	from := min(skip, n)
	t.forward(a[:2*from], b[:2*from], tmpA, tmpB, decay, 0)
	at := 0 // the lag sums so far
	if lagEnd >= 2*skip && n > skip {
		LagProducts(x[:2*skip], x, ToneLags[:], t.Lag[:])
		blocks := transientForwardArch(t, a[2*skip:], b[2*skip:], tmpA[skip:], tmpB[skip:], decay, x[2*skip:], lagEnd-2*skip)
		from += 2 * blocks
		at = 2 * from
	}
	t.forward(a[2*from:], b[2*from:], tmpA[from:], tmpB[from:], decay, 1)
	LagProducts(x[at:lagEnd], x[at:], ToneLags[:], t.Lag[:])
}

// forward runs the filter and the forward pass over a and b; keep is 0 to
// zero the filter's output and 1 to use it.
func (t *TransientForward) forward(a, b, tmpA, tmpB []float32, decay, keep float32) {
	n := len(a) / 2
	b, tmpA, tmpB = b[:len(a)], tmpA[:n], tmpB[:n]
	ha0, ha1, hb0, hb1 := t.H0[0], t.H1[0], t.H0[1], t.H1[1]
	memA, memB, meanA, meanB := t.Mem[0], t.Mem[1], t.Mean[0], t.Mean[1]
	rest := 1 - decay
	for i := range tmpA {
		a0, b0 := a[2*i], b[2*i]
		ya0, yb0 := ha0+a0, hb0+b0
		ha0, ha1 = float32(ha0-a0)+float32(0.5*ha1), a0-ha0
		hb0, hb1 = float32(hb0-b0)+float32(0.5*hb1), b0-hb0
		a1, b1 := a[2*i+1], b[2*i+1]
		ya1, yb1 := ha0+a1, hb0+b1
		ha0, ha1 = float32(ha0-a1)+float32(0.5*ha1), a1-ha0
		hb0, hb1 = float32(hb0-b1)+float32(0.5*hb1), b1-hb0
		if keep == 0 {
			ya0, ya1, yb0, yb1 = 0, 0, 0, 0
		}
		ea := float32(ya0*ya0) + float32(ya1*ya1)
		eb := float32(yb0*yb0) + float32(yb1*yb1)
		meanA += ea
		meanB += eb
		memA = ea + float32(rest*memA)
		memB = eb + float32(rest*memB)
		tmpA[i] = decay * memA
		tmpB[i] = decay * memB
	}
	t.H0, t.H1 = [2]float32{ha0, hb0}, [2]float32{ha1, hb1}
	t.Mem, t.Mean = [2]float32{memA, memB}, [2]float32{meanA, meanB}
}
