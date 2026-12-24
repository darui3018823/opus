package kernels

// NSQDelay is DECISION_DELAY, the length of the rings of NSQDelDec.
const NSQDelay = 40

// NSQDelDec holds the states of silk_NSQ_del_dec, one per lane.
//
// The rings keep the last NSQDelay samples of every state. When a state is
// replaced by a copy of another, only Lane is updated: the value of state k
// at sample r is, for each ring, Ring[r][Lane[r][k]]. The newest sample is
// always in the state's own lane.
type NSQDelDec struct {
	RandState [NSQDelay][4]int32
	QQ10      [NSQDelay][4]int32
	XQQ14     [NSQDelay][4]int32
	PredQ15   [NSQDelay][4]int32
	ShapeQ14  [NSQDelay][4]int32
	Lane      [NSQDelay][4]uint8
	GainQ10   [NSQDelay]int32 // the gain at each sample, common to all states

	LFARQ14  [4]int32
	DiffQ14  [4]int32
	Seed     [4]int32
	SeedInit [4]int32
	RDQ10    [4]int32
	SAR2Q14  [MaxShapeOrder][4]int32
	SLPCQ14  [LPCRows][4]int32 // the newest sample is row 15 between subframes

	// Working copies of the kernel in int64: t is SAR2Q14, p the terms of
	// the warped filter described at warpedWarpMax, h SLPCQ14, ar the
	// shaping and a the reversed prediction coefficients. ar and a are
	// shifted left by 16 bits, which puts bits 16 to 47 of a product with
	// them in its high half.
	t, p, ar [MaxShapeOrder][4]int64
	h        [LPCRows][4]int64
	a        [16][4]int64
}

// The kernel runs the chain of the warped filter, where every step waits for
// the one before, in general registers, because IMULQ has a shorter latency
// than the vector multiplications. With s the state before the sample and t
// after it, int64 values leave one product per step:
//
//	t[j] = s[j-1] + ((s[j]-t[j-1])*warp >> 16)
//	     = (s[j-1]<<16 + s[j]*warp - t[j-1]*warp) >> 16
//
// where the first two terms, p[j], come from the sample before.
//
// This equals the int32 arithmetic as long as neither the difference nor t
// wraps. With |warp| at most warpedWarpMax, and all of s and Diff_Q14 below
// some bound, a sample yields t below 2 times that bound:
// (1+0.3)/(1-0.3) < 2 along the chain, and 1+0.3 for t[0]. So with Diff_Q14
// checked at every sample to be below 2^26, a look at the state every four
// samples, against the same limit, keeps it below 2^30.
const warpedWarpMax = 19660

// Reset clears the states for a new frame.
func (d *NSQDelDec) Reset() {
	clear(d.RandState[:])
	clear(d.QQ10[:])
	clear(d.XQQ14[:])
	clear(d.PredQ15[:])
	clear(d.ShapeQ14[:])
	clear(d.GainQ10[:])
	clear(d.SAR2Q14[:])
	clear(d.SLPCQ14[:])
	for r := range d.Lane {
		d.Lane[r] = [4]uint8{0, 1, 2, 3}
	}
	d.LFARQ14, d.DiffQ14, d.Seed, d.SeedInit, d.RDQ10 = [4]int32{}, [4]int32{}, [4]int32{}, [4]int32{}, [4]int32{}
}

// CopyState makes state dst a copy of state src, apart from SAR2Q14 and
// SLPCQ14.
func (d *NSQDelDec) CopyState(dst, src int) {
	dst &= 3
	src &= 3
	for r := range d.Lane {
		d.Lane[r][dst] = d.Lane[r][src]
	}
	d.LFARQ14[dst] = d.LFARQ14[src]
	d.DiffQ14[dst] = d.DiffQ14[src]
	d.Seed[dst] = d.Seed[src]
	d.SeedInit[dst] = d.SeedInit[src]
	d.RDQ10[dst] = d.RDQ10[src]
}

// NSQSubframe describes a call of silk_noise_shape_quantizer_del_dec.
// Sample i of the subframe is at index i of X. Its delayed outputs, those of
// sample i-Delay, go to index i plus the matching base, from i = OutFrom on.
type NSQSubframe struct {
	X      []int32 // x_Q10
	States int
	Index  int // smpl_buf_idx, updated
	Delay  int // decisionDelay, 1 to NSQDelay

	Pulses     []int16
	PulsesBase int
	XQ         []int16
	XQBase     int
	ShpQ14     []int32 // sLTP_shp_Q14
	ShpBase    int
	PredQ15    []int32 // sLTP_Q15
	PredBase   int
	OutFrom    int

	Voiced               bool
	Lag                  int
	ShpLag               int // index in ShpQ14 of shp_lag_ptr[0] for sample 0
	PredLag              int // index in PredQ15 of pred_lag_ptr[0] for sample 0
	BQ14                 []int16
	AQ12                 []int16
	ARQ13                []int16
	WarpQ16              int16
	HarmQ14              int32
	TiltQ14              int32
	LFQ14                int32
	GainQ10              int32
	OffsetQ10, LambdaQ10 int32
}

