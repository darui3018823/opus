package celt

import (
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/darui3018823/opus/internal/dsp"
	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

var hybTrace = os.Getenv("OPUS_HYB_TRACE") != ""

func htr(dec *entcode.Decoder, label string) {
	if hybTrace {
		fmt.Printf("[HYB %-12s] tell=%d tellf=%d rng=%08x val=%08x pos=%d\n",
			label, dec.ECTell(), dec.TellFrac(), dec.GetRng(), dec.GetDif(), dec.GetPos())
	}
}

const celtFloatScale = 1.0 / 32768.0

// Decoder is a CELT decoder instance
type Decoder struct {
	// Per-frame scratch for the coarse energies, tf_res and dynalloc boosts.
	coarseScratch   []float64
	tfScratch       [NumBands48000]int
	dynallocScratch [NumBands48000]int
	// rangeDec is the CELT-only frame's range decoder, reused across frames.
	rangeDec entcode.Decoder
	// plc holds the loss concealment buffers, created on the first loss.
	plc *plcScratch

	// alloc is the bit allocation scratch reused between frames.
	alloc         allocScratch
	mode          *Mode
	celtMode      *dsp.CELTMode // long-block (N-point) IMDCT mode
	shortCeltMode *dsp.CELTMode // short-block (NBase-point) IMDCT mode for transient frames
	// Synthesis scratch reused between frames. outBuf is the slice returned
	// by Decode and DecodeHybrid, valid until the next decode call.
	outBuf    []float32
	subCoeffs []float32
	mixed     []float32
	pcmHooked []float32
	// bandX holds the spectrum of the coded channels, xStride coefficients
	// each: normalised as quant_all_bands leaves it, then denormalised in
	// place.
	bandX    []float32
	collapse []byte
	qab      quantAllBandsScratch

	// Decoder energy state in libopus' mean-subtracted log2-amplitude domain.
	// prevEnergies is oldBandE (used by coarse-energy prediction); prevLogE and
	// prevLogE2 are oldLogE/oldLogE2 (used by anti-collapse). Layout is
	// channel-major: c*numBands+i. Libopus keeps two channels of history even
	// for mono, so mono decoders allocate 2*numBands entries.
	prevEnergies []float64
	prevLogE     []float64
	prevLogE2    []float64
	frameCount   int

	// Packet loss concealment state (celt_decode_lost): backgroundLogE,
	// loss_duration, plc_duration, skip_plc, last_frame_type,
	// prefilter_and_fold, last_pitch_index, the LPC of the pitch-based
	// concealment and the extrapolated overlap it leaves (plcTail).
	// backgroundLogE always spans the 21 bands of the 48 kHz mode (stride
	// NumBands48000) whatever this decoder's band count: libopus keeps one
	// background energy array across bandwidth changes, and the bands above
	// a narrower packet's end keep rising towards zero.
	backgroundLogE []float32
	// highBandE holds oldBandE (stride NumBands48000) for the bands at or
	// above this decoder's band count, inherited from a wider decoder by
	// CopyStateFrom: libopus only clears them after the next decoded frame
	// has updated the background energy from them.
	highBandE [2 * NumBands48000]float64
	// downsample is st->downsample: the output rate is 48 kHz/downsample
	// (the spectrum above it is cleared and the de-emphasised output
	// decimated), 1 by default.
	downsample int
	// accum is deemphasis's accum flag: the Opus decoder adds a hybrid
	// layer, its concealment or a silence fade onto the SILK output.
	accum bool
	// streamChannels is CELT_SET_CHANNELS (st->stream_channels, C): the
	// coded channels of the packet, while mode.Channels (CC) is the output.
	// A mono stream is duplicated to both output channels and a stereo
	// stream downmixed in the frequency domain; 0 means CC.
	streamChannels   int
	lossDuration     int
	plcDuration      int
	skipPLC          bool
	lastFrameType    int
	prefilterAndFold bool
	lastPitchIndex   int
	plcLPC           [2][celtLPCOrder]float32
	plcTail          [][]float32

	// Post-filter and synthesis memory (one per channel)
	postFilter []*PostFilter
	preemphMem []float32
	// twins is set while both post-filters are known to be equal. Whatever
	// changes one of them outside a decoded mono frame must clear it.
	twins bool

	// lastFinalRange is the range coder rng after the last Decode call.
	lastFinalRange uint32
	lastStartBand  int
	lastEndBand    int
	disableInv     bool

	// normalizedCoeffHook is used by package tests to inspect the exact PVQ
	// output before band-energy denormalization. Production decoders leave it
	// nil, so the diagnostic does not allocate or retain coefficient buffers.
	normalizedCoeffHook func(channel int, coeffs []float64)
	// coefficientStageHook exposes compact scalar-oracle boundaries together
	// with their fine-corrected energy state to conformance tests.
	coefficientStageHook func(stage string, channel int, coeffs, energies []float64)
	// synthesisStageHook is used by package tests to compare the time-domain
	// synthesis pipeline with a directly compiled libopus oracle.
	synthesisStageHook func(stage string, channel int, samples []float64)
}

// SetCoefficientStageHook installs an internal conformance-test hook.
// The coefficient and energy slices are borrowed for the callback only.
func (d *Decoder) SetCoefficientStageHook(hook func(stage string, channel int, coeffs, energies []float64)) {
	d.coefficientStageHook = hook
}

// SetSynthesisStageHook installs an internal conformance-test hook. Production
// callers inside the module leave it nil.
func (d *Decoder) SetSynthesisStageHook(hook func(stage string, channel int, samples []float64)) {
	d.synthesisStageHook = hook
}

// NewDecoder creates a new CELT decoder.
func NewDecoder(frameSize, sampleRate, channels int) (*Decoder, error) {
	return NewDecoderEx(frameSize, sampleRate, 0, channels)
}

// NewDecoderEx creates a CELT decoder with an explicit band count.
// numBands=0 means derive from sampleRate (same as NewDecoder).
// Use numBands>0 when the packet bandwidth differs from the output sampleRate
// (e.g. NB CELT packet decoded at 48kHz: numBands=13).
func NewDecoderEx(frameSize, sampleRate, numBands, channels int) (*Decoder, error) {
	if channels < 1 || channels > 2 {
		return nil, errors.New("celt: only mono and stereo supported")
	}

	mode := NewModeEx(frameSize, sampleRate, numBands, channels)

	overlap := mode.Overlap
	win := celtWindow(overlap)
	celtMode := dsp.NewCELTMode(frameSize, overlap, win)
	// Short-block mode (NBase=overlap samples) used for transient IMDCT synthesis.
	shortCeltMode := dsp.NewCELTMode(overlap, overlap, win)

	d := &Decoder{
		mode:          mode,
		celtMode:      celtMode,
		shortCeltMode: shortCeltMode,
	}

	// oldBandE is zeroed by OPUS_RESET_STATE; oldLogE/oldLogE2 start at -28.
	historyChannels := channels
	if historyChannels < 2 {
		historyChannels = 2
	}
	nEBands := mode.Bands.NumBands * historyChannels
	d.prevEnergies = make([]float64, nEBands)
	d.prevLogE = make([]float64, nEBands)
	d.prevLogE2 = make([]float64, nEBands)
	for i := range d.prevLogE {
		d.prevLogE[i] = -28.0
		d.prevLogE2[i] = -28.0
	}
	d.backgroundLogE = make([]float32, 2*NumBands48000)
	d.downsample = 1
	d.skipPLC = true
	d.plcTail = make([][]float32, channels)
	for i := range d.plcTail {
		d.plcTail[i] = make([]float32, mode.Overlap)
	}

	// Initialize post-filters (one per channel)
	d.postFilter = make([]*PostFilter, channels)
	d.preemphMem = make([]float32, channels)
	for i := range d.postFilter {
		d.postFilter[i] = newPostFilter(frameSize, overlap/2)
	}

	return d, nil
}

// Decode decodes a CELT frame to PCM samples. The returned slice is owned by
// the decoder and valid until the next decode call.
func (d *Decoder) Decode(frameData []byte) ([]float32, error) {
	if len(frameData) == 0 {
		d.lastFinalRange = 0x01000000
		return d.decodeLoss(), nil
	}
	d.rangeDec.Init(frameData)
	pcm, err := d.decodeCELTRange(&d.rangeDec, len(frameData), 0, d.mode.Bands.NumBands)
	// Drop the reference to the caller's packet.
	d.rangeDec = entcode.Decoder{}
	return pcm, err
}

// growFloat64 returns buf resized to n elements, reallocating only when its
// capacity is too small. The contents are not cleared.
func growFloat64(buf []float64, n int) []float64 {
	if cap(buf) < n {
		return make([]float64, n)
	}
	return buf[:n]
}

// growFloat32 is growFloat64 for float32 buffers.
func growFloat32(buf []float32, n int) []float32 {
	if cap(buf) < n {
		return make([]float32, n)
	}
	return buf[:n]
}

// xStride is the distance between the coded channels in bandX: the frame
// size, or the coded spectrum where an odd mode's bands reach past it.
func (d *Decoder) xStride() int {
	return max(d.mode.FrameSize, int(EBands48000[d.mode.Bands.NumBands])<<d.mode.LM)
}

// spectrum returns coded channel c's coefficients in bandX.
func (d *Decoder) spectrum(c int) []float32 {
	stride := d.xStride()
	return d.bandX[c*stride : (c+1)*stride]
}

// widen returns x as float64 for the test hooks.
func widen(x []float32) []float64 {
	out := make([]float64, len(x))
	kernels.Float32sToFloat64s(out, x)
	return out
}

// DecodeHybrid decodes the CELT high-band layer of a hybrid Opus frame,
// continuing from a range decoder that the SILK layer has already partially
// consumed. start/end select the active CELT band range (hybrid uses start=17;
// end=19 for SWB, 21 for FB). totalBytes is the full Opus frame byte length,
// shared as the bit budget. Bands below `start` produce zero output, so the
// result is the high-frequency signal to be summed with the SILK layer. Like
// Decode, the returned slice is reused by the next decode call.
func (d *Decoder) DecodeHybrid(dec *entcode.Decoder, totalBytes, start, end int) ([]float32, error) {
	return d.decodeCELTRange(dec, totalBytes, start, end)
}

// decodeCELTRange is the shared CELT frame decode used by both the CELT-only
// path (start=0, end=numBands) and the hybrid high-band path (start=17). It
// reads from an already-initialised range decoder so the hybrid layers can
// share one entropy stream.
func (d *Decoder) decodeCELTRange(dec *entcode.Decoder, totalBytes, start, end int) ([]float32, error) {
	// Total packet bits, shared as the bit-allocation budget (matches encoder).
	totalBits := totalBytes * 8

	numBands := d.mode.Bands.NumBands
	lm := d.mode.LM
	ch := d.codedChannels()
	cc := d.mode.Channels

	// === libopus celt_decode_with_ec symbol order ===

	// Check if there are at least two packets received consecutively before
	// turning on the pitch-based PLC.
	if d.lossDuration == 0 {
		d.skipPLC = false
	}
	if ch == 1 {
		for i := 0; i < numBands; i++ {
			d.prevEnergies[i] = max(d.prevEnergies[i], d.prevEnergies[numBands+i])
		}
		for i := numBands; i < NumBands48000; i++ {
			d.highBandE[i] = max(d.highBandE[i], d.highBandE[NumBands48000+i])
		}
	}

	// Silence flag (1 bit, logp 15) — first symbol in the stream.
	silence := false
	if dec.ECTell() >= totalBits {
		silence = true
	} else if dec.ECTell() == 1 {
		silence = dec.DecodeBitLogp(15)
	}
	if silence {
		// libopus sets the tell to the budget, pulling it back too when the
		// hybrid SILK layer already overran it.
		dec.SetTell(totalBits)
	}
	htr(dec, "silence")

	// Post-filter parameters — read BEFORE isTransient (start==0, ec_tell+16<=total_bits).
	pfPeriod := 0
	pfGain := 0.0
	pfTapset := 0
	pfEnabled := false
	// Post-filter is CELT-only: libopus reads/applies it only when start==0.
	// Hybrid frames (start==17) skip it entirely (no bits consumed).
	if start == 0 && dec.ECTell()+16 <= totalBits {
		pfPeriod, pfGain, pfTapset, pfEnabled = DecodePostFilterParams(dec, totalBits, lm)
	}
	htr(dec, "postfilter")

	// isTransient (logp 3, only when LM>0).
	isTransient := false
	if lm > 0 && dec.ECTell()+3 <= totalBits {
		isTransient = dec.DecodeBitLogp(3)
	}
	htr(dec, "isTransient")

	// intra/inter flag for coarse energy (logp 3).
	var intra bool
	if dec.ECTell()+3 <= totalBits {
		intra = dec.DecodeBitLogp(3)
	}
	htr(dec, "intra")
	// If recovering from packet loss, make sure the energy prediction is
	// safe to reduce the risk of loud artifacts.
	if !intra && d.lossDuration != 0 {
		d.safeLossPrediction(start, end, lm)
	}

	// Coarse band log-energies (Laplace, forward).
	d.coarseScratch = growFloat64(d.coarseScratch, numBands*ch)
	quantLogE := unquantizeCoarseEnergyInto(
		d.coarseScratch, dec, d.prevEnergies, intra, numBands, start, end, lm, ch, totalBits,
	)
	htr(dec, "coarse")

	// Time-frequency allocation bits.
	tfRes := celtTFDecodeInto(d.tfScratch[:], dec, totalBits, isTransient, numBands, start, end, lm)
	htr(dec, "tf_decode")

	// Spread decision (default SPREAD_NORMAL).
	spread := 2
	if dec.ECTell()+4 <= totalBits {
		spread = dec.DecodeIcdf(spreadIcdf[:], 5)
	}
	htr(dec, "spread")

	// Per-band dynamic allocation boosts (BEFORE alloc_trim, libopus order).
	offsets, tellQ3, boostedTotalQ3 := decodeDynallocInto(d.dynallocScratch[:], dec, numBands, start, end, lm, ch, totalBits)
	htr(dec, "dynalloc")

	// Allocation trim (7-bit ICDF, default 5 = neutral). Like libopus, the
	// gate uses the fractional tell and the budget left after the boosts.
	allocTrim := 5
	if tellQ3+(6<<3) <= boostedTotalQ3 {
		allocTrim = dec.DecodeIcdf(TrimICDF[:], 7)
	}
	htr(dec, "alloc_trim")

	// On silence, libopus forces band energies to the -28 dB floor.
	if silence {
		for i := range quantLogE {
			quantLogE[i] = -28.0
		}
	}

	// Decode band coefficients: allocation, fine energy, PVQ, anti-collapse.
	// The Q3 bit budget is computed inside from len(frameData) and ec_tell_frac.
	// quant_all_bands also performs stereo (M/S→L/R) merge internally.
	_, _, err := d.decodeBandCoeffs(dec, totalBytes, allocTrim, isTransient, spread, tfRes, offsets, quantLogE, start, end)
	if err != nil {
		return nil, err
	}
	htr(dec, "bandcoeffs")
	if d.normalizedCoeffHook != nil {
		for c := 0; c < ch; c++ {
			d.normalizedCoeffHook(c, widen(d.spectrum(c)))
		}
	}
	if d.coefficientStageHook != nil {
		for c := 0; c < ch; c++ {
			d.coefficientStageHook("normalized", c, widen(d.spectrum(c)),
				quantLogE[c*numBands:(c+1)*numBands])
		}
	}

	// quantLogE now includes both the initial fine-energy pass and the final
	// one-bit refinement, the completed oldBandE value that libopus's
	// denormalise_bands consumes.
	d.denormaliseBands(quantLogE, start, end)

	// oldBandE is the fine-corrected, mean-subtracted log2 amplitude. libopus
	// updates this same array throughout coarse and fine energy decoding; do not
	// reconstruct it from linear energy through a lossy log2 round trip.
	for i := start; i < end; i++ {
		for c := 0; c < ch; c++ {
			d.prevEnergies[c*numBands+i] = quantLogE[c*numBands+i]
		}
	}
	if ch == 1 && len(d.prevEnergies) >= 2*numBands {
		copy(d.prevEnergies[numBands:2*numBands], d.prevEnergies[:numBands])
		copy(d.highBandE[NumBands48000+numBands:], d.highBandE[numBands:NumBands48000])
	}
	d.updateLogEnergyHistory(isTransient)
	// The noise floor may rise by up to 2.4 dB/second, or by the weight of
	// all the missing packets after a loss.
	// The explicit conversion keeps the product rounded (no FMA with the add).
	maxBackgroundIncrease := float32(float32(min(160, d.lossDuration+(1<<lm))) * float32(0.001))
	for c := 0; c < 2; c++ {
		bg := d.backgroundLogE[c*NumBands48000 : (c+1)*NumBands48000]
		if silence {
			// A silence frame sets oldBandE of every band, not only
			// start..end, to -28 before this update.
			for i := range bg {
				bg[i] = min(bg[i]+maxBackgroundIncrease, -28)
			}
			continue
		}
		for i, e := range d.prevEnergies[c*numBands : (c+1)*numBands] {
			bg[i] = min(bg[i]+maxBackgroundIncrease, float32(e))
		}
		for i := numBands; i < NumBands48000; i++ {
			bg[i] = min(bg[i]+maxBackgroundIncrease, float32(d.highBandE[c*NumBands48000+i]))
		}
	}
	// The bands past this decoder's band count are past end too.
	if numBands < NumBands48000 {
		d.highBandE = [2 * NumBands48000]float64{}
	}
	// In case start or end were to change.
	for c := 0; c < 2 && (c+1)*numBands <= len(d.prevEnergies); c++ {
		for i := 0; i < start; i++ {
			d.clearBandEnergy(c*numBands + i)
		}
		for i := end; i < numBands; i++ {
			d.clearBandEnergy(c*numBands + i)
		}
	}

	// denormalise_bands' bound: nothing above the output Nyquist, and
	// nothing at all for a silence frame.
	frameSize := d.mode.FrameSize
	for c := 0; c < ch; c++ {
		X := d.spectrum(c)
		if d.coefficientStageHook != nil {
			d.coefficientStageHook("denormalized", c, widen(X[:frameSize]),
				quantLogE[c*numBands:(c+1)*numBands])
		}
		bound := frameSize / d.downsample
		if silence {
			bound = 0
		}
		clear(X[bound:])
	}
	// celt_synthesis: a mono stream feeds both output channels, a stereo
	// stream on a mono output is averaged before the IMDCT.
	var synth [2][]float32
	synth[0] = d.spectrum(0)
	switch {
	case ch == 2 && cc == 2:
		synth[1] = d.spectrum(1)
	case ch == 1 && cc == 2:
		synth[1] = synth[0]
	case ch == 2 && cc == 1:
		x0, x1 := synth[0][:frameSize], d.spectrum(1)[:frameSize]
		d.mixed = growFloat32(d.mixed, frameSize)
		mixed := d.mixed[:len(x0)]
		x1 = x1[:len(x0)]
		for i := range mixed {
			mixed[i] = float32(0.5*x0[i]) + float32(0.5*x1[i])
		}
		synth[0] = mixed
	}

	// Note: stereo M/S→L/R merge is handled inside quant_all_bands (quant_band_stereo).

	if !pfEnabled {
		pfPeriod = 0
		pfGain = 0
		pfTapset = 0
	}
	// The two outputs of a mono stream differ only by what an earlier stereo
	// frame or a loss has left in their synthesis memories. Once these are
	// the same, so is everything computed from them.
	twins := ch == 1 && cc == 2 && !d.prefilterAndFold && d.synthesisStageHook == nil &&
		(d.twins || d.postFilter[0].equal(d.postFilter[1]))
	d.twins = twins
	for c := 0; c < cc; c++ {
		if c == 1 && twins {
			d.postFilter[1].follow(d.postFilter[0], frameSize)
			break
		}
		if d.prefilterAndFold {
			d.prefilterAndFoldCarry(c)
		}
		pf := d.postFilter[c]
		out := pf.frame(frameSize)
		d.synthesise(synth[c][:frameSize], out, isTransient)
		if d.synthesisStageHook != nil {
			d.synthesisStageHook("synthesis", c, widen(out[:frameSize]))
		}
		// celt_decode_with_ec runs the comb post-filter on every frame: a
		// hybrid frame (start != 0) codes no parameters, so it fades out
		// whatever filter the previous frame (e.g. a trailing SILK->CELT
		// redundant frame) left and resets the parameters to zero.
		pf.Apply(frameSize, pfPeriod, pfGain, pfTapset, d.mode.NBase, lm, d.celtMode.Window32)
		if d.synthesisStageHook != nil {
			d.synthesisStageHook("postfilter", c, widen(out[:frameSize]))
		}
		pf.advance(frameSize)
	}
	output := d.emitFrame(frameSize)

	d.lastFinalRange = dec.GetRng()
	d.lastStartBand = start
	d.lastEndBand = end
	d.frameCount++
	d.lossDuration = 0
	d.plcDuration = 0
	d.lastFrameType = frameNormal
	d.prefilterAndFold = false
	if dec.ECTell() > totalBits {
		// celt_decode_with_ec returns OPUS_INTERNAL_ERROR after the frame
		// (and all its state) has been decoded.
		return output, ErrRangeOverrun
	}
	return output, nil
}

// clearBandEnergy resets the energy history of a band that is not coded.
func (d *Decoder) clearBandEnergy(i int) {
	d.prevEnergies[i] = 0
	d.prevLogE[i] = -28
	d.prevLogE2[i] = -28
}

// denormaliseBands is denormalise_bands (float build) for bands
// [start, end), in place on bandX: every coefficient is scaled by
// g = celt_exp2_db(MIN32(32.f, lg)). The other coefficients are zero.
func (d *Decoder) denormaliseBands(quantLogE []float64, start, end int) {
	numBands := d.mode.Bands.NumBands
	lm := d.mode.LM
	for c := 0; c < d.codedChannels(); c++ {
		X := d.spectrum(c)
		var gains [NumBands48000]float32
		for i := start; i < end; i++ {
			gains[i] = min(32, float32(quantLogE[c*numBands+i]+EMean(i)))
		}
		celtExp2s(gains[start:end])
		for i := start; i < end; i++ {
			band := X[int(EBands48000[i])<<lm : int(EBands48000[i+1])<<lm]
			kernels.Scale(band, band, gains[i])
		}
	}
}

// synthesise is the inverse transform of one output channel: a single
// N-point IMDCT, or 2^LM interleaved NBase-point ones for a transient frame
// (libopus's shortMdct path). out is libopus's decode_mem layout (see
// dsp.CLTMDCTBackwardInPlace).
func (d *Decoder) synthesise(X, out []float32, isTransient bool) {
	lm := d.mode.LM
	if !isTransient || lm == 0 {
		d.celtMode.CLTMDCTBackwardInPlace(X, out)
		return
	}
	nBase := d.mode.NBase
	d.subCoeffs = growFloat32(d.subCoeffs, nBase<<lm)
	kernels.Deinterleave(d.subCoeffs, X[:nBase<<lm], 1<<lm)
	for k := 0; k < 1<<lm; k++ {
		d.shortCeltMode.CLTMDCTBackwardInPlace(d.subCoeffs[k*nBase:(k+1)*nBase], out[k*nBase:])
	}
}

// ErrRangeOverrun reports a frame that read past the end of its packet. The
// decoder state and output are those libopus leaves behind before it
// returns OPUS_INTERNAL_ERROR.
var ErrRangeOverrun = errors.New("celt: frame reads past the end of the packet")

// safeLossPrediction is celt_decode_with_ec's energy safety after a loss
// (inter frames only): continue a falling energy trend or take the minimum
// of the last frames, less a margin for short frames.
func (d *Decoder) safeLossPrediction(start, end, lm int) {
	nb := d.mode.Bands.NumBands
	var safety float32
	switch lm {
	case 0:
		safety = 1.5
	case 1:
		safety = 0.5
	}
	missing := min(10, d.lossDuration>>lm)
	for c := 0; c < 2 && (c+1)*nb <= len(d.prevEnergies); c++ {
		for i := start; i < end; i++ {
			idx := c*nb + i
			e0 := float32(d.prevEnergies[idx])
			e1 := float32(d.prevLogE[idx])
			e2 := float32(d.prevLogE2[idx])
			if e0 < max(e1, e2) {
				// If energy is going down already, continue the trend.
				slope := max(e1-e0, float32(0.5)*(e2-e0))
				slope = min(slope, 2)
				e0 -= max(0, float32(float32(1+missing)*slope))
				e0 = max(-20, e0)
			} else {
				// Otherwise take the min of the last frames.
				e0 = min(min(e0, e1), e2)
			}
			// Shorter frames have more natural fluctuations -- play it safe.
			d.prevEnergies[idx] = float64(e0 - safety)
		}
	}
}

// LastFinalRange returns the range coder rng after the most recent Decode call.
// Used to validate bit-exact decoding against reference values.
func (d *Decoder) LastFinalRange() uint32 {
	return d.lastFinalRange
}

// Pitch returns the current CELT post-filter pitch period at 48 kHz.
func (d *Decoder) Pitch() int {
	if len(d.postFilter) == 0 || d.postFilter[0] == nil {
		return 0
	}
	return d.postFilter[0].Period()
}

// CopyStateFrom transfers inter-frame CELT decoder history from another
// decoder instance. The public Opus decoder uses separate CELT instances for
// packet bandwidth/frame/channel variants, but the Opus stream has one logical
// CELT state across those variants.
func (d *Decoder) CopyStateFrom(src *Decoder) {
	if src == nil || src == d {
		return
	}

	dstBands := d.mode.Bands.NumBands
	srcBands := src.mode.Bands.NumBands
	dstHistCh := len(d.prevEnergies) / dstBands
	srcHistCh := len(src.prevEnergies) / srcBands
	for c := 0; c < dstHistCh; c++ {
		sc := c
		if sc >= srcHistCh {
			sc = srcHistCh - 1
		}
		for i := dstBands; i < NumBands48000; i++ {
			d.highBandE[c*NumBands48000+i] = 0
			if sc >= 0 {
				d.highBandE[c*NumBands48000+i] = src.oldBandE(sc, i)
			}
		}
		for i := 0; i < dstBands; i++ {
			di := c*dstBands + i
			if i >= srcBands || sc < 0 {
				d.prevEnergies[di] = 0
				if sc >= 0 {
					d.prevEnergies[di] = src.oldBandE(sc, i)
				}
				d.prevLogE[di] = -28
				d.prevLogE2[di] = -28
				continue
			}
			si := sc*srcBands + i
			d.prevEnergies[di] = src.prevEnergies[si]
			d.prevLogE[di] = src.prevLogE[si]
			d.prevLogE2[di] = src.prevLogE2[si]
		}
	}
	copy(d.backgroundLogE, src.backgroundLogE)

	d.twins = false
	for c := range d.postFilter {
		sc := c
		if sc >= len(src.postFilter) {
			sc = len(src.postFilter) - 1
		}
		if sc >= 0 {
			d.postFilter[c].copyFrom(src.postFilter[sc])
		}
	}
	for c := range d.preemphMem {
		sc := c
		if sc >= len(src.preemphMem) {
			sc = len(src.preemphMem) - 1
		}
		if sc >= 0 {
			d.preemphMem[c] = src.preemphMem[sc]
		}
	}

	d.lastFinalRange = src.lastFinalRange
	d.lastStartBand = src.lastStartBand
	d.lastEndBand = src.lastEndBand
	d.lossDuration = src.lossDuration
	d.plcDuration = src.plcDuration
	d.skipPLC = src.skipPLC
	d.lastFrameType = src.lastFrameType
	d.prefilterAndFold = src.prefilterAndFold
	d.lastPitchIndex = src.lastPitchIndex
	d.plcLPC = src.plcLPC
	for c := range d.plcTail {
		sc := min(c, len(src.plcTail)-1)
		if sc >= 0 {
			copy(d.plcTail[c], src.plcTail[sc])
		}
	}
}

// oldBandE is libopus's oldBandE[c*nbEBands+i] for any of the 21 bands.
func (d *Decoder) oldBandE(c, i int) float64 {
	nb := d.mode.Bands.NumBands
	if i < nb {
		return d.prevEnergies[c*nb+i]
	}
	return d.highBandE[c*NumBands48000+i]
}

// CopyAllStateFrom copies the complete decoder configuration and streaming
// state from src. Unlike CopyStateFrom, this is intended for same-geometry
// transactional snapshots rather than logical state transfer across modes.
func (d *Decoder) CopyAllStateFrom(src *Decoder) {
	if src == nil || src == d {
		return
	}
	own := *d
	*d = *src
	// Buffers must not be shared with src: d keeps its own.
	d.outBuf, d.subCoeffs, d.mixed, d.pcmHooked = own.outBuf, own.subCoeffs, own.mixed, own.pcmHooked
	d.bandX, d.collapse = own.bandX, own.collapse
	d.qab = own.qab
	d.coarseScratch = own.coarseScratch
	d.rangeDec = entcode.Decoder{}
	d.plc = own.plc
	d.prevEnergies = append(own.prevEnergies[:0], src.prevEnergies...)
	d.prevLogE = append(own.prevLogE[:0], src.prevLogE...)
	d.prevLogE2 = append(own.prevLogE2[:0], src.prevLogE2...)
	d.backgroundLogE = append(own.backgroundLogE[:0], src.backgroundLogE...)
	d.plcTail = own.plcTail
	if len(d.plcTail) != len(src.plcTail) {
		d.plcTail = make([][]float32, len(src.plcTail))
	}
	for c := range src.plcTail {
		d.plcTail[c] = append(d.plcTail[c][:0], src.plcTail[c]...)
	}
	d.postFilter = own.postFilter
	if len(d.postFilter) != len(src.postFilter) {
		d.postFilter = make([]*PostFilter, len(src.postFilter))
	}
	for ch, filter := range src.postFilter {
		pf := d.postFilter[ch]
		if pf == nil || pf.carryLen != filter.carryLen {
			pf = newPostFilter(d.mode.FrameSize, filter.carryLen)
			d.postFilter[ch] = pf
		}
		pf.copyFrom(filter)
	}
	d.preemphMem = append(own.preemphMem[:0], src.preemphMem...)
}

// emitFrame de-emphasises the frameSize newest samples of every channel's
// synthesis memory into outBuf, scaled to [-1, 1], decimated by downsample
// and interleaved.
func (d *Decoder) emitFrame(frameSize int) []float32 {
	cc := d.mode.Channels
	d.outBuf = growFloat32(d.outBuf, frameSize/d.downsample*cc)
	out := d.outBuf
	if d.downsample != 1 || d.synthesisStageHook != nil {
		for c := 0; c < cc; c++ {
			d.emitDecimated(out, c, cc, frameSize)
		}
		return out
	}
	x0 := d.postFilter[0].history()[decodeBufferSize-frameSize:]
	if cc == 2 {
		x1 := d.postFilter[1].history()[decodeBufferSize-frameSize:]
		kernels.Deemphasis2(out, x0, x1, (*[2]float32)(d.preemphMem), d.accum)
	} else {
		d.deemphasis1(x0, out)
	}
	return out
}

// CELT's de-emphasis filter: the 48 kHz mode's coefficient (27853/32768) and
// VERY_SMALL. libopus evaluates x[i] + VERY_SMALL + mem in float and in that
// order; its accumulating loop without downsampling adds x[i] + mem first.
const (
	deemphCoef      = float32(0.850006103515625)
	deemphVerySmall = float32(1e-30)
)

// emitDecimated is emitFrame for channel c through a scratch copy: it serves
// the downsampled output and the test hook, which sees the filter's output
// before the scaling.
func (d *Decoder) emitDecimated(out []float32, c, cc, frameSize int) {
	d.pcmHooked = growFloat32(d.pcmHooked, frameSize)
	y := d.pcmHooked
	x := d.postFilter[c].history()[decodeBufferSize-frameSize:]
	mem := d.preemphMem[c]
	accumFirst := d.accum && d.downsample == 1
	for i := range y {
		var v float32
		if accumFirst {
			v = x[i] + mem
			v += deemphVerySmall
		} else {
			v = x[i] + deemphVerySmall
			v += mem
		}
		mem = float32(deemphCoef * v)
		y[i] = v
	}
	d.preemphMem[c] = mem
	if d.synthesisStageHook != nil {
		d.synthesisStageHook("pcm", c, widen(y))
	}
	for i := 0; i < frameSize/d.downsample; i++ {
		out[i*cc+c] = y[i*d.downsample] * celtFloatScale
	}
}

// deemphasis1 is the full-rate mono output.
func (d *Decoder) deemphasis1(x, out []float32) {
	mem := d.preemphMem[0]
	out = out[:len(x)]
	if d.accum {
		for i, v := range x {
			y := v + mem
			y += deemphVerySmall
			mem = float32(deemphCoef * y)
			out[i] = y * celtFloatScale
		}
	} else {
		for i, v := range x {
			y := v + deemphVerySmall
			y += mem
			mem = float32(deemphCoef * y)
			out[i] = y * celtFloatScale
		}
	}
	d.preemphMem[0] = mem
}

// SetAccumulate selects the deemphasis variant libopus uses when the frame
// is added onto existing output (celt_decode_with_ec's accum argument).
func (d *Decoder) SetAccumulate(on bool) { d.accum = on }

// decodeBandEnergies is superseded by UnquantizeCoarseEnergy (RFC 6716 §5.1.2).
// Kept as an unexported no-op to avoid compilation errors if referenced elsewhere.
func (d *Decoder) decodeBandEnergies(_ *entcode.Decoder) error {
	return nil
}

// spreadIcdf is the libopus spread_icdf table from celt/bands.c.
// Decoded as ec_dec_icdf(ec, spread_icdf, 5); logp=5 → 32 total probability.
// Symbols: 0=SPREAD_NONE, 1=SPREAD_LIGHT, 2=SPREAD_NORMAL, 3=SPREAD_AGGRESSIVE.
var spreadIcdf = [4]uint8{25, 23, 2, 0}

// decodeBandCoeffs decodes PVQ-quantized band coefficients using bit allocation.
// remaining is the PVQ budget (totalBits - tell, before stereo/skip bits).
// Stereo parameters (intensity, dualStereo) are decoded inside computeAllocation.
// Returns intensity and dualStereo for use by the caller's M/S conversion.
func (d *Decoder) decodeBandCoeffs(dec *entcode.Decoder, lenBytes, allocTrim int, isTransient bool, spread int, tfRes, offsets []int, quantLogE []float64, start, end int) (intensity int, dualStereo bool, err error) {
	numBands := d.mode.Bands.NumBands
	lm := d.mode.LM
	ch := d.codedChannels()

	// libopus: bits = (len*8 << BITRES) - ec_tell_frac(dec) - 1   (Q3 / eighth-bits)
	bitsQ3 := lenBytes*8<<3 - dec.TellFrac() - 1

	// Anti-collapse reservation (Q3 = 1<<BITRES) for transient frames with LM>=2.
	// The bit itself is a RAW bit read AFTER PVQ (see below).
	antiCollapseRsv := 0
	if isTransient && lm >= 2 && bitsQ3 >= (lm+2)<<3 {
		antiCollapseRsv = 1 << 3
	}
	bitsQ3 -= antiCollapseRsv
	if bitsQ3 < 0 {
		bitsQ3 = 0
	}

	// libopus-faithful compute_allocation: pulses[] are per-band Q3 PVQ budgets,
	// balance is the leftover, codedBands the last coded band.
	pulses, eBits, finePriority, balance, intensityV, codedBands, dualStereoV := computeAllocationScratch(dec, numBands, start, end, lm, ch, allocTrim, bitsQ3, offsets, &d.alloc)
	intensity, dualStereo = intensityV, dualStereoV

	// Fine energy — raw bits from END (do NOT affect forward rng). FORWARD band order.
	for i := start; i < end; i++ {
		fb := eBits[i]
		if fb <= 0 {
			continue
		}
		// unquant_fine_energy skips a band whose bits would read past the
		// buffer (only reachable on a malformed packet).
		if dec.ECTell()+ch*fb > dec.Storage()*8 {
			continue
		}
		for c := 0; c < ch; c++ {
			q2 := int(dec.DecodeBits(uint(fb)))
			offset := float32(float32((float32(q2)+0.5)*float32(int(1)<<uint(14-fb)))*(1.0/16384.0)) - 0.5
			idx := c*numBands + i
			quantLogE[idx] = float64(float32(quantLogE[idx]) + offset)
		}
	}

	// quant_all_bands: decode all PVQ bands into the interleaved normalised MDCT X[].
	M := 1 << uint(lm)
	frameLen := M * int(EBands48000[numBands])
	stride := d.xStride()
	zeroedFloat32(&d.bandX, ch*stride)
	X := d.bandX
	var Y []float32
	if ch == 2 {
		Y = X[stride : stride+frameLen]
	}
	if cap(d.collapse) < numBands*ch {
		d.collapse = make([]byte, numBands*ch)
	}
	collapse := d.collapse[:numBands*ch]
	clear(collapse)
	totalBitsQ3 := lenBytes*8<<3 - antiCollapseRsv
	seed := decodeAllBands(dec, start, end, X[:frameLen], Y,
		collapse, pulses, isTransient, spread, dualStereo, intensity, tfRes,
		totalBitsQ3, balance, lm, codedBands, d.lastFinalRange, d.disableInv, &d.qab)

	// Anti-collapse bit — RAW bit (ec_dec_bits), read AFTER PVQ. Does not affect rng.
	antiCollapseOn := false
	if antiCollapseRsv > 0 {
		antiCollapseOn = dec.DecodeBits(1) != 0
	}

	// Final fine energy pass — consumes any remaining raw bits after PVQ and
	// anti-collapse reservation. Like libopus, priority 0 bands are refined first.
	bitsLeft := lenBytes*8 - dec.ECTell()
	for prio := 0; prio < 2; prio++ {
		for i := start; i < end && bitsLeft >= ch; i++ {
			if eBits[i] >= MaxFineEnergy || finePriority[i] != prio {
				continue
			}
			for c := 0; c < ch; c++ {
				q2 := int(dec.DecodeBits(1))
				offset := float32(float32((float32(q2)-0.5)*float32(int(1)<<uint(14-eBits[i]-1))) * (1.0 / 16384.0))
				idx := c*numBands + i
				quantLogE[idx] = float64(float32(quantLogE[idx]) + offset)
				bitsLeft--
			}
		}
	}

	if antiCollapseOn {
		d.antiCollapse(X, collapse, pulses, quantLogE, lm, stride, seed, start, end)
	}

	return intensity, dualStereo, nil
}

func (d *Decoder) antiCollapse(X []float32, collapse []byte, pulses []int, logE []float64, lm, stride int, seed uint32, start, end int) {
	numBands := d.mode.Bands.NumBands
	ch := d.codedChannels()
	M := 1 << uint(lm)

	for i := start; i < end; i++ {
		n0 := int(EBands48000[i+1] - EBands48000[i])
		if n0 <= 0 {
			continue
		}
		depth := ((1 + pulses[i]) / n0) >> uint(lm)
		thresh := float32(0.5) * celtExp2Float32(-float32(0.125)*float32(depth))
		sqrt1 := float32(1.0) / float32(math.Sqrt(float64(n0*M)))

		for c := 0; c < ch; c++ {
			prev1 := float32(d.prevLogE[c*numBands+i])
			prev2 := float32(d.prevLogE2[c*numBands+i])
			if ch == 1 && len(d.prevLogE) >= 2*numBands {
				prev1 = max(prev1, float32(d.prevLogE[numBands+i]))
				prev2 = max(prev2, float32(d.prevLogE2[numBands+i]))
			}

			eDiff := float32(logE[c*numBands+i]) - min(prev1, prev2)
			if eDiff < 0 {
				eDiff = 0
			}

			r := float32(2.0) * celtExp2Float32(-eDiff)
			if lm == 3 {
				r *= float32(1.41421356)
			}
			r = min(thresh, r) * sqrt1

			offset := c*stride + int(EBands48000[i])*M
			if offset+n0*M > len(X) {
				continue
			}
			renorm := false
			mask := collapse[i*ch+c]
			for k := 0; k < M; k++ {
				if mask&(1<<uint(k)) != 0 {
					continue
				}
				for j := 0; j < n0; j++ {
					seed = celtLCGRand(seed)
					v := r
					if seed&0x8000 == 0 {
						v = -v
					}
					X[offset+(j<<uint(lm))+k] = v
				}
				renorm = true
			}
			if renorm {
				renormaliseVector(X[offset:], n0*M, 1.0)
			}
		}
	}
}

func celtExp2Float32(x float32) float32 {
	return float32(math.Exp(math.Ln2 * float64(x)))
}

func (d *Decoder) updateLogEnergyHistory(isTransient bool) {
	if isTransient {
		for i := range d.prevLogE {
			d.prevLogE[i] = min(d.prevLogE[i], d.prevEnergies[i])
		}
		return
	}
	copy(d.prevLogE2, d.prevLogE)
	copy(d.prevLogE, d.prevEnergies)
}

// SetStreamChannels is CELT_SET_CHANNELS: the coded channels of the next
// packets (1 or 2); the output keeps the decoder's channel count.
func (d *Decoder) SetStreamChannels(n int) {
	if n < 1 || n > 2 {
		n = 0
	}
	d.streamChannels = n
}

// codedChannels is st->stream_channels (C).
func (d *Decoder) codedChannels() int {
	if d.streamChannels > 0 {
		return d.streamChannels
	}
	return d.mode.Channels
}

// SetDownsample sets st->downsample: the decoder codes at 48 kHz and
// outputs 48 kHz/n (n = 1, 2, 3, 4 or 6), as libopus's CELT decoder does
// for a lower API rate.
func (d *Decoder) SetDownsample(n int) {
	if n < 1 {
		n = 1
	}
	d.downsample = n
}

// DecodePLC performs packet loss concealment (public API)
func (d *Decoder) DecodePLC() ([]float32, error) {
	return d.decodeLoss(), nil
}

// DecodeHybridLoss conceals the CELT layer of a hybrid frame left without
// CELT data (celt_decode_with_ec with len 0), using that frame's start and
// end bands as celt_decode_lost does.
func (d *Decoder) DecodeHybridLoss(start, end int) []float32 {
	d.lastStartBand, d.lastEndBand = start, end
	return d.decodeLoss()
}

// FrameSize returns the decoder's frame size in samples per channel at 48 kHz.
func (d *Decoder) FrameSize() int {
	return d.mode.FrameSize
}

// Channels returns the number of coded channels handled by the decoder.
func (d *Decoder) Channels() int {
	return d.mode.Channels
}

// SetPhaseInversionDisabled controls intensity-stereo phase inversion.
func (d *Decoder) SetPhaseInversionDisabled(disabled bool) {
	d.disableInv = disabled
}

// PhaseInversionDisabled reports the intensity-stereo phase inversion setting.
func (d *Decoder) PhaseInversionDisabled() bool {
	return d.disableInv
}

// Reset resets the decoder state
func (d *Decoder) Reset() {
	// Reset energy history.
	for i := range d.prevEnergies {
		d.prevEnergies[i] = 0
		d.prevLogE[i] = -28.0
		d.prevLogE2[i] = -28.0
	}
	d.lastFinalRange = 0
	d.lastStartBand = 0
	d.lastEndBand = 0
	for i := range d.backgroundLogE {
		d.backgroundLogE[i] = 0
	}
	d.highBandE = [2 * NumBands48000]float64{}
	d.lossDuration = 0
	d.plcDuration = 0
	d.skipPLC = true
	d.lastFrameType = frameNone
	d.prefilterAndFold = false
	d.lastPitchIndex = 0
	d.plcLPC = [2][celtLPCOrder]float32{}
	for c := range d.plcTail {
		clear(d.plcTail[c])
	}

	// Reset the post-filters and the synthesis memory
	d.twins = false
	for _, pf := range d.postFilter {
		pf.Reset()
	}
	for i := range d.preemphMem {
		d.preemphMem[i] = 0
	}

	d.frameCount = 0
}

// decodeDynalloc decodes per-band dynamic allocation boosts between alloc_trim and
// compute_allocation. Matches libopus celt_decode_with_ec dynalloc loop.
// Returns Q3 boost per band. Even when all boosts are 0, the range coder state advances.
// decodeDynalloc returns the band boosts together with libopus's tell
// (ec_tell_frac as last sampled) and total_bits (Q3, less every boost),
// which gate the following alloc_trim symbol.
func decodeDynalloc(dec *entcode.Decoder, numBands, start, end, lm, ch, totalBits int) ([]int, int, int) {
	return decodeDynallocInto(nil, dec, numBands, start, end, lm, ch, totalBits)
}

// decodeDynallocInto is decodeDynalloc writing the boosts into dst when it
// holds numBands values (cleared first), allocating otherwise.
func decodeDynallocInto(dst []int, dec *entcode.Decoder, numBands, start, end, lm, ch, totalBits int) ([]int, int, int) {
	var offsets []int
	if len(dst) >= numBands {
		offsets = dst[:numBands]
		clear(offsets)
	} else {
		offsets = make([]int, numBands)
	}
	dynallocLogp := 6
	// libopus: total_bits<<=BITRES (Q3), decreases as boosts are applied;
	// tell tracked via ec_tell_frac (Q3).
	totalQ3 := totalBits << 3
	tell := dec.TellFrac()

	for j := start; j < end; j++ {
		N0 := int(EBands48000[j+1] - EBands48000[j])
		M := N0 << uint(lm)
		width := ch * M
		// quanta = IMIN(width<<BITRES, IMAX(6<<BITRES, width))
		quanta := width << 3
		hi := width
		if hi < 48 {
			hi = 48
		}
		if quanta > hi {
			quanta = hi
		}
		// cap[j] = (caps[nbEBands*(2*LM+C-1)+j]+64)*C*N>>2  (boost upper bound)
		capsIdx := NumBands48000*(2*lm+ch-1) + j
		capVal := 255
		if capsIdx >= 0 && capsIdx < len(CacheCaps50) {
			capVal = int(CacheCaps50[capsIdx])
		}
		capj := (capVal + 64) * width >> 2

		loopLogp := dynallocLogp
		boost := 0
		for tell+(loopLogp<<3) < totalQ3 && boost < capj {
			flag := dec.DecodeBitLogp(uint(loopLogp))
			tell = dec.TellFrac()
			if !flag {
				break
			}
			boost += quanta
			totalQ3 -= quanta
			loopLogp = 1
		}
		offsets[j] = boost
		if boost > 0 {
			dynallocLogp--
			if dynallocLogp < 2 {
				dynallocLogp = 2
			}
		}
	}
	return offsets, tell, totalQ3
}

// tfSelectTable[lm][8] matches libopus tf_select_table in celt/bands.c.
// Index layout: [4*isTransient + 2*tfSelect + tfChanged].
var tfSelectTable = [4][8]int{
	{0, -1, 0, -1, 0, -1, 0, -1}, // LM=0
	{0, -1, 0, -2, 1, 0, 1, -1},  // LM=1
	{0, -2, 0, -3, 2, 0, 1, -1},  // LM=2
	{0, -2, 0, -3, 3, 0, 1, -1},  // LM=3
}

// celtTFDecode reads the time-frequency allocation bits and returns tf_res[i]
// per band. Faithful port of libopus tf_decode() (celt/bands.c).
func celtTFDecode(dec *entcode.Decoder, totalBits int, isTransient bool, numBands, start, end, lm int) []int {
	return celtTFDecodeInto(nil, dec, totalBits, isTransient, numBands, start, end, lm)
}

// celtTFDecodeInto is celtTFDecode writing into dst when it holds numBands
// values (cleared first), allocating otherwise.
func celtTFDecodeInto(dst []int, dec *entcode.Decoder, totalBits int, isTransient bool, numBands, start, end, lm int) []int {
	var tfRes []int
	if len(dst) >= numBands {
		tfRes = dst[:numBands]
		clear(tfRes)
	} else {
		tfRes = make([]int, numBands)
	}
	isT := 0
	if isTransient {
		isT = 1
	}
	budget := totalBits // dec->storage*8
	logp := 4
	if isTransient {
		logp = 2
	}
	// tf_select_rsv = LM>0 && ec_tell+logp+1 <= budget
	tfSelectRsv := 0
	if lm > 0 && dec.ECTell()+logp+1 <= budget {
		tfSelectRsv = 1
		budget--
	}

	curr := 0
	tfChanged := 0
	for i := start; i < end; i++ {
		if dec.ECTell()+logp <= budget {
			if dec.DecodeBitLogp(uint(logp)) {
				curr ^= 1
			}
			tfChanged |= curr
		}
		tfRes[i] = curr
		if isTransient {
			logp = 4
		} else {
			logp = 5
		}
	}

	lmC := lm
	if lmC < 0 {
		lmC = 0
	}
	if lmC > 3 {
		lmC = 3
	}
	tfSelect := 0
	if tfSelectRsv != 0 &&
		tfSelectTable[lmC][4*isT+0+tfChanged] != tfSelectTable[lmC][4*isT+2+tfChanged] {
		if dec.DecodeBitLogp(1) {
			tfSelect = 1
		}
	}
	for i := start; i < end; i++ {
		tfRes[i] = tfSelectTable[lmC][4*isT+2*tfSelect+tfRes[i]]
	}
	return tfRes
}
