package kernels

// NSQPlainMax is the longest subframe NSQPlain takes and nsqPlainPast the
// number of earlier samples in front of it: 16 for the filters and 2 so that
// the kernel can load whole vectors.
const (
	NSQPlainMax  = 80
	nsqPlainPast = 18
)

// NSQPlain is silk_noise_shape_quantizer for one subframe. The shaping filter
// is not warped, so its delay line needs no shifting: both filters read the
// last 16 samples of a buffer that the loop appends to.
type NSQPlain struct {
	X    [NSQPlainMax]int32                // x_Q10
	SLPC [nsqPlainPast + NSQPlainMax]int32 // sLPC_Q14, the subframe from index nsqPlainPast on
	Diff [nsqPlainPast + NSQPlainMax]int32 // sDiff_shp_Q14, likewise
	LFAR int32                             // sLF_AR_shp_Q14
	Seed int32                             // rand_seed

	pulse [NSQPlainMax]int16

	// The quantizer: level[v+32] is the reconstruction for the pulse v in
	// Q14, and v+1 is better than v if twice the residual is above
	// above[v+32].
	level             [64]int32
	above             [64]int32
	offsetQ10, lambda int32
	rdo               int32
	ready             bool

	lpcEven, lpcOdd [8]int64 // coefficients for the samples 2 to 17 back, times 65536
	arEven, arOdd   [8]int64
	lpc0, lpc1      int64 // those of the last two samples
	ar0, ar1        int64
	lpcHalf, arHalf int32
	b               [4]int64
	b0              int64
	harmLo, harmHi  int64
	tilt            int64
	lfLo, lfHi      int64
	gain            [4]int64
	shp, pred       *int32
	shpLag, predLag *int32 // nil without harmonic shaping and prediction
	xq              *int16
	length          int
	ltp, ltp2       int32
}

// NSQPlainCall has the parameters of a subframe that are not part of the
// state. The results for sample i go to index i of Pulses and XQ, and to
// ShpPos+i and PredPos+i of ShpQ14 and PredQ15.
type NSQPlainCall struct {
	Pulses  []int16
	XQ      []int16
	ShpQ14  []int32 // sLTP_shp_Q14
	ShpPos  int     // at least 1
	PredQ15 []int32 // sLTP_Q15
	PredPos int

	Voiced         bool
	Lag            int
	BQ14           *[5]int16
	AQ12, ARQ13    []int16 // at most 16 each
	HarmQ14        int32
	TiltQ14, LFQ14 int32
	GainQ10        int32
}

// SetQuantizer prepares the decisions between two levels, for offsets from 0
// to 400 and a Lambda_Q10 of 16 bits.
//
// The C code computes q1_Q10 and q2_Q10, two neighbouring levels around the
// residual r_Q10, and their costs |q|*lambda + (r-q)^2. The second is the lower
// one if
//
//	(|q2|-|q1|)*lambda < (q2-q1) * (2*r - q1 - q2)
//
// so for every q1 there is a bound for 2*r. The products of the C code are
// below 2^30, so its sums do not wrap either.
func (s *NSQPlain) SetQuantizer(offsetQ10, lambdaQ10 int32) {
	if s.ready && s.offsetQ10 == offsetQ10 && s.lambda == lambdaQ10 {
		return
	}
	if offsetQ10 < 0 || offsetQ10 > 400 || lambdaQ10 < 0 || lambdaQ10 > 1<<15-1 {
		panic("kernels: quantizer out of range")
	}
	s.ready, s.offsetQ10, s.lambda = true, offsetQ10, lambdaQ10
	s.rdo = 0
	if lambdaQ10 > 2048 {
		s.rdo = lambdaQ10/2 - 512
	}
	const adjust = 80 // QUANT_LEVEL_ADJUST_Q10
	for i := range s.level {
		q := int32(i-32)*1024 + offsetQ10
		if i > 32 {
			q -= adjust
		} else if i < 32 {
			q += adjust
		}
		s.level[i] = q << 4
	}
	for i := range s.above[:63] {
		q1, q2 := s.level[i]>>4, s.level[i+1]>>4
		switch {
		case i >= 32:
			s.above[i] = q1 + q2 + lambdaQ10
		case i < 31:
			s.above[i] = q1 + q2 - lambdaQ10
		default: // from -1 to 0, where |q2|-|q1| = q2+q1
			d := q2 - q1
			n := (d + lambdaQ10) * (q1 + q2)
			t := n / d
			if t*d > n {
				t--
			}
			s.above[i] = t
		}
	}
}

