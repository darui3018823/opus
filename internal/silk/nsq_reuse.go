package silk

import "github.com/darui3018823/opus/internal/kernels"

// nsq_reuse.go keeps the state of the noise shaping quantizer between the
// subframes of a frame. The rate loop quantizes a frame again with other
// gains, but as they are indices of a coarse scale, coded relative to each
// other, and some are locked, the first ones often are those of an earlier
// iteration. The quantizer works through the subframes in order and sees
// nothing of a gain before its subframe, so it can go on from there.

// nsqReuseWays is the number of states kept per subframe boundary.
const nsqReuseWays = 2

type nsqReuse struct {
	// on is set while encodeFrameLoop runs, which restores the state of the
	// encoder before every iteration and changes only the gains, Lambda and
	// the quantizer offset. saving is cleared on the final iteration when no
	// further iteration can read new checkpoints.
	on, saving bool
	saved      [silkMaxNBSubframes - 1][nsqReuseWays]nsqCheckpoint
	next       [silkMaxNBSubframes - 1]int

	// haveInput is set once frameScratch.nsqX16 and shape are those of the
	// frame. Only Lambda_Q10 in shape changes.
	haveInput bool
	shape     silkNoiseShapeAnalysis

	// haveSLTP0 caches the subframe-0 rewhitened sLTP slice across rate-loop
	// iterations (e.nsq.xq[:ltpMemLen] and aQ12 do not change between retries).
	haveSLTP0  bool
	sLTP0Start int
	sLTP0      []int16
}

// nsqCheckpoint is the state after some subframes, and what they depended on.
type nsqCheckpoint struct {
	valid                bool
	gainsQ16             [silkMaxNBSubframes - 1]int32
	lambdaQ10, offsetQ10 int32

	delDec     kernels.NSQDelDecSaved
	plain      kernels.NSQPlainSaved
	smplBufIdx int
	subfrCount int

	prevGainQ16               int32
	sLTPBufIdx, sLTPShpBufIdx int
	sAR2Q14                   [silkMaxShapeLPCOrder]int32
	pulses, xq                []int16 // of the subframes done
	sLTPShpQ14, sLTPQ15       []int32 // the part that later subframes can read
}

// startNSQReuse prepares for the iterations of a frame.
func (e *Encoder) startNSQReuse() {
	if e.nsqReuse == nil {
		e.nsqReuse = new(nsqReuse)
	}
	r := e.nsqReuse
	r.on, r.saving, r.haveInput, r.haveSLTP0 = true, true, false, false
	for sf := range r.saved {
		for way := range r.saved[sf] {
			r.saved[sf][way].valid = false
		}
	}
}

func (e *Encoder) stopNSQReuse() {
	if e.nsqReuse != nil {
		e.nsqReuse.on = false
		e.nsqReuse.saving = false
	}
}

// resumeNSQ looks for the state after as many subframes as possible,
// restores what the two quantizers have in common, and returns it and the
// number of subframes, or nil and 0.
func (e *Encoder) resumeNSQ(gainsQ16 *[silkMaxNBSubframes]int32, lambdaQ10, offsetQ10 int32, pulses []int16, sLTPQ15 []int32) (*nsqCheckpoint, int) {
	if e.nsqReuse == nil || !e.nsqReuse.on {
		return nil, 0
	}
	for sf := e.nSubframes - 1; sf > 0; sf-- {
	ways:
		for way := range nsqReuseWays {
			c := &e.nsqReuse.saved[sf-1][way]
			if !c.valid || c.lambdaQ10 != lambdaQ10 || c.offsetQ10 != offsetQ10 {
				continue
			}
			for i := range sf {
				if c.gainsQ16[i] != gainsQ16[i] {
					continue ways
				}
			}
			e.nsq.prevGainQ16 = c.prevGainQ16
			e.nsq.sLTPBufIdx, e.nsq.sLTPShpBufIdx = c.sLTPBufIdx, c.sLTPShpBufIdx
			e.nsq.sAR2Q14 = c.sAR2Q14
			copy(pulses, c.pulses)
			copy(e.nsq.xq[len(e.nsq.xq)-e.frameSize:], c.xq)
			copy(e.nsq.sLTPShpQ14[c.sLTPShpBufIdx-len(c.sLTPShpQ14):], c.sLTPShpQ14)
			copy(sLTPQ15, c.sLTPQ15)
			return c, sf
		}
	}
	return nil, 0
}

// saveNSQ stores the state after sf subframes, apart from what only one of
// the quantizers has, for which it returns the place, or nil if there is no
// use for it.
func (e *Encoder) saveNSQ(sf int, gainsQ16 *[silkMaxNBSubframes]int32, lambdaQ10, offsetQ10 int32, pulses []int16, sLTPQ15 []int32, voiced bool) *nsqCheckpoint {
	r := e.nsqReuse
	if r == nil || !r.on || !r.saving || sf >= e.nSubframes {
		return nil
	}
	c := &r.saved[sf-1][r.next[sf-1]]
	r.next[sf-1] = (r.next[sf-1] + 1) % nsqReuseWays
	c.valid = true
	copy(c.gainsQ16[:sf], gainsQ16[:])
	c.lambdaQ10, c.offsetQ10 = lambdaQ10, offsetQ10
	c.prevGainQ16 = e.nsq.prevGainQ16
	c.sLTPBufIdx, c.sLTPShpBufIdx = e.nsq.sLTPBufIdx, e.nsq.sLTPShpBufIdx
	c.sAR2Q14 = e.nsq.sAR2Q14
	pos, ltpMemLen := sf*(e.frameSize/e.nSubframes), len(e.nsq.xq)-e.frameSize
	c.pulses = append(c.pulses[:0], pulses[:pos]...)
	c.xq = append(c.xq[:0], e.nsq.xq[ltpMemLen:ltpMemLen+pos]...)
	c.sLTPShpQ14 = append(c.sLTPShpQ14[:0], e.nsq.sLTPShpQ14[c.sLTPShpBufIdx-ltpMemLen:c.sLTPShpBufIdx]...)
	c.sLTPQ15 = c.sLTPQ15[:0]
	if voiced {
		c.sLTPQ15 = append(c.sLTPQ15, sLTPQ15[:c.sLTPBufIdx]...)
	}
	return c
}