func inRange(lo, hi, n int) bool { return lo >= 0 && hi <= n }

// Run quantizes samples of s from the first on and returns how many it did,
// having updated the states and s.Index. The caller does the rest: Run does
// nothing without a kernel for the CPU and the parameters, and stops early
// when the filter states grow out of the range of the kernel. SLPCQ14 is up
// to date from the row of the returned count on.
func (d *NSQDelDec) Run(s *NSQSubframe) int {
	n := len(s.X)
	from := min(s.OutFrom, n)
	if !hasNSQDelDec() || n == 0 || n > LPCRows-16 || s.States < 2 || s.States > 4 ||
		s.Index < 0 || s.Index >= NSQDelay || s.Delay < 1 || s.Delay > NSQDelay || from < 0 ||
		len(s.ARQ13) < 4 || len(s.ARQ13) > MaxShapeOrder || len(s.ARQ13)&1 != 0 ||
		len(s.AQ12) < 2 || len(s.AQ12) > 16 || len(s.AQ12)&1 != 0 ||
		s.WarpQ16 < -warpedWarpMax || s.WarpQ16 > warpedWarpMax {
		return 0
	}
	if from < n && !(inRange(s.PulsesBase+from, s.PulsesBase+n, len(s.Pulses)) &&
		inRange(s.XQBase+from, s.XQBase+n, len(s.XQ)) &&
		inRange(s.ShpBase+from, s.ShpBase+n, len(s.ShpQ14)) &&
		inRange(s.PredBase+from, s.PredBase+n, len(s.PredQ15))) {
		return 0
	}
	c := nsqCall{
		x: &s.X[0], length: n, delay: s.Delay, index: s.Index, from: from,
		order: len(s.ARQ13), ar: &s.ARQ13[0], lpcOrder: len(s.AQ12), aq12: &s.AQ12[0],
		negWarp: -int64(s.WarpQ16), two: s.States == 2, gain: s.GainQ10,
	}
	if from < n {
		// The kernel adds the sample index to these.
		c.pulses, c.pulsesBase = &s.Pulses[0], s.PulsesBase
		c.xq, c.xqBase = &s.XQ[0], s.XQBase
		c.shp, c.shpBase = &s.ShpQ14[0], s.ShpBase
		c.pred, c.predBase = &s.PredQ15[0], s.PredBase
	}
	if s.Voiced {
		if !inRange(s.PredLag-4, s.PredLag+n, len(s.PredQ15)) || len(s.BQ14) < 5 || s.Lag <= 0 {
			return 0
		}
		c.predLag = &s.PredQ15[s.PredLag-4]
		c.b0 = int64(s.BQ14[0])
		for k := range c.b {
			c.b[k] = int64(s.BQ14[4-k]) << 16
		}
	}
	if s.Lag > 0 {
		if !inRange(s.ShpLag-2, s.ShpLag+n, len(s.ShpQ14)) {
			return 0
		}
		c.shpLag = &s.ShpQ14[s.ShpLag-2]
		c.harmLo, c.harmHi = int64(int16(s.HarmQ14)), int64(s.HarmQ14>>16)
	}
	rdo := int32(0)
	if s.LambdaQ10 > 2048 {
		rdo = s.LambdaQ10/2 - 512
	}
	for k := range c.offset {
		c.warp[k] = int64(s.WarpQ16)
		c.tilt[k] = int64(int16(s.TiltQ14)) << 16
		c.lfLo[k] = int64(int16(s.LFQ14)) << 16
		c.lfHi[k] = int64(s.LFQ14>>16) << 16
		c.lpcHalf[k] = int64(len(s.AQ12)>>1) << 32
		c.offset[k] = s.OffsetQ10
		c.lambda[k] = s.LambdaQ10
		c.rdo[k], c.negRdo[k] = rdo, -rdo
		c.liveMin[k], c.liveMax[k] = -1<<31, 1<<31-1
		if k >= s.States {
			c.liveMin[k], c.liveMax[k] = 1<<31-1, -1<<31
		}
	}
	done := nsqDelDecArch(d, &c)
	s.Index = c.index
	return done
}

// nsqCall is an NSQSubframe as the kernel wants it.
type nsqCall struct {
	x                      *int32
	pulses, xq             *int16
	shp, pred              *int32
	pulsesBase, xqBase     int
	shpBase, predBase      int
	predLag, shpLag        *int32 // nil without LTP and harmonic shaping
	ar, aq12               *int16
	length, delay, index   int
	from, order, lpcOrder  int
	negWarp                int64
	harmLo, harmHi, b0     int64
	b                      [4]int64
	warp, tilt, lfLo, lfHi [4]int64
	lpcHalf                [4]int64
	offset, lambda         [4]int32
	rdo, negRdo            [4]int32
	liveMin, liveMax       [4]int32 // neutral for MAX and MIN, but mask dead lanes
	gain                   int32
	two                    bool
}