// Run quantizes the first n samples of X.
func (s *NSQPlain) Run(n int, c *NSQPlainCall) {
	if n < 1 || n > NSQPlainMax || len(c.AQ12) > 16 || len(c.ARQ13) > 16 || !s.ready {
		panic("kernels: bad NSQ subframe")
	}
	_, _ = c.Pulses[:n], c.XQ[:n]
	_ = c.ShpQ14[c.ShpPos-1 : c.ShpPos+n]
	_ = c.PredQ15[c.PredPos : c.PredPos+n]
	if c.Lag > 0 {
		_ = c.ShpQ14[c.ShpPos-c.Lag+1-2 : c.ShpPos-c.Lag+1+n]
	}
	if c.Voiced {
		_ = c.PredQ15[c.PredPos-c.Lag+2-4 : c.PredPos-c.Lag+2+n]
	}
	if !s.runArch(n, c) {
		s.runGeneric(n, c)
	}
}

func (s *NSQPlain) runGeneric(n int, c *NSQPlainCall) {
	// Coefficients in the order of the buffers
	var a, ar [16]int32
	for i, v := range c.AQ12 {
		a[15-i] = int32(v)
	}
	for i, v := range c.ARQ13 {
		ar[15-i] = int32(v)
	}
	lpcHalf, arHalf := int32(len(c.AQ12)>>1), int32(len(c.ARQ13)>>1)
	pulses, xq := c.Pulses[:n], c.XQ[:n]
	shp := c.ShpQ14[c.ShpPos : c.ShpPos+n]
	pred := c.PredQ15[c.PredPos : c.PredPos+n]
	var shpLag, predLag []int32
	if c.Lag > 0 {
		shpLag = c.ShpQ14[c.ShpPos-c.Lag+1-2 : c.ShpPos-c.Lag+1+n]
	}
	if c.Voiced {
		predLag = c.PredQ15[c.PredPos-c.Lag+2-4 : c.PredPos-c.Lag+2+n]
	}
	harmLo, harmHi := int32(int16(c.HarmQ14)), c.HarmQ14>>16
	tilt, lfLo, lfHi := int32(int16(c.TiltQ14)), int32(int16(c.LFQ14)), c.LFQ14>>16
	seed, lfAR, lastShp := s.Seed, s.LFAR, c.ShpQ14[c.ShpPos-1]
	for i, x := range s.X[:n] {
		seed = int32(uint32(seed)*196314165 + 907633515)
		sign := seed >> 31

		w := (*[16]int32)(s.SLPC[i+nsqPlainPast-16:])
		lpcPred := lpcHalf
		if len(c.AQ12) > 10 {
			lpcPred += smulww(w[0], a[0]) + smulww(w[1], a[1]) + smulww(w[2], a[2]) +
				smulww(w[3], a[3]) + smulww(w[4], a[4]) + smulww(w[5], a[5])
		}
		lpcPred += smulww(w[6], a[6]) + smulww(w[7], a[7]) + smulww(w[8], a[8]) + smulww(w[9], a[9]) + smulww(w[10], a[10]) +
			smulww(w[11], a[11]) + smulww(w[12], a[12]) + smulww(w[13], a[13]) + smulww(w[14], a[14]) + smulww(w[15], a[15])

		w = (*[16]int32)(s.Diff[i+nsqPlainPast-16:])
		nAR := arHalf
		if len(c.ARQ13) > 14 {
			nAR += smulww(w[0], ar[0]) + smulww(w[1], ar[1])
		}
		if len(c.ARQ13) > 12 {
			nAR += smulww(w[2], ar[2]) + smulww(w[3], ar[3])
		}
		nAR += smulww(w[4], ar[4]) + smulww(w[5], ar[5]) + smulww(w[6], ar[6]) + smulww(w[7], ar[7]) + smulww(w[8], ar[8]) +
			smulww(w[9], ar[9]) + smulww(w[10], ar[10]) + smulww(w[11], ar[11]) + smulww(w[12], ar[12]) + smulww(w[13], ar[13]) +
			smulww(w[14], ar[14]) + smulww(w[15], ar[15])
		nAR = nAR<<1 + smulww(lfAR, tilt)
		nLF := smulww(lastShp, lfLo) + smulww(lfAR, lfHi)

		var ltp int32 // LTP_pred_Q13
		if predLag != nil {
			p := (*[5]int32)(predLag[i:])
			ltp = 2 + smulww(p[4], int32(c.BQ14[0])) + smulww(p[3], int32(c.BQ14[1])) + smulww(p[2], int32(c.BQ14[2])) +
				smulww(p[1], int32(c.BQ14[3])) + smulww(p[0], int32(c.BQ14[4]))
		}
		t := lpcPred<<2 - nAR - nLF
		if shpLag != nil {
			p := (*[3]int32)(shpLag[i:])
			nLTP := smulww(addSat32(p[2], p[0]), harmLo) + smulww(p[1], harmHi)
			t = int32((int64(ltp-nLTP<<1+t<<1) + 4) >> 3)
		} else {
			t = int32((int64(t) + 2) >> 2)
		}
		r := x - t
		r = (r ^ sign) - sign
		r = min(max(r, -31<<10), 30<<10)

		d := r - s.offsetQ10
		if s.rdo > 0 {
			d -= min(max(d-d>>31, -s.rdo), s.rdo)
		}
		v := d >> 10
		if 2*r > s.above[(v+32)&63] {
			v++
		}
		pulses[i] = int16(v)
		seed += v

		exc := (s.level[(v+32)&63] ^ sign - sign) + ltp<<1
		xqQ14 := exc + lpcPred<<4
		diff := xqQ14 - x<<4
		lfAR = diff - nAR<<2
		lastShp = lfAR - nLF<<2
		s.SLPC[i+nsqPlainPast] = xqQ14
		s.Diff[i+nsqPlainPast] = diff
		shp[i] = lastShp
		pred[i] = exc << 1
		out := (smulww(xqQ14, c.GainQ10)>>7 + 1) >> 1
		xq[i] = int16(min(max(out, -1<<15), 1<<15-1))
	}
	s.Seed, s.LFAR = seed, lfAR
}

