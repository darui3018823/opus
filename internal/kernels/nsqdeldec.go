package kernels

// NSQDelay is DECISION_DELAY, the length of the rings of NSQDelDec.
const NSQDelay = 40

// NSQDelDec holds the states of silk_NSQ_del_dec, one per lane.
//
// The rings keep the last NSQDelay samples of every state. When a state is
// replaced by a copy of another, only Path is updated, which tells for every
// state and sample the lane that holds the value (see Lane). The newest
// sample is always in the state's own lane.
type NSQDelDec struct {
	NSQStates
	SLPCQ14 [LPCRows][4]int32 // the newest sample is row 15 between subframes

	work [nsqWorkSize]byte
}

// NSQStates are the states apart from the synthesized speech.
type NSQStates struct {
	RandState [NSQDelay][4]int32
	Pulse     [NSQDelay][4]int32 // Q_Q10 rounded to an integer
	XQQ14     [NSQDelay][4]int32
	PredQ15   [NSQDelay][4]int32
	ShapeQ14  [NSQDelay][4]int32
	Path      [2][4]uint64 // the lanes' low and high bits, those of the newest sample in bit 0

	LFARQ14  [4]int32
	DiffQ14  [4]int32
	Seed     [4]int32
	SeedInit [4]int32
	RDQ10    [4]int32
	SAR2Q14  [MaxShapeOrder][4]int32
}

// NSQDelDecSaved is the state of an NSQDelDec between two subframes.
type NSQDelDecSaved struct {
	states NSQStates
	slpc   [16][4]int32
}

// Save stores the states in s, for Restore. Neither is valid within a
// subframe.
func (d *NSQDelDec) Save(s *NSQDelDecSaved) {
	s.states = d.NSQStates
	copy(s.slpc[:], d.SLPCQ14[:])
}

// Restore brings back the states of Save.
func (d *NSQDelDec) Restore(s *NSQDelDecSaved) {
	d.NSQStates = s.states
	copy(d.SLPCQ14[:], s.slpc[:])
}

// nsqWorkSize is the size of the kernel's working copies, whose layout is in
// nsqdeldec_amd64.s, and what it takes to align them.
const nsqWorkSize = 2784 + 32

// The paths of states that are not replaced: lane k at every sample.
var nsqOwnPath = [2][4]uint64{{0, 1<<NSQDelay - 1, 0, 1<<NSQDelay - 1}, {0, 0, 1<<NSQDelay - 1, 1<<NSQDelay - 1}}

// Lane returns the lane of the rings that holds the value of state k (0 to
// 3) for the sample that is age samples older than the newest.
func (d *NSQDelDec) Lane(age, k int) int {
	return int(d.Path[0][k&3]>>uint(age)&1 | d.Path[1][k&3]>>uint(age)&1<<1)
}

// PushLane records a new sample, with every state in its own lane.
func (d *NSQDelDec) PushLane() {
	for k := range d.Path[0] {
		d.Path[0][k] = d.Path[0][k]<<1 | uint64(k&1)
		d.Path[1][k] = d.Path[1][k]<<1 | uint64(k>>1)
	}
}

// Reset clears the states for a new frame.
func (d *NSQDelDec) Reset() {
	clear(d.RandState[:])
	clear(d.Pulse[:])
	clear(d.XQQ14[:])
	clear(d.PredQ15[:])
	clear(d.ShapeQ14[:])
	clear(d.SAR2Q14[:])
	clear(d.SLPCQ14[:])
	d.Path = nsqOwnPath
	d.LFARQ14, d.DiffQ14, d.Seed, d.SeedInit, d.RDQ10 = [4]int32{}, [4]int32{}, [4]int32{}, [4]int32{}, [4]int32{}
}

