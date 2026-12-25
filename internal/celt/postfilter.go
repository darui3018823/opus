package celt

import (
	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

// Post-filter constants from libopus celt_decoder.c / celt.h.
const (
	// COMBFILTER_MINPERIOD = 15 samples (≈ 3200 Hz at 48 kHz)
	combFilterMinPeriod = 15
	// COMBFILTER_MAXPERIOD = 1024 samples: the prefilter history length and
	// the pitch search range (the coded period is clamped to MAXPERIOD-2).
	combFilterMaxPeriod = 1024
)

// PostFilter implements RFC 6716 §5.4.1 comb (pitch) post-filter, which runs
// after the IMDCT in the decoder. It owns the channel's synthesis memory,
// libopus's decode_mem.
type PostFilter struct {
	period     int     // Current post-filter period in samples
	gain       float64 // Current post-filter gain
	tapset     int     // Current post-filter tapset
	prevPeriod int     // Previous post-filter period in samples
	prevGain   float64 // Previous post-filter gain
	prevTapset int     // Previous post-filter tapset
	// mem holds the synthesised signal: mem[pos-decodeBufferSize:pos] is the
	// history the comb filter and the loss concealment read, and
	// mem[pos:pos+carryLen] the IMDCT carry of the next frame, which is
	// synthesised in place behind it. Unlike libopus, which moves
	// decode_mem on every frame, pos advances through some slack and the
	// memory moves back only when that runs out.
	mem      []float32
	pos      int
	carryLen int
}

// synthSlackFrames is how many frames mem holds past the history, at least
// synthSlackMin samples.
const (
	synthSlackFrames = 3
	synthSlackMin    = 1920
)

// newPostFilter allocates a PostFilter with an empty history for frames of
// frameSize samples and an IMDCT carry of carryLen samples.
func newPostFilter(frameSize, carryLen int) *PostFilter {
	return &PostFilter{
		mem:      make([]float32, decodeBufferSize+max(synthSlackFrames*frameSize, synthSlackMin)+carryLen),
		pos:      decodeBufferSize,
		carryLen: carryLen,
	}
}

// history returns the last decodeBufferSize output samples.
func (pf *PostFilter) history() []float32 {
	return pf.mem[pf.pos-decodeBufferSize : pf.pos]
}

// carry returns the IMDCT carry of the next frame.
func (pf *PostFilter) carry() []float32 {
	return pf.mem[pf.pos : pf.pos+pf.carryLen]
}

// frame returns the memory of the next n-sample frame: the carry now in
// its first carryLen samples, then room up to the end of the carry the
// transform leaves. history stays valid only for calls made after frame.
func (pf *PostFilter) frame(n int) []float32 {
	if pf.pos+n+pf.carryLen > len(pf.mem) {
		if need := decodeBufferSize + n + pf.carryLen; need > len(pf.mem) {
			// Only a frame longer than the decoder's own gets here.
			grown := make([]float32, need)
			copy(grown, pf.mem[pf.pos-decodeBufferSize:pf.pos+pf.carryLen])
			pf.mem = grown
		} else {
			copy(pf.mem, pf.mem[pf.pos-decodeBufferSize:pf.pos+pf.carryLen])
		}
		pf.pos = decodeBufferSize
	}
	return pf.mem[pf.pos : pf.pos+n+pf.carryLen]
}

// advance makes the first n samples of frame part of the history.
func (pf *PostFilter) advance(n int) { pf.pos += n }

// equal reports whether pf and o would go on to compute the same samples: all
// that a frame reads is the same, bit for bit.
func (pf *PostFilter) equal(o *PostFilter) bool {
	return pf.period == o.period && pf.gain == o.gain && pf.tapset == o.tapset &&
		pf.prevPeriod == o.prevPeriod && pf.prevGain == o.prevGain && pf.prevTapset == o.prevTapset &&
		pf.carryLen == o.carryLen &&
		kernels.EqualBits(pf.mem[pf.pos-decodeBufferSize:pf.pos+pf.carryLen], o.mem[o.pos-decodeBufferSize:o.pos+o.carryLen])
}

// follow takes over the n-sample frame that src, which was equal to pf before
// it, has just decoded and advanced over.
func (pf *PostFilter) follow(src *PostFilter, n int) {
	copy(pf.frame(n), src.mem[src.pos-n:src.pos+src.carryLen])
	pf.period, pf.gain, pf.tapset = src.period, src.gain, src.tapset
	pf.prevPeriod, pf.prevGain, pf.prevTapset = src.prevPeriod, src.prevGain, src.prevTapset
	pf.advance(n)
}

// Reset clears filter state.
func (pf *PostFilter) Reset() {
	clear(pf.mem)
	pf.pos = decodeBufferSize
	pf.period = 0
	pf.prevPeriod = 0
	pf.gain = 0
	pf.prevGain = 0
	pf.tapset = 0
	pf.prevTapset = 0
}

// Period returns the current decoded post-filter pitch period at 48 kHz.
func (pf *PostFilter) Period() int { return pf.period }

func (pf *PostFilter) copyFrom(src *PostFilter) {
	if src == nil || src == pf {
		return
	}
	pf.period = src.period
	pf.gain = src.gain
	pf.tapset = src.tapset
	pf.prevPeriod = src.prevPeriod
	pf.prevGain = src.prevGain
	pf.prevTapset = src.prevTapset
	pf.pos = decodeBufferSize
	copy(pf.mem[:decodeBufferSize], src.history())
	copy(pf.carry(), src.carry())
}

// tapsetIcdf is the ICDF table for tapset, ft=4 (logp=2).
// Matches libopus tapset_icdf = {2, 1, 0} in celt/celt.h.
// P(tapset=0)=1/2, P(tapset=1)=1/4, P(tapset=2)=1/4.
var tapsetIcdf = [3]uint8{2, 1, 0}

// pfCombGains are the synthesis tap weights per tapset, from libopus comb_filter
// (celt/celt.c gains[3][3]). Index [tapset][tap].
var pfCombGains = [3][3]float64{
	{0.3066406250, 0.2170410156, 0.1296386719},
	{0.4638671875, 0.2680664062, 0.0},
	{0.7998046875, 0.1000976562, 0.0},
}

// DecodePostFilterParams reads post-filter parameters from the range decoder,
// matching libopus celt_decode_with_ec exactly (read ONCE, before isTransient):
//
//	if (ec_dec_bit_logp(dec,1)) {
//	    octave = ec_dec_uint(dec,6);
//	    pitch  = (16<<octave)+ec_dec_bits(dec,4+octave)-1;
//	    qg     = ec_dec_bits(dec,3);
//	    if (ec_tell(dec)+2<=total_bits) tapset = ec_dec_icdf(dec,tapset_icdf,2);
//	    gain   = 0.09375*(qg+1);
//	}
//
// The caller is responsible for the `start==0 && ec_tell+16<=total_bits` guard.
// Returns (period, gain, tapset, enabled).
func DecodePostFilterParams(dec *entcode.Decoder, totalBits, lm int) (int, float64, int, bool) {
	if !dec.DecodeBitLogp(1) {
		return 0, 0, 0, false
	}

	octave := int(dec.DecodeUint(6))
	period := (16 << uint(octave)) + int(dec.DecodeBits(uint(4+octave))) - 1
	qg := int(dec.DecodeBits(3))

	tapset := 0
	if dec.ECTell()+2 <= totalBits {
		tapset = dec.DecodeIcdf(tapsetIcdf[:], 2)
	}
	if tapset >= len(pfCombGains) {
		tapset = 0
	}

	gain := 0.09375 * float64(qg+1)
	return period, gain, tapset, true
}

// Apply applies libopus' CELT comb post-filter in place to the first n samples
// of frame(n). shortMdctSize is mode->shortMdctSize (N/M), and lm controls
// whether the decoded packet's new parameters are applied in the second
// segment or deferred to the next frame.
func (pf *PostFilter) Apply(n, period int, gain float64, tapset int, shortMdctSize, lm int, window []float32) {
	if tapset < 0 || tapset >= len(pfCombGains) {
		tapset = 0
	}
	if pf.prevGain == 0 && pf.gain == 0 && (lm == 0 || gain == 0) {
		pf.advanceState(period, gain, tapset, lm)
		return
	}
	shortMdctSize = min(shortMdctSize, n)

	pf.period = max(pf.period, combFilterMinPeriod)
	pf.prevPeriod = max(pf.prevPeriod, combFilterMinPeriod)

	pf.combFilter(0, shortMdctSize,
		pf.prevPeriod, pf.period,
		pf.prevGain, pf.gain,
		pf.prevTapset, pf.tapset,
		window)
	if lm != 0 && shortMdctSize < n {
		pf.combFilter(shortMdctSize, n-shortMdctSize,
			pf.period, period,
			pf.gain, gain,
			pf.tapset, tapset,
			window)
	}
	pf.advanceState(period, gain, tapset, lm)
}

func (pf *PostFilter) advanceState(period int, gain float64, tapset int, lm int) {
	pf.prevPeriod = pf.period
	pf.prevGain = pf.gain
	pf.prevTapset = pf.tapset
	pf.period = period
	pf.gain = gain
	pf.tapset = tapset
	if lm != 0 {
		pf.prevPeriod = pf.period
		pf.prevGain = pf.gain
		pf.prevTapset = pf.tapset
	}
}

// combFilter is libopus comb_filter (float build) in place on samples
// [offset, offset+n) of the frame at pos.
func (pf *PostFilter) combFilter(offset, n, period0, period1 int, gain0, gain1 float64, tapset0, tapset1 int, window []float32) {
	if n <= 0 || (gain0 == 0 && gain1 == 0) {
		return
	}
	period0 = max(period0, combFilterMinPeriod)
	period1 = max(period1, combFilterMinPeriod)
	if tapset0 < 0 || tapset0 >= len(pfCombGains) {
		tapset0 = 0
	}
	if tapset1 < 0 || tapset1 >= len(pfCombGains) {
		tapset1 = 0
	}

	// opus_val16, celt_coef, and opus_val32 are all float in a floating-point
	// libopus build, so every tap and accumulator operation is float32.
	g := kernels.CombGains{
		float32(float32(gain0) * float32(pfCombGains[tapset0][0])),
		float32(float32(gain0) * float32(pfCombGains[tapset0][1])),
		float32(float32(gain0) * float32(pfCombGains[tapset0][2])),
		float32(float32(gain1) * float32(pfCombGains[tapset1][0])),
		float32(float32(gain1) * float32(pfCombGains[tapset1][1])),
		float32(float32(gain1) * float32(pfCombGains[tapset1][2])),
	}

	overlap := len(window)
	if gain0 == gain1 && period0 == period1 && tapset0 == tapset1 {
		overlap = 0
	}
	overlap = min(overlap, n)
	start := pf.pos + offset
	kernels.CombOverlap(pf.mem[start:], pf.mem, start, overlap, period0, period1, &g, window)
	if gain1 == 0 {
		return
	}
	kernels.CombConst(pf.mem[start+overlap:], pf.mem, start+overlap, n-overlap, period1, g[3], g[4], g[5])
}