// Next moves the last 16 samples of the first n of SLPC and Diff to the
// front, for the next subframe.
func (s *NSQPlain) Next(n int) {
	copy(s.SLPC[:nsqPlainPast], s.SLPC[n:n+nsqPlainPast])
	copy(s.Diff[:nsqPlainPast], s.Diff[n:n+nsqPlainPast])
}

// Scale multiplies the states by a gain in Q16.
func (s *NSQPlain) Scale(gain int32) {
	s.LFAR = smulww(s.LFAR, gain)
	ScaleQ16(s.SLPC[:nsqPlainPast], gain)
	ScaleQ16(s.Diff[:nsqPlainPast], gain)
}

// NSQPlainSaved is the state of an NSQPlain between two subframes.
type NSQPlainSaved struct {
	slpc, diff [nsqPlainPast]int32
	lfAR, seed int32
}

// Save stores the state in d, for Restore. Neither is valid before Next.
func (s *NSQPlain) Save(d *NSQPlainSaved) {
	d.slpc, d.diff = [nsqPlainPast]int32(s.SLPC[:]), [nsqPlainPast]int32(s.Diff[:])
	d.lfAR, d.seed = s.LFAR, s.Seed
}

// Restore brings back the state of Save.
func (s *NSQPlain) Restore(d *NSQPlainSaved) {
	copy(s.SLPC[:], d.slpc[:])
	copy(s.Diff[:], d.diff[:])
	s.LFAR, s.Seed = d.lfAR, d.seed
}