// CopyState makes state dst a copy of state src, apart from SAR2Q14 and
// SLPCQ14.
func (d *NSQDelDec) CopyState(dst, src int) {
	dst &= 3
	src &= 3
	d.Path[0][dst] = d.Path[0][src]
	d.Path[1][dst] = d.Path[1][src]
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
	GainQ10, PrevGainQ10 int32 // the latter for samples before this subframe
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
		s.WarpQ16 < -warpedWarpMax || s.WarpQ16 > warpedWarpMax ||
		s.OffsetQ10 < 0 || s.OffsetQ10 > 400 {
		return 0
	}
	if from < n && !(inRange(s.PulsesBase+from, s.PulsesBase+n, len(s.Pulses)) &&
		inRange(s.XQBase+from, s.XQBase+n, len(s.XQ)) &&
		inRange(s.ShpBase+from, s.ShpBase+n, len(s.ShpQ14)) &&
		inRange(s.PredBase+from, s.PredBase+n, len(s.PredQ15))) {
		return 0
	}
	c := nsqCall{
		x: &s.X[0], length: n, index: s.Index, from: from, delay: s.Delay,
		order: len(s.ARQ13), ar: &s.ARQ13[0], lpcOrder: len(s.AQ12), aq12: &s.AQ12[0],
		tail: max(0, (len(s.ARQ13)+3)>>2-headRows/4), gain: s.GainQ10, prevGain: s.PrevGainQ10,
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
	if s.LambdaQ10 > 2048 {
		c.rdoOn = true
	}
	rdo := s.LambdaQ10/2 - 512
	for k := range c.offset {
		c.negWarp[k] = -int64(s.WarpQ16)
		c.tilt[k] = int64(int16(s.TiltQ14)) << 16
		c.lfLo[k] = int64(int16(s.LFQ14)) << 16
		c.lfHi[k] = int64(s.LFQ14>>16) << 16
		c.arHalf[k] = int64(len(s.ARQ13)>>1) << 32
		c.offset[k] = s.OffsetQ10
		c.lambda[k] = s.LambdaQ10
		c.rdo[k], c.negRdo[k] = rdo, -rdo
		// Lanes without a state of their own are copies of the first ones,
		// and stay so.
		own := k
		if k >= s.States {
			own -= s.States
		}
		c.own[k], c.ownUp[k] = int32(own), int32(3-own)
		c.ownLow[k], c.ownHigh[k] = uint64(own&1)<<uint(64-s.Delay), uint64(own>>1)<<uint(64-s.Delay)
	}
	// The kernel adds the two halves of the sum.
	c.lpcHalf[0] = int64(len(s.AQ12)>>1) << 32
	c.lpcHalf[1] = c.lpcHalf[0]
	done := nsqDelDecArch(d, &c)
	s.Index = c.index
	return done
}

// nsqCall is an NSQSubframe as the kernel wants it.
type nsqCall struct {
	x                     *int32
	pulses, xq            *int16
	shp, pred             *int32
	pulsesBase, xqBase    int
	shpBase, predBase     int
	predLag, shpLag       *int32 // nil without LTP and harmonic shaping
	ar, aq12              *int16
	length, delay, index  int
	from, order, lpcOrder int
	tail                  int // groups of four rows of the warped filter after the first headRows
	harmLo, harmHi, b0    int64
	b                     [4]int64
	negWarp               [4]int64
	tilt, lfLo, lfHi      [4]int64
	arHalf, lpcHalf       [4]int64
	ownLow, ownHigh       [4]uint64 // bits of own where a path has the newest sample
	offset, lambda        [4]int32
	rdo, negRdo           [4]int32
	own, ownUp            [4]int32 // the state of each lane, and 3 minus it
	gain, prevGain        int32
	rdoOn                 bool
}

// headRows is the number of rows of the warped filter that the kernel runs
// from the known input; the others start from a prediction.
const headRows = 12

// warpedWarpMax bounds the warping coefficients of the kernel, which runs the
// filter in a form of its own. With w = warping_Q16 and s[j] the state, row j
// is
//
//	t[0] = Diff + (s[0]*w)>>16
//	t[j] = s[j-1] + ((s[j]-t[j-1])*w)>>16
//
// and t becomes the new state. Products with the difference of two rows and
// a shift per row make that a chain of high latency. As s[j-1]<<16 can go
// into the shift, the kernel keeps p[j] = s[j-1]<<16 + s[j]*w instead, with
// s[-1] = 0, which the sample before can prepare, and
//
//	t[0] = Diff + p[0]>>16
//	t[j] = (p[j] - t[j-1]*w)>>16
//
// is the same number, as long as the subtraction above does not wrap. For
// that and to keep t in 32 bits, the kernel starts only if all s and Diff
// are in the range of 27-bit integers, and stops after a sample whose Diff is
// not. For |w| up to 0.3 and 24 rows, no t is then above 5.9*2^26 during a
// subframe, whatever the inputs (see TestWarpedGrowth).
//
// The chain is still the longest of the sample, so its second part runs in
// parallel with the first, from a prediction of t[headRows-1]: what it would
// be if Diff were zero, which the sample before can compute with its own
// rows. Row by row a difference in t shrinks by w, before the shift drops
// what is left of it, so the prediction nearly always is the very number.
// Everything after row headRows-1 depends on the rows before through that
// number alone, so the results are exact when it is right; when it is not, in
// any state, the kernel runs the second part again.
const warpedWarpMax = 19660
