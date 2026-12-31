package celt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"

	"github.com/darui3018823/opus/internal/dsp"
	"github.com/darui3018823/opus/internal/entcode"
	"github.com/darui3018823/opus/internal/kernels"
)

var encDebug = os.Getenv("OPUS_ENC_DEBUG") != ""
var encTrace = os.Getenv("OPUS_ENC_TRACE") != ""

// biasedLogE subtracts a quarter of the previous error from a band's log
// energy if that is within 2 of the previous frame's. Whether it is, is hard
// to predict, so it subtracts either the bias or zero. The bits of |d|
// compare like its value, with NaN above all others.
func biasedLogE(logE, prev, prevError float32) float32 {
	d := math.Float32bits(logE-prev) &^ (1 << 31)
	stable := uint32((int64(d) - int64(math.Float32bits(2))) >> 63)
	bias := math.Float32bits(float32(float32(0.25)*prevError)) & stable
	return logE - math.Float32frombits(bias)
}

func etr(enc *entcode.Encoder, label string) {
	if encTrace {
		fmt.Fprintf(os.Stderr, "[ENC %-12s] tell=%d tellf=%d rng=%08x\n",
			label, enc.ECTell(), enc.TellFrac(), enc.GetRng())
	}
}

// RateMode selects the bitrate control strategy for the CELT encoder.
type RateMode int

const (
	// RateModeCBR produces fixed-size packets equal to targetBytes.
	RateModeCBR RateMode = iota
	// RateModeVBR produces variable-size packets — the encoder shrinks the
	// packet to the actual bytes used after encoding (unconstrained VBR).
	RateModeVBR
	// RateModeCVBR is constrained VBR: like VBR but the output size is
	// clamped so the average bitrate stays close to the target. A per-frame
	// reservoir (vbrOffset) accumulates surplus/deficit.
	RateModeCVBR
)

// SignalType hints the dominant content type, letting application-driven
// heuristics tune their decisions. SignalUnknown applies the music/general
// defaults. The top-level encoder derives it from the Opus application
// (VOIP -> voice, audio/low-delay -> music).
type SignalType int

const (
	// SignalUnknown means no content hint is available; use general defaults.
	SignalUnknown SignalType = iota
	// SignalVoice marks speech-leaning content.
	SignalVoice
	// SignalMusic marks music/general-audio content.
	SignalMusic
)

// Encoder is a CELT encoder instance. Its output is decoded by the CELT decoder
// in this package: the encode path is the structural mirror of decodeCELTRange,
// emitting the same range-coder symbol sequence in the same order so that the
// (RFC-conformant) decoder reconstructs the signal.
// preemphCoef0 is mode->preemph[0] of the 48 kHz CELT mode
// (QCONST16(0.8500061035f, 15) in the float build).
const preemphCoef0 = float32(0.8500061035)

// FrameTrace records the analysis of the most recently coded CELT frame in
// the layouts the instrumented libopus encoder dumps ([CELT_ENC_*]), for
// the encoder oracle: the pre-emphasised analysis buffers (`in`, per channel
// overlap + frame), the MDCT coefficients (`freq`, interleaved short blocks
// on transients), band amplitudes and log energies, the frame decisions and
// the range coder position after tf_encode.
type FrameTrace struct {
	In          [][]float64
	Freq        [][]float64
	BandE       []float64 // channel-major, NBands per channel
	BandLogE    []float64
	IsTransient bool
	ShortBlocks int
	TFEstimate  float64
	TFChan      int
	Intra       bool
	PFOn        bool
	PitchIndex  int
	PFGain      float64
	PitchChange bool
	Analysis    AnalysisInfo
	PitchSearch int       // pitch_search result
	PitchRaw    int       // remove_doubling period
	PitchGain   float64   // remove_doubling gain
	PitchBuf    []float32 // downsampled pitch buffer
	// VBR state after the frame (st->vbr_reservoir / vbr_drift / vbr_offset)
	// and the compute_vbr inputs / result of a CELT-only VBR frame.
	VBRReservoir, VBRDrift, VBROffset int
	TemporalVBR                       float32
	VBRTarget, VBRBaseTarget          int
	LastCodedBandsIn                  int
	StereoSaving                      float32
	TotBoost                          int
	MaxDepth                          float32
	EquivRate                         int
	TFRes                             []int
	TFSelect                          int
	TellCoarse                        int       // ec_tell after the coarse energies
	TellTF                            int       // ec_tell after tf_encode
	OldBandE                          []float64 // oldBandE right after the coarse quantisation
	CoarseError                       []float64 // the coarse residual (error) right after the coarse quantisation
	// After the allocation trim: ec_tell_frac, the spread decision, the
	// coded dynalloc boosts, the trim and the stereo decisions.
	TellFracTrim int
	Spread       int
	Offsets      []int
	AllocTrim    int
	TotalBoost   int
	// The allocation result and the range coder position after the fine
	// energies, the PVQ and the final fine bits.
	Bits            int
	AntiCollapseRsv int
	CodedBands      int
	Intensity       int
	DualStereo      bool
	Balance         int
	Pulses          []int
	FineQuant       []int
	FinePriority    []int
	TellFine        int
	TellFinal       int
	BandTellFrac    []int // ec_tell_frac after each coded band (quant_all_bands)
	PacketBytes     int
}

// LastFrameTrace returns the trace of the most recently coded frame. Its
// slices are reused by the next frame. Frames are recorded only while
// EnableFrameTraces is in effect.
func (e *Encoder) LastFrameTrace() FrameTrace { return e.lastTrace }

// frameTraceUsers counts the EnableFrameTraces holders. Recording the trace
// copies the frame input, spectrum and decisions, so it is off unless asked
// for.
var frameTraceUsers atomic.Int32

// EnableFrameTraces turns on FrameTrace recording for every encoder
// until the returned release function is called. Oracle tests call it
// before encoding. Recording does not change the encoded output.
func EnableFrameTraces() (release func()) {
	frameTraceUsers.Add(1)
	var once sync.Once
	return func() { once.Do(func() { frameTraceUsers.Add(-1) }) }
}

func frameTracesEnabled() bool { return frameTraceUsers.Load() > 0 }

// coarseScratch holds the range coder snapshots and the intra-pass energies
// of quantCoarseEnergy's intra/inter decision, reused across frames.
type coarseScratch struct {
	passes                   [2]coarsePass
	encStart, encIntra       entcode.Encoder
	oldEBandsIntra, errIntra []float64
}

// frameScratch holds encodeRange's per-frame buffers.
type frameScratch struct {
	bandE, logE, logE2, coarseError []float64
	x                               []float32
	bufs                            [][]float32
	tfRes                           []int
	collapse                        []byte
}

// scratchF64 returns s resized to n and zeroed, growing it when needed.
func scratchF64(s *[]float64, n int) []float64 {
	if cap(*s) < n {
		*s = make([]float64, n)
	}
	out := (*s)[:n]
	for i := range out {
		out[i] = 0
	}
	return out
}

// scratchInt is scratchF64 for ints.
func scratchInt(s *[]int, n int) []int {
	if cap(*s) < n {
		*s = make([]int, n)
	}
	out := (*s)[:n]
	for i := range out {
		out[i] = 0
	}
	return out
}

// scratchRows returns rows[:n] with each row of length m. The caller
// overwrites every element.
func scratchRows(rows *[][]float32, n, m int) [][]float32 {
	if cap(*rows) < n {
		*rows = make([][]float32, n)
	}
	out := (*rows)[:n]
	for c := range out {
		out[c] = growFloat32(out[c], m)
	}
	return out
}

// appendTraceRows copies rows into dst's rows, reusing their storage.
func appendTraceRows(dst [][]float64, rows [][]float32) [][]float64 {
	full := dst[:cap(dst)]
	dst = dst[:0]
	for c, row := range rows {
		var buf []float64
		if c < len(full) {
			buf = full[c][:0]
		}
		for _, v := range row {
			buf = append(buf, float64(v))
		}
		dst = append(dst, buf)
	}
	return dst
}

// averageInto sets a[i] to the float32 mean 0.5*a[i] + 0.5*b[i].
func averageInto(a, b []float32) {
	b = b[:len(a)]
	for i, v := range a {
		a[i] = float32(0.5*v) + float32(0.5*b[i])
	}
}

// scaleUpsampled scales the MDCT bins of a zero-stuffed input below its
// Nyquist frequency by the upsampling factor and clears the rest.
func scaleUpsampled(coeffs []float32, upsample int) {
	bound := len(coeffs) / upsample
	kernels.Scale(coeffs, coeffs[:bound], float32(upsample))
	clear(coeffs[bound:])
}

type Encoder struct {
	// Forward MDCT outputs reused between frames: mdctOut/mdctCoeffs hold
	// compute_mdcts' result for the frame, mdctLong the logE2 long block.
	mdctOut    [2][]float32
	mdctCoeffs [2][]float32
	mdctShort  []float32
	mdctLong   [2][]float32
	// qab is the quant_all_bands scratch reused between frames.
	qab quantAllBandsScratch
	// rangeEnc is the range coder of a CELT-only frame, and packet the frame
	// it wrote; both reuse their buffers.
	rangeEnc    entcode.Encoder
	packet      []byte
	lastTrace   FrameTrace
	traceCoeffs [][]float32
	// traceBandLogE keeps the unbiased band energies for the trace.
	traceBandLogE []float64
	// coarse holds quantCoarseEnergy's two-pass snapshots.
	coarse coarseScratch
	// frame is the per-frame work storage of encodeRange, reused between
	// frames (nothing outlives the frame: the trace copies what it keeps).
	frame         frameScratch
	alloc         allocScratch
	dynalloc      dynallocScratch
	mode          *Mode
	celtMode      *dsp.CELTMode // forward (analysis) MDCT, N-point long block
	shortCeltMode *dsp.CELTMode // forward MDCT for transient short blocks (NBase-point)

	// Per-channel streaming state.
	overlap    [][]float32 // MDCT analysis overlap memory (Overlap samples each)
	preemphMem []float64   // pre-emphasis filter memory (×32768 domain: 0.85*prev)

	// Encoder configuration.
	bitrate    int
	complexity int
	rateMode   RateMode
	dtx        bool       // discontinuous transmission: minimal packets for silence
	signalType SignalType // content hint (voice/music) for application-driven heuristics
	disableInv bool       // disable intensity-stereo phase inversion
	// endBand is the number of coded bands (the CELT "end" band). 0 means full
	// band (mode.Bands.NumBands). A smaller value limits the coded bandwidth
	// (NB=13, WB=17, SWB=19, FB=21), matching the decoder's per-config band count.
	// It is a configuration field, not reset by Reset (libopus keeps end out of
	// OPUS_RESET_STATE).
	endBand int

	// Inter-frame coarse-energy predictor state (oldBandE), channel-major
	// mean-subtracted log2-amplitude. Mirrors the decoder's prevEnergies.
	prevBandEnergies []float64
	// energyError is libopus st->energyError: the residual left after the
	// fine energy quantisation of the previous frame, clamped to ±0.5. When a
	// band's energy is stable it biases the next coarse quantisation towards
	// the previous error so the gain stays constant.
	energyError []float64
	// delayedIntra is libopus st->delayedIntra, the leaky sum of the
	// coarse-energy loss distortion that triggers intra coding without the
	// two-pass search (complexity < 4). forceIntra mirrors
	// OPUS_SET_PREDICTION_DISABLED; lossRate is the packet loss percentage
	// (OPUS_SET_PACKET_LOSS_PERC) that biases the two-pass decision.
	delayedIntra float32
	forceIntra   bool
	// disablePF is st->disable_pf (CELT_SET_PREDICTION <= 1): no pitch
	// prefilter on the frame after a mode transition.
	disablePF bool
	lossRate  int
	// foldSeed mirrors the decoder's lastFinalRange (the range value used to seed
	// PVQ noise folding). Because the range register evolves identically in the
	// encoder and decoder for the same symbols, storing enc.GetRng() before flush
	// reproduces the decoder's lastFinalRange for the next frame.
	foldSeed   uint32
	finalRange uint32
	frameCount int

	// Spreading-decision state (libopus st->tonal_average / st->spread_decision).
	// tonal_average is the recursively-averaged tonality measure; lastSpread is
	// the previous frame's decision, used for hysteresis.
	tonalAverage int
	lastSpread   int
	// hfAverage / tapsetDecision are libopus st->hf_average and
	// st->tapset_decision: the high-frequency flatness follower and the
	// prefilter tapset it selects (spreading_decision).
	hfAverage      int
	tapsetDecision int
	// lsbDepth is OPUS_SET_LSB_DEPTH (24 for float input, 16 for int16),
	// used by the dynalloc noise floor.
	lsbDepth int
	// analysisScratch is the float32 work buffer of transient_analysis and
	// tone_detect (frame + overlap samples each).
	analysisScratch []float32
	// Pitch prefilter state (libopus st->prefilter_mem, prefilter_period /
	// gain / tapset). e.overlap doubles as st->in_mem: the last overlap
	// samples of the previous filtered frame. overlapMax is
	// st->overlap_max, the peak of the previous frame's overlap region used
	// by the input silence test.
	// prefilterMem[c] is the start of prefilterPre[c], which has room for the
	// frame behind it.
	prefilterMem       [][]float32
	prefilterPre       [][]float32
	window32           []float32 // the overlap window in float32 for the comb filter
	prefilterPitch     []float32
	pitchSearchScratch pitchSearchScratch
	// upsample is st->upsample (resampling_factor(Fs)): an input below 48 kHz
	// reaches the 48 kHz mode zero-stuffed by this factor; the MDCT bins
	// above the input's Nyquist are cleared and the rest scaled by it.
	upsample int
	// streamChannels is CELT_SET_CHANNELS (st->stream_channels): the number
	// of coded channels, 1 or the input channel count. A stereo input coded
	// as a mono stream averages the two MDCTs (CC=2, C=1).
	streamChannels  int
	bandTellScratch []int
	// analysis is the tonality analysis result for the frame
	// (CELT_SET_ANALYSIS); Valid is false below complexity 7.
	analysis AnalysisInfo
	// silkSignalType / silkOffset are CELT_SET_SILK_INFO: the SILK signal
	// type (2 = voiced) and quantisation offset of the hybrid packet's SILK
	// part, which steer the weak-transient rule, tf_res and the VBR target.
	silkSignalType  int
	silkOffset      int
	prefilterPeriod int
	prefilterGain   float32
	prefilterTapset int
	overlapMax      float32

	// consecTransient counts consecutive transient frames (libopus
	// st->consec_transient). It gates the anti-collapse decision: anti-collapse
	// is enabled while consecTransient < 2.
	consecTransient int

	// intensity is the previous frame's intensity-stereo starting band (libopus
	// st->intensity), kept across frames so the hysteresis decision is stable.
	// Zeroed by Reset, matching libopus OPUS_RESET_STATE.
	intensity int
	// energyMask is st->energy_mask: the per-frame, channel-major surround
	// SMR (21 bands per channel) of the multistream surround analysis; nil
	// without one. lfe is st->lfe (OPUS_SET_LFE): the stream carries a
	// low-frequency effects channel.
	energyMask     []float64
	lfe            bool
	lastCodedBands int

	// CVBR reservoir: accumulated bit surplus/deficit in Q8 bits. Positive means
	// the encoder has used fewer bits than the target and can afford to spend
	// more; negative means it has overspent. Clamped to [-maxReservoir, maxReservoir].
	// libopus VBR state: vbr_reservoir / vbr_drift / vbr_offset (eighth
	// bits) and vbr_count; specAvg is st->spec_avg, the temporal VBR
	// follower; stereoSaving is st->stereo_saving from alloc_trim_analysis.
	vbrReservoir int
	vbrDrift     int
	vbrOffset    int
	vbrCount     int
	specAvg      float32
	stereoSaving float32
}

// FinalRange returns the range coder rng after the most recent Encode (before
// flush). For a correctly paired packet it equals the decoder's LastFinalRange.
func (e *Encoder) FinalRange() uint32 { return e.finalRange }

// EncoderConfig holds encoder configuration
type EncoderConfig struct {
	Bitrate    int      // Target bitrate in bps
	Complexity int      // Complexity level (0-10)
	RateMode   RateMode // Rate control mode (CBR/VBR/CVBR)
}

// DefaultEncoderConfig returns default encoder configuration
func DefaultEncoderConfig() *EncoderConfig {
	return &EncoderConfig{
		Bitrate:    64000,       // 64 kbps
		Complexity: 5,           // Medium complexity
		RateMode:   RateModeCBR, // CBR (backward compatible)
	}
}

// NewEncoder creates a new CELT encoder
func NewEncoder(frameSize, sampleRate, channels int, config *EncoderConfig) (*Encoder, error) {
	if channels < 1 || channels > 2 {
		return nil, errors.New("celt: only mono and stereo supported")
	}

	if config == nil {
		config = DefaultEncoderConfig()
	}

	mode := NewMode(frameSize, sampleRate, channels)
	overlap := mode.Overlap
	win := celtWindow(overlap)
	celtMode := dsp.NewCELTMode(frameSize, overlap, win)
	// Short-block analysis MDCT (NBase samples), the encode counterpart of the
	// decoder's shortCeltMode, used to limit pre-echo on transient frames.
	shortCeltMode := dsp.NewCELTMode(overlap, overlap, win)

	e := &Encoder{
		mode:          mode,
		celtMode:      celtMode,
		shortCeltMode: shortCeltMode,
		overlap:       make([][]float32, channels),
		preemphMem:    make([]float64, channels),
		bitrate:       config.Bitrate,
		complexity:    config.Complexity,
		rateMode:      config.RateMode,
		// libopus opus_custom_encoder_init defaults.
		tonalAverage: 256,
		lastSpread:   spreadNormal,
		lsbDepth:     24,
	}
	e.prefilterMem = make([][]float32, channels)
	e.prefilterPre = make([][]float32, channels)
	e.window32 = celtWindow(overlap)
	for c := 0; c < channels; c++ {
		e.overlap[c] = make([]float32, overlap)
		e.prefilterPre[c] = make([]float32, combFilterMaxPeriod+frameSize)
		e.prefilterMem[c] = e.prefilterPre[c][:combFilterMaxPeriod:combFilterMaxPeriod]
	}

	// oldBandE history is zeroed by libopus OPUS_RESET_STATE.
	e.prevBandEnergies = make([]float64, channels*mode.Bands.NumBands)
	e.energyError = make([]float64, channels*mode.Bands.NumBands)
	e.delayedIntra = 1

	return e, nil
}

// targetBytes returns the fixed payload size (bytes) for this frame. The decoder
// uses len(packet)*8 as its bit-allocation budget, so the encoder commits to this
// size up front, runs the whole allocation against it, and pads the output to it.
// opus_encode_native: a CBR packet is cbr_bytes = (bitrate_to_bits + 4) / 8
// including the TOC, so the CELT payload is one byte less.
func (e *Encoder) targetBytes() int {
	if e.rateMode != RateModeCBR {
		// libopus: nb_compr_bytes = max_data_bytes-1 with max_data_bytes
		// capped at 1276; celt_encode_with_ec shrinks to the VBR target.
		return 1275
	}
	frameBits := e.bitrate * 6 / (6 * e.mode.SampleRate / e.mode.FrameSize)
	tb := (frameBits+4)/8 - 1
	if tb < 2 {
		tb = 2
	}
	if tb > 1275 {
		tb = 1275
	}
	return tb
}

// Encode encodes one CELT frame (interleaved float64 PCM, FrameSize*Channels).
func (e *Encoder) Encode(samples []float64) ([]byte, error) {
	_, out, err := e.encodeRange(samples, nil, e.targetBytes(), 0, -1, false)
	return bytes.Clone(out), err
}

// EncodeMax encodes one CELT frame into at most maxBytes (opus_encode_native's
// nb_compr_bytes = max_data_bytes - 1: the CBR size, or the cap a VBR frame
// shrinks from).
func (e *Encoder) EncodeMax(samples []float64, maxBytes int) ([]byte, error) {
	out, err := e.EncodeMaxShared(samples, maxBytes)
	return bytes.Clone(out), err
}

// EncodeMaxShared is EncodeMax returning the encoder's own buffer, which the
// next frame overwrites.
func (e *Encoder) EncodeMaxShared(samples []float64, maxBytes int) ([]byte, error) {
	if maxBytes > 1275 {
		maxBytes = 1275
	}
	_, out, err := e.encodeRange(samples, nil, maxBytes, 0, -1, false)
	return out, err
}

// SetEnergyMask sets the transient per-frame surround SMR. It is internal to
// the parent surround encoder and is copied so callers may reuse their buffer.
func (e *Encoder) SetEnergyMask(mask []float64) {
	if len(mask) == 0 {
		e.energyMask = e.energyMask[:0]
		return
	}
	e.energyMask = append(e.energyMask[:0], mask...)
}

// SetLFE is OPUS_SET_LFE: the stream is a low-frequency effects channel
// (only the first bands are coded, no transient / TF / prefilter analysis).
func (e *Encoder) SetLFE(lfe bool) { e.lfe = lfe }

// LFE reports whether the stream is coded as a low-frequency effects channel.
func (e *Encoder) LFE() bool { return e.lfe }

// EncodeRedundant encodes a standalone fullband CELT frame of exactly nbytes,
// used for the 5 ms redundant frame that smooths a hybrid->CELT transition. The
// caller resets the encoder first so the frame carries no overlap history, which
// matches the decoder's freshly reset redundant-frame decoder. The output is a
// fixed-size (CBR) packet padded to nbytes regardless of the encoder's rate mode.
func (e *Encoder) EncodeRedundant(samples []float64, nbytes int) ([]byte, error) {
	if nbytes < 2 {
		return nil, errors.New("celt: invalid redundancy size")
	}
	// OPUS_SET_VBR(0) + OPUS_SET_BITRATE(OPUS_BITRATE_MAX) + CELT_SET_START_BAND(0).
	savedMode, savedBitrate := e.rateMode, e.bitrate
	e.rateMode = RateModeCBR
	e.bitrate = 0
	_, out, err := e.encodeRange(samples, nil, nbytes, 0, -1, false)
	e.rateMode, e.bitrate = savedMode, savedBitrate
	return bytes.Clone(out), err
}

// EncodePrefill is the 2-byte "dummy" encode opus_encode_native runs on a
// freshly reset CELT encoder to prefill its history with the 2.5 ms before
// a frame that follows a mode transition (celt_encode_with_ec(..., dummy,
// 2, NULL)). The output is discarded; only the state update matters, so it
// runs with the encoder's current rate mode, bitrate and band limits like
// libopus (startBand is CELT_SET_START_BAND at that point: 17 for a hybrid
// frame, 0 otherwise).
func (e *Encoder) EncodePrefill(samples []float64, startBand int) error {
	_, _, err := e.encodeRange(samples, nil, 2, startBand, -1, false)
	return err
}

// SetLossRate is OPUS_SET_PACKET_LOSS_PERC on the CELT encoder: the expected
// packet loss biases the coarse-energy intra decision and the prefilter's
// tapset choice.
func (e *Encoder) SetLossRate(perc int) {
	if perc < 0 {
		perc = 0
	}
	if perc > 100 {
		perc = 100
	}
	e.lossRate = perc
}

// LossRate reports OPUS_SET_PACKET_LOSS_PERC.
func (e *Encoder) LossRate() int { return e.lossRate }

// SetPrediction is CELT_SET_PREDICTION: 0 disables the pitch prefilter and
// forces intra energy coding, 1 only disables the prefilter, 2 enables both
// (the normal setting).
func (e *Encoder) SetPrediction(v int) {
	e.disablePF = v <= 1
	e.forceIntra = v == 0
}

// EncodeHybrid writes the CELT high-band layer of a hybrid frame into an
// already-started range encoder. The SILK layer must already have written its
// symbols. maxBytes is the maximum shared Opus frame payload size. In VBR mode,
// the returned size is the final payload size selected before CELT allocation.
func (e *Encoder) EncodeHybrid(samples []float64, enc *entcode.Encoder, maxBytes, start, end int, sourceSilence bool) (int, error) {
	if enc == nil {
		return 0, errors.New("celt: nil range encoder")
	}
	if maxBytes < 2 {
		return 0, errors.New("celt: invalid hybrid payload size")
	}
	targetBytes, _, err := e.encodeRange(samples, enc, maxBytes, start, end, sourceSilence)
	return targetBytes, err
}

func (e *Encoder) encodeRange(samples []float64, sharedEnc *entcode.Encoder, maxTargetBytes, startBand, endBand int, sourceSilence bool) (int, []byte, error) {
	if len(samples) != e.mode.FrameSize*e.mode.Channels {
		return 0, nil, errors.New("celt: invalid input size")
	}

	// CC = st->channels (input channels), ch = C = st->stream_channels
	// (coded channels). The analysis buffers, prefilter and MDCTs run on
	// CC channels; everything from the band energies on runs on C.
	CC := e.mode.Channels
	ch := e.streamChannels
	if ch < 1 || ch > CC {
		ch = CC
	}
	numBands := e.mode.Bands.NumBands
	nbEBands := NumBands48000
	lm := e.mode.LM
	frameSize := e.mode.FrameSize
	ov := e.mode.Overlap
	shared := sharedEnc != nil
	// hybrid is celt_encode_with_ec's `hybrid = start != 0`: it also holds
	// for the hybrid prefill, which codes into a private 2-byte buffer.
	hybrid := startBand != 0
	tell0Frac := 1
	tell0 := 1
	if shared {
		tell0 = sharedEnc.ECTell()
		tell0Frac = sharedEnc.TellFrac()
	}
	start, end := startBand, numBands
	if start < 0 {
		start = 0
	}
	if start > numBands {
		start = numBands
	}
	if endBand > 0 {
		end = endBand
	} else if e.endBand > 0 && e.endBand < numBands {
		end = e.endBand
	}
	if end > numBands {
		end = numBands
	}
	if end < start {
		end = start
	}
	M := 1 << uint(lm)
	frameLen := M * int(EBands48000[numBands])
	if maxTargetBytes < 2 {
		maxTargetBytes = 2
	}
	_ = sourceSilence

	// --- Analysis: pre-emphasis, forward MDCT, band energy, normalisation ---
	X := growFloat32(e.frame.x, ch*frameLen)
	e.frame.x = X
	// bandE holds per-band amplitude in libopus channel-major [c*nbEBands+i]
	// layout (used by stereo intensity/split inside quant_all_bands).
	bandE := scratchF64(&e.frame.bandE, 2*nbEBands)
	logE := scratchF64(&e.frame.logE, ch*numBands)

	// Pass 1: pre-emphasis and build the per-channel analysis buffers
	// [overlap(prev) ‖ preemph(frame)], length frameSize+overlap. This is the
	// time-domain signal both the transient detector and the forward MDCT read.
	bufs := scratchRows(&e.frame.bufs, CC, frameSize+ov)
	for c := 0; c < CC; c++ {
		// The analysis (tone / transient detectors) sees the raw pre-emphasised
		// history; run_prefilter swaps in the filtered tail before the MDCT.
		copy(bufs[c][:ov], e.prefilterMem[c][combFilterMaxPeriod-ov:])
	}
	// celt_preemphasis (float build): x = CELT_SIG_SCALE * pcm, inp = x - m,
	// m = coef0 * x, all in float32 with the 48 kHz mode's coef0 =
	// 0.8500061035f (the stored float64 holds a float32 value exactly).
	if CC == 1 {
		mem := kernels.PreEmphasis(bufs[0][ov:][:frameSize], samples, float32(preemphCoef0), float32(e.preemphMem[0]))
		e.preemphMem[0] = float64(mem)
	} else {
		mem := kernels.PreEmphasisStereo(bufs[0][ov:][:frameSize], bufs[1][ov:][:frameSize], samples,
			float32(preemphCoef0), [2]float32{float32(e.preemphMem[0]), float32(e.preemphMem[1])})
		e.preemphMem[0], e.preemphMem[1] = float64(mem[0]), float64(mem[1])
	}
	// libopus input silence test: the peak over the frame plus the previous
	// frame's overlap region against one LSB of the declared input depth.
	// The sample counts are C*(N-overlap) and C*overlap interleaved samples
	// (celt_encode_with_ec reads them with the coded channel count).
	pcmSilence := false
	{
		nOverlap := min(ch*(frameSize-ov), len(samples))
		overlapMax := kernels.MaxAbs64(samples[nOverlap:min(nOverlap+ch*ov, len(samples))])
		if !shared || tell0 == 1 {
			sampleMax := e.overlapMax
			if v := kernels.MaxAbs64(samples[:nOverlap]); v > sampleMax {
				sampleMax = v
			}
			if overlapMax > sampleMax {
				sampleMax = overlapMax
			}
			pcmSilence = sampleMax <= float32(1)/float32(int32(1)<<uint(e.lsbDepth))
		}
		e.overlapMax = overlapMax
	}

	// Transient detection (short MDCT blocks reduce pre-echo on attacks). The
	// isTransient flag is only coded for LM>0; the bit's budget guard below is
	// satisfied for every non-degenerate packet (the symbols before it cost only
	// a couple of bits), so committing to short blocks here cannot desync.
	// --- Byte budget (celt_encode_with_ec) ---
	// nbCompressedBytes starts at the caller's maximum: the CBR packet size,
	// or the 1275-byte packet cap in VBR. The constrained-VBR bound may
	// shrink it before any symbol is coded; the VBR target shrinks it again
	// after the allocation trim. Until then every budget guard reads
	// totalBits = nbCompressedBytes*8, as libopus does. The hybrid path
	// (shared range coder) keeps its own sizing further down.
	vbrOn := e.rateMode != RateModeCBR
	constrainedVBR := e.rateMode == RateModeCVBR
	nbFilledBytes := 0
	if shared {
		nbFilledBytes = (tell0 + 4) >> 3
	}
	nbCompressedBytes := maxTargetBytes
	vbrRate := 0
	effectiveBytes := nbCompressedBytes - nbFilledBytes
	if vbrOn && e.bitrate > 0 {
		// bitrate_to_bits(bitrate, Fs, frame_size) << BITRES (VBR without
		// a bitrate, OPUS_BITRATE_MAX, codes the whole budget)
		vbrRate = (e.bitrate * 6 / (6 * e.mode.SampleRate / frameSize)) << 3
		effectiveBytes = vbrRate >> 6
	}
	nbAvailableBytes := nbCompressedBytes - nbFilledBytes
	equivRate := (nbCompressedBytes * 8 * 50 << uint(3-lm)) - (40*ch+20)*((400>>uint(lm))-50)
	if e.bitrate > 0 {
		if r := e.bitrate - (40*ch+20)*((400>>uint(lm))-50); r < equivRate {
			equivRate = r
		}
	}
	enc := sharedEnc
	if enc == nil {
		enc = &e.rangeEnc
		enc.Reset(nbCompressedBytes)
	}
	if vbrRate > 0 && constrainedVBR && !shared {
		// Computes the max bit-rate allowed in VBR mode to avoid violating
		// the target rate and buffering. Clamped to at least two bytes when
		// the encoder is entirely empty.
		vbrBound := vbrRate
		maxAllowed := (vbrRate + vbrBound - e.vbrReservoir) >> 6
		if maxAllowed < 2 {
			maxAllowed = 2
		}
		if maxAllowed > nbAvailableBytes {
			maxAllowed = nbAvailableBytes
		}
		if maxAllowed < nbAvailableBytes {
			nbCompressedBytes = nbFilledBytes + maxAllowed
			nbAvailableBytes = maxAllowed
			enc.Shrink(nbCompressedBytes)
		}
	}
	totalBits := nbCompressedBytes * 8
	targetBytes := nbCompressedBytes

	// The silence flag (logp 15) is the first symbol of a CELT-only frame;
	// a hybrid frame never codes it. A silent frame shrinks a VBR budget to
	// two bytes and pretends every remaining bit is used, so no further
	// symbol fits while the analysis still updates the encoder state.
	silence := pcmSilence
	if enc.ECTell() == 1 {
		enc.EncodeBitLogp(silence, 15)
	} else {
		silence = false
	}
	if silence {
		// DTX (a Go policy: libopus decides DTX at the Opus layer) sends
		// the same minimal frame in CBR.
		if vbrRate > 0 || e.dtx {
			if nbFilledBytes+2 < nbCompressedBytes {
				nbCompressedBytes = nbFilledBytes + 2
			}
			effectiveBytes = nbCompressedBytes
			totalBits = nbCompressedBytes * 8
			nbAvailableBytes = 2
			targetBytes = nbCompressedBytes
			enc.Shrink(nbCompressedBytes)
		}
		// Pretend we've filled all the remaining bits with zeros.
		tell0 = nbCompressedBytes * 8
		enc.AddTellBits(tell0 - enc.ECTell())
	}
	etr(enc, "silence")

	// tone_detect first: a dominant pure tone disables the transient detector
	// near DC, biases dynalloc and gates tf_analysis and the prefilter.
	n := frameSize + ov
	if len(e.analysisScratch) < 2*n {
		e.analysisScratch = make([]float32, 2*n)
	}
	toneIn := toneInput(bufs, n, e.analysisScratch[n:])
	detectTransient := e.complexity >= 1 && !e.lfe
	// Reduces the likelihood of energy instability on fricatives at low
	// bitrate in hybrid mode.
	allowWeakTransients := hybrid && effectiveBytes < 15 && e.silkSignalType != 2
	// The transient detector's serial passes come first, as they gather the
	// tone detector's serial sums on the way.
	var passes transientPasses
	var toneSums [len(kernels.ToneLags)]float32
	toneSumsEnd := 0
	if detectTransient {
		if toneMaxDelayLog(e.mode.SampleRate) == toneMaxLog {
			toneSumsEnd = n - 2<<toneMaxLog
		}
		toneSums = passes.run(bufs, n, allowWeakTransients, e.analysisScratch[:n], toneIn, toneSumsEnd)
	}
	toneFreq, toneishness := toneDetect(toneIn, e.mode.SampleRate, toneSums, toneSumsEnd)
	isTransient := false
	tfChan := 0
	tfEstimate := 0.0
	weakTransient := false
	if detectTransient {
		var tfEst32 float32
		isTransient, tfEst32, tfChan, weakTransient = transientAnalysis32(&passes, CC, allowWeakTransients, toneFreq, toneishness)
		tfEstimate = float64(tfEst32)
		if CC == 2 && ch == 1 {
			tfChan = 0
		}
	}
	if v := float32(1) - float32(tfEstimate); v < toneishness {
		toneishness = v
	}
	// Pitch prefilter (run_prefilter): the comb filter is applied to the
	// analysis buffers in place and its history advanced, whether or not the
	// pitch search is enabled for this frame.
	// libopus reads `tell` here, captured before the silence flag was coded
	// (and replaced by the full budget on a silent frame).
	pfEnabled := ((e.lfe && nbAvailableBytes > 3) || nbAvailableBytes > 12*ch) && !hybrid && !silence && tell0+16 <= totalBits && !e.disablePF
	pf := e.runPrefilter(bufs, frameSize, ov, pfEnabled, float32(tfEstimate), nbAvailableBytes, toneFreq, toneishness, e.window32)
	// pitch_change reads the previous period (clamped by run_prefilter) and
	// gain, which are only replaced at the end of the frame.
	pitchChange := (pf.gain > 0.4 || e.prefilterGain > 0.4) && (!e.analysis.Valid || e.analysis.Tonality > 0.3) &&
		(float64(pf.pitchIndex) > float64(1.26*float64(e.prefilterPeriod)) || float64(pf.pitchIndex) < float64(0.79*float64(e.prefilterPeriod)))
	// === Header symbols, in decoder order (decodeCELTRange) ===

	// Post-filter parameters (CELT-only): the flag, and when enabled the
	// period as octave + mantissa, the quantised gain and the tapset.
	if !pf.pfOn {
		if !hybrid && tell0+16 <= totalBits {
			enc.EncodeBitLogp(false, 1)
		}
	} else {
		enc.EncodeBitLogp(true, 1)
		pi := uint32(pf.pitchIndex + 1)
		octave := uint(entcode.ILog(pi) - 5)
		enc.EncodeUint(uint32(octave), 6)
		enc.EncodeBits(pi-(16<<octave), 4+octave)
		enc.EncodeBits(uint32(pf.qg), 3)
		enc.EncodeIcdf(pf.tapset, tapsetIcdf[:], 2)
	}

	// A transient whose flag no longer fits is dropped before the band
	// energies are computed, so that everything derived from them (the
	// temporal VBR follower too) sees the long block. libopus sets
	// transient_got_disabled whether or not the frame was transient (a
	// silent frame too), which advances consec_transient.
	transientGotDisabled := false
	if lm == 0 || enc.ECTell()+3 > totalBits {
		isTransient = false
		transientGotDisabled = true
	}

	// Pass 2: forward MDCT (M interleaved short blocks on transients, else one
	// long block), band energy, and per-band normalisation.
	//
	// logE2 (bandLogE2) is a second set of band log energies fed to the dynalloc
	// masking follower. On transient frames at complexity>=8 (secondMdct) it comes
	// from a full-length (long-block) MDCT of the same analysis buffer, giving the
	// follower the long block's superior frequency resolution while the actual
	// per-band energy (logE/bandE, used for normalisation and coarse energy) stays
	// short-block. Off transients (or below complexity 8) the long block IS the
	// actual MDCT, so logE2==logE — matching libopus' OPUS_COPY fallback.
	logE2 := scratchF64(&e.frame.logE2, ch*numBands)
	nBase := e.mode.NBase

	// computeSpectrum runs the forward MDCT (M interleaved short blocks when
	// transient, else one long block), band energy, normalised spectrum X and
	// logE for the given block type. The overlap-state copy reads the unchanged
	// analysis buffer, so calling this twice (after patch_transient_decision
	// promotes the frame to transient) advances the overlap exactly once.
	// computeMDCTs is compute_mdcts: the forward MDCT of every input channel
	// (M interleaved short blocks when transient), the overlap-state copy,
	// and for a stereo input coded as a mono stream the average of the two
	// channels' coefficients. The result holds C channels.
	computeMDCTs := func(transient bool) [][]float32 {
		out := e.mdctOut[:CC]
		for c := 0; c < CC; c++ {
			buf := bufs[c]
			e.mdctCoeffs[c] = growFloat32(e.mdctCoeffs[c], frameSize)
			coeffs := e.mdctCoeffs[c]
			if transient {
				// M short MDCTs over overlapping NBase windows, interleaved into the
				// layout the decoder's transient synthesis expects (coeff k+i*M).
				e.mdctShort = growFloat32(e.mdctShort, nBase)
				for b := 0; b < M; b++ {
					sub := buf[b*nBase : b*nBase+nBase+ov]
					sc := e.shortCeltMode.CLTMDCTForwardInto(sub, e.mdctShort)
					for i, v := range sc {
						coeffs[b+i*M] = v
					}
				}
			} else {
				coeffs = e.celtMode.CLTMDCTForwardInto(buf, coeffs)
			}
			out[c] = coeffs
		}
		if CC == 2 && ch == 1 {
			averageInto(out[0], out[1])
			out = out[:1]
		}
		if e.upsample > 1 {
			// Zero-stuffed input: scale the bins below the input Nyquist by
			// the factor and clear the rest.
			for c := 0; c < ch; c++ {
				scaleUpsampled(out[c], e.upsample)
			}
		}
		return out
	}
	if cap(e.traceCoeffs) < ch {
		e.traceCoeffs = make([][]float32, ch)
	}
	traceCoeffs := e.traceCoeffs[:ch]
	computeSpectrum := func(transient bool) {
		allCoeffs := computeMDCTs(transient)
		// compute_band_energies / amp2Log2 / normalise_bands in float32.
		var amps [2][NumBands48000]float32
		bandAmplitudes(&amps, allCoeffs, lm)
		for c := 0; c < ch; c++ {
			coeffs := allCoeffs[c]
			traceCoeffs[c] = coeffs

			for i := 0; i < numBands; i++ {
				amp := amps[c][i]
				if e.lfe && i >= 2 && i < end {
					// LFE: every band above the second is kept 40 dB below
					// the first.
					a := min(amp, float32(float32(1e-4)*amps[c][0]))
					amp = max(a, float32(1e-15))
				}
				bandE[c*nbEBands+i] = float64(amp)
				logE[c*numBands+i] = float64(amp2Log2Band(amp, i))
				if start == 0 || (i >= start && i < end) || (ch == 2 && lm != 0 && i < 13) {
					lo, hi := M*int(EBands48000[i]), M*int(EBands48000[i+1])
					kernels.Scale(X[c*frameLen+lo:], coeffs[lo:hi], normaliseGain32(amp))
				}
			}
		}
	}

	// computeLogE2Long fills logE2 from a full-length (long-block) MDCT of the
	// analysis buffer plus the +corr short-vs-long amplitude-scale compensation.
	// CLTMDCTForward is a pure function of its input, so this never disturbs the
	// overlap state already advanced by computeSpectrum.
	computeLogE2Long := func(corr float64) {
		for c := 0; c < ch; c++ {
			e.mdctLong[0] = growFloat32(e.mdctLong[0], frameSize)
			longCoeffs := e.celtMode.CLTMDCTForwardInto(bufs[c], e.mdctLong[0])
			if CC == 2 && ch == 1 {
				e.mdctLong[1] = growFloat32(e.mdctLong[1], frameSize)
				other := e.celtMode.CLTMDCTForwardInto(bufs[1], e.mdctLong[1])
				averageInto(longCoeffs, other)
			}
			if e.upsample > 1 {
				scaleUpsampled(longCoeffs, e.upsample)
			}
			var amps [2][NumBands48000]float32
			bandAmplitudes(&amps, [][]float32{longCoeffs}, lm)
			for i := 0; i < numBands; i++ {
				logE2[c*numBands+i] = float64(amp2Log2Band(amps[0][i], i) + float32(corr))
			}
		}
	}

	computeSpectrum(isTransient)
	// logE2 (bandLogE2) feeds the dynalloc masking follower, which only runs
	// when effectiveBytes >= 30+5*lm && !e.lfe. On transient frames at
	// complexity>=8 (secondMdct) it comes from a long-block MDCT (superior
	// frequency resolution) while the actual per-band energy stays short-block;
	// otherwise logE2==logE.
	needDynalloc := effectiveBytes >= 30+5*lm && !e.lfe
	secondMdct := isTransient && e.complexity >= 8 && needDynalloc
	logE2Arg := logE
	if secondMdct {
		computeLogE2Long(float64(0.5 * float64(lm)))
		logE2Arg = logE2
	}

	// Surround masking between the channels of a multistream surround
	// encoder (the energy mask): the average masking and its slope over the
	// coded bands drive the VBR target and the allocation trim, and bands
	// much less masked than that get a dynalloc boost.
	var surroundDynalloc []float64
	var surroundTrim, surroundMasking float32
	if !hybrid && len(e.energyMask) > 0 && !e.lfe {
		surroundDynalloc, surroundTrim, surroundMasking = surroundMaskAnalysis(e.energyMask, ch, numBands, max(2, e.lastCodedBands))
	}

	// Temporal VBR (libopus spec_avg follower), from the unbiased band log
	// energies of the time-domain transient decision (not for LFE).
	var temporalVBR float32
	if !e.lfe {
		follow := float32(-10)
		var frameAvg, offset float32
		if isTransient {
			offset = float32(float32(0.5) * float32(lm))
		}
		for i := start; i < end; i++ {
			f := follow - 1
			if v := float32(logE[i]) - offset; v > f {
				f = v
			}
			if ch == 2 {
				if v := float32(logE[numBands+i]) - offset; v > f {
					f = v
				}
			}
			follow = f
			frameAvg += follow
		}
		frameAvg /= float32(end - start)
		temporalVBR = frameAvg - e.specAvg
		if temporalVBR > 3 {
			temporalVBR = 3
		}
		if temporalVBR < -1.5 {
			temporalVBR = -1.5
		}
		e.specAvg += float32(float32(0.02) * temporalVBR)
	}

	// --- patch_transient_decision (energy-rise fallback transient detector) ---
	// When the time-domain transientAnalysis did not flag the frame but the band
	// energies jumped over the previous frame (an onset the envelope analysis
	// missed), promote the frame to transient and re-run the MDCT with short blocks
	// to limit pre-echo. libopus runs this at complexity>=5 on non-LFE frames
	// whenever the transient flag still fits the budget (also on the first
	// frame, against the zero energy history) but never on hybrid frames;
	// silent frames returned above.
	if lm > 0 && enc.ECTell()+3 <= totalBits && !isTransient && e.complexity >= 5 && !e.lfe && start == 0 {
		threshold := 1.0 // libopus GCONST(1.f)
		if patchTransientDecision(logE, e.prevBandEnergies, numBands, start, end, ch, threshold) {
			isTransient = true
			tfEstimate = 0.2 // libopus QCONST16(.2f, 14)
			// The long-block logE just computed becomes the bandLogE2 estimate
			// (good frequency resolution); add the +LM/2 scale correction. Then
			// recompute the actual spectrum with short blocks.
			corr := float64(0.5 * float64(lm))
			for idx := range logE2 {
				logE2[idx] = logE[idx] + corr
			}
			logE2Arg = logE2
			computeSpectrum(true)
		}
	}

	// isTransient (logp 3, LM>0). The decision already drove the MDCT block
	// size; here it is just coded.
	if lm > 0 && enc.ECTell()+3 <= totalBits {
		enc.EncodeBitLogp(isTransient, 3)
	}

	// Dynamic allocation analysis (libopus dynalloc_analysis) reads the
	// unbiased band energies; the boost symbols are written later
	// (dynallocEncode), after spread, to keep the bitstream in decoder order.
	enableTFAnalysis := effectiveBytes >= 15*ch && !hybrid && e.complexity >= 2 && !e.lfe && toneishness < 0.98
	needSpread := !e.lfe && !hybrid && !isTransient && e.complexity >= 3 && nbAvailableBytes >= 10*ch
	needMaxDepth := vbrRate > 0 && !shared
	dyn := dynallocAnalysis32Fast(logE, logE2Arg, e.prevBandEnergies, numBands, start, end, ch, e.lsbDepth, lm,
		isTransient, vbrOn, constrainedVBR, effectiveBytes, e.lfe, surroundDynalloc, toneFreq, toneishness, &e.analysis, enableTFAnalysis, &e.dynalloc, needSpread, needMaxDepth)
	offsets, importance := dyn.offsets, dyn.importance

	// Time-frequency resolution. tf_analysis runs a Viterbi search over per-band
	// L1 sparsity to pick tfRes[]/tf_select; libopus disables it for hybrid, at
	// very low bitrate, below complexity 2 and on pure tones.
	tfRes := scratchInt(&e.frame.tfRes, numBands)
	tfSelect := 0
	if enableTFAnalysis {
		lambda := 20480/effectiveBytes + 2
		if lambda < 80 {
			lambda = 80
		}
		tfSelect = tfAnalysis(end, isTransient, tfRes, lambda, X, frameLen, lm, tfChan, tfEstimate, importance)
		for i := end; i < numBands; i++ {
			tfRes[i] = tfRes[end-1]
		}
	} else if hybrid && weakTransient {
		// For weak transients, we rely on the fact that improving time
		// resolution using TF on a long window is imperfect and will not
		// result in an energy collapse at low bitrate.
		for i := 0; i < end; i++ {
			tfRes[i] = 1
		}
	} else if hybrid && effectiveBytes < 15 && e.silkSignalType != 2 {
		// For low bitrate hybrid, we force temporal resolution to 5 ms
		// rather than 2.5 ms.
		if isTransient {
			tfSelect = 1
		}
	} else if isTransient {
		for i := 0; i < end; i++ {
			tfRes[i] = 1
		}
	}

	// When the energy is stable, slightly bias energy quantization towards
	// the previous error to make the gain more stable (a constant offset is
	// better than fluctuations). The trace keeps the unbiased amp2Log2 output.
	tracing := frameTracesEnabled()
	var traceBandLogE []float64
	if tracing {
		traceBandLogE = append(e.traceBandLogE[:0], logE...)
		e.traceBandLogE = traceBandLogE
	}
	for c := 0; c < ch; c++ {
		for i := start; i < end; i++ {
			idx := c*numBands + i
			logE[idx] = float64(biasedLogE(float32(logE[idx]), float32(e.prevBandEnergies[idx]), float32(e.energyError[idx])))
		}
	}

	// Coarse band energies (quant_coarse_energy): the intra decision, the
	// intra flag and the per-band Laplace residuals. oldBandE is updated in
	// place; coarseError feeds the fine quantiser and the next frame's bias.
	quantLogE := e.prevBandEnergies
	coarseError := scratchF64(&e.frame.coarseError, ch*numBands)
	intra := e.quantCoarseEnergy(enc, start, end, end, logE, quantLogE, totalBits, coarseError,
		ch, lm, nbAvailableBytes, e.complexity >= 4, numBands)
	etr(enc, "coarse")
	if tracing {
		// The trace reuses the previous frame's buffers: LastFrameTrace is
		// only valid until the next frame is coded.
		prev := e.lastTrace
		tr := FrameTrace{IsTransient: isTransient, TFEstimate: tfEstimate, TFChan: tfChan, Intra: intra, TellCoarse: enc.ECTell(),
			PFOn: pf.pfOn, PitchIndex: pf.pitchIndex, PFGain: float64(pf.gain), PitchChange: pitchChange, Analysis: e.analysis,
			PitchSearch: pf.searchIndex, PitchRaw: pf.rawIndex, PitchGain: float64(pf.rawGain), PitchBuf: pf.pitchBuf}
		tr.OldBandE = append(prev.OldBandE[:0], quantLogE...)
		tr.CoarseError = append(prev.CoarseError[:0], coarseError...)
		if isTransient {
			tr.ShortBlocks = M
		}
		tr.In = appendTraceRows(prev.In, bufs[:CC])
		tr.Freq = appendTraceRows(prev.Freq, traceCoeffs[:ch])
		tr.BandE = prev.BandE[:0]
		tr.BandLogE = prev.BandLogE[:0]
		for c := 0; c < ch; c++ {
			tr.BandE = append(tr.BandE, bandE[c*nbEBands:(c+1)*nbEBands]...)
			tr.BandLogE = append(tr.BandLogE, traceBandLogE[c*numBands:(c+1)*numBands]...)
		}
		tr.TFRes, tr.Offsets, tr.Pulses, tr.FineQuant, tr.FinePriority = prev.TFRes[:0], prev.Offsets[:0], prev.Pulses[:0], prev.FineQuant[:0], prev.FinePriority[:0]
		e.lastTrace = tr
	}

	tfEncode(enc, start, end, isTransient, tfRes, lm, tfSelect, totalBits)
	etr(enc, "tf_encode")
	if tracing {
		e.lastTrace.TFRes = append(e.lastTrace.TFRes[:0], tfRes...)
		e.lastTrace.TFSelect = tfSelect
		e.lastTrace.TellTF = enc.ECTell()
	}

	// Spread decision. Hybrid frames, short blocks, complexity < 3 and tiny
	// budgets use fixed choices; otherwise spreading_decision measures the
	// per-band tonality of the normalised spectrum (and updates the tapset).
	spread := e.lastSpread
	if enc.ECTell()+4 <= totalBits {
		switch {
		case e.lfe:
			e.tapsetDecision = 0
			spread = spreadNormal
		case hybrid:
			if e.complexity == 0 {
				spread = spreadNone
			} else if isTransient {
				spread = spreadNormal
			} else {
				spread = spreadAggressive
			}
		case isTransient || e.complexity < 3 || nbAvailableBytes < 10*ch:
			if e.complexity == 0 {
				spread = spreadNone
			} else {
				spread = spreadNormal
			}
		default:
			spread = spreadingDecision32(X, frameLen, end, ch, M, &e.tonalAverage, e.lastSpread,
				&e.hfAverage, &e.tapsetDecision, pf.pfOn && !isTransient, dyn.spreadWeight)
		}
		enc.EncodeIcdf(spread, spreadIcdf[:], 5)
	} else {
		spread = spreadNormal
	}
	e.lastSpread = spread
	etr(enc, "spread")

	// For LFE, everything interesting is in the first band.
	if e.lfe {
		offsets[0] = min(8, effectiveBytes/3)
	}
	// Dynamic allocation boosts (decided above; written here in decoder order).
	dynallocEncode(enc, offsets, numBands, start, end, lm, ch, totalBits)
	etr(enc, "dynalloc")

	// Stereo coding decisions (C==2 only), taken between the dynalloc
	// boosts and the allocation trim as in celt_encode_with_ec: dual stereo
	// from stereo_analysis, the intensity band from the equivalent rate with
	// hysteresis. Both are coded by computeAllocationEncode.
	encIntensity := end
	encDualStereo := false
	if ch == 2 {
		// Always use MS for 2.5 ms frames until we can do a better analysis.
		if lm != 0 {
			encDualStereo = stereoAnalysis(X, frameLen, lm)
		}
		e.intensity = hysteresisDecision(equivRate/1000, intensityThresholds[:],
			intensityHysteresis[:], len(intensityThresholds), e.intensity)
		if e.intensity < start {
			e.intensity = start
		}
		if e.intensity > end {
			e.intensity = end
		}
		encIntensity = e.intensity
	}

	// Allocation trim (spectral tilt + stereo correlation).
	allocTrim := 5
	{
		totalBoost := 0
		for i := start; i < end; i++ {
			totalBoost += offsets[i]
		}
		if enc.TellFrac()+(6<<3) <= totalBits<<3-totalBoost {
			if start > 0 || e.lfe {
				e.stereoSaving = 0
			} else {
				allocTrim = allocTrimAnalysis32(X, logE, numBands, end, lm, ch, frameLen, &e.analysis, &e.stereoSaving,
					float32(tfEstimate), encIntensity, float32(surroundTrim), equivRate)
			}
			enc.EncodeIcdf(allocTrim, TrimICDF[:], 7)
		}
	}
	etr(enc, "alloc_trim")
	if tracing {
		e.lastTrace.TellFracTrim = enc.TellFrac()
		e.lastTrace.Spread = spread
		e.lastTrace.Offsets = append(e.lastTrace.Offsets[:0], offsets...)
		e.lastTrace.AllocTrim = allocTrim
		for i := start; i < end; i++ {
			e.lastTrace.TotalBoost += offsets[i]
		}
	}

	// Variable bitrate (celt_encode_with_ec): the target for this frame from
	// compute_vbr, bounded below so the symbols already written and the
	// dynalloc boosts still fit, then the reservoir / drift bookkeeping and
	// the shrink of the range coder to the final size.
	if vbrRate > 0 && !shared {
		tell := enc.TellFrac()
		totalBoost := 0
		for i := start; i < end; i++ {
			totalBoost += offsets[i]
		}
		// The margin of 2 bytes ensures that none of the bust-prevention
		// logic in the decoder will have triggered so far.
		minAllowed := ((tell + totalBoost + (1 << 6) - 1) >> 6) + 2
		lmDiff := 3 - lm
		// Don't attempt to use more than 510 kb/s, even for frames smaller
		// than 20 ms.
		if capBytes := 1275 >> uint(3-lm); nbCompressedBytes > capBytes {
			nbCompressedBytes = capBytes
		}
		baseTarget := vbrRate - ((40*ch + 20) << 3)
		if constrainedVBR {
			baseTarget += e.vbrOffset >> uint(lmDiff)
		}
		target := computeVBR(baseTarget, lm, equivRate, e.lastCodedBands, ch, e.intensity, constrainedVBR,
			e.stereoSaving, dyn.totBoost, float32(tfEstimate), dyn.maxDepth, temporalVBR, &e.analysis, pitchChange,
			e.lfe, len(e.energyMask) > 0, surroundMasking)
		if tracing {
			e.lastTrace.VBRTarget, e.lastTrace.VBRBaseTarget, e.lastTrace.LastCodedBandsIn = target, baseTarget, e.lastCodedBands
			e.lastTrace.StereoSaving, e.lastTrace.TotBoost, e.lastTrace.MaxDepth, e.lastTrace.EquivRate = e.stereoSaving, dyn.totBoost, dyn.maxDepth, equivRate
		}
		// The current offset is removed from the target and the space used
		// so far is added.
		target += tell
		nbAvailableBytes = (target + (1 << 5)) >> 6
		if nbAvailableBytes < minAllowed {
			nbAvailableBytes = minAllowed
		}
		if nbAvailableBytes > nbCompressedBytes {
			nbAvailableBytes = nbCompressedBytes
		}
		// By how much did we "miss" the target on that frame.
		delta := target - vbrRate
		target = nbAvailableBytes << 6
		// If the frame is silent we don't adjust our drift, otherwise the
		// encoder will shoot to very high rates after hitting a span of
		// silence, but we do allow the bitres to refill.
		if silence {
			nbAvailableBytes = 2
			target = 2 * 8 << 3
			delta = 0
		}
		var alpha float32
		if e.vbrCount < 970 {
			e.vbrCount++
			alpha = float32(1) / float32(e.vbrCount+20)
		} else {
			alpha = 0.001
		}
		// How many bits have we used in excess of what we're allowed.
		if constrainedVBR {
			e.vbrReservoir += target - vbrRate
		}
		// Compute the offset we need to apply in order to reach the target.
		if constrainedVBR {
			e.vbrDrift += int(alpha * float32((delta<<uint(lmDiff))-e.vbrOffset-e.vbrDrift))
			e.vbrOffset = -e.vbrDrift
		}
		if constrainedVBR && e.vbrReservoir < 0 {
			// We're under the min value -- increase rate, unless we're just
			// coding silence.
			adjust := (-e.vbrReservoir) / (8 << 3)
			if !silence {
				nbAvailableBytes += adjust
			}
			e.vbrReservoir = 0
		}
		if nbAvailableBytes < nbCompressedBytes {
			nbCompressedBytes = nbAvailableBytes
		}
		// This moves the raw bits to take into account the new compressed size.
		enc.Shrink(nbCompressedBytes)
		totalBits = nbCompressedBytes * 8
		targetBytes = nbCompressedBytes
	}

	// Hybrid VBR (celt_encode_with_ec with start > 0): the CELT share of the
	// packet rate is the base target, tonal SILK frames get more and noisy
	// ones fewer bits, transients are boosted, and the size is floored so the
	// SILK bits plus the redundancy signalling still fit. The hybrid CELT has
	// no VBR constraint, so there is no reservoir.
	if vbrRate > 0 && shared {
		tell := enc.TellFrac()
		totalBoost := 0
		for i := start; i < end; i++ {
			totalBoost += offsets[i]
		}
		minAllowed := ((tell + totalBoost + (1 << 6) - 1) >> 6) + 2
		// Take into account the 37 bits we need to have left in the packet to
		// signal a redundant frame in hybrid mode.
		if hybridMin := (tell0Frac + (37 << 3) + totalBoost + (1 << 6) - 1) >> 6; hybridMin > minAllowed {
			minAllowed = hybridMin
		}
		if capBytes := 1275 >> uint(3-lm); nbCompressedBytes > capBytes {
			nbCompressedBytes = capBytes
		}
		baseTarget := vbrRate - ((9*ch + 4) << 3)
		if baseTarget < 0 {
			baseTarget = 0
		}
		target := baseTarget
		// Tonal frames (offset<100) need more bits than noisy (offset>100) ones.
		if e.silkOffset < 100 {
			target += 12 << 3 >> uint(3-lm)
		}
		if e.silkOffset > 100 {
			target -= 18 << 3 >> uint(3-lm)
		}
		// Boosting bitrate on transients and vowels with significant temporal
		// spikes.
		target += int(float32(float32(tfEstimate)-float32(0.25)) * float32(50<<3))
		// If we have a strong transient, let's make sure it has enough bits to
		// code the first two bands, so that it can use folding rather than noise.
		if tfEstimate > 0.7 && target < 50<<3 {
			target = 50 << 3
		}
		target += tell
		nbAvailableBytes = (target + (1 << 5)) >> 6
		if nbAvailableBytes < minAllowed {
			nbAvailableBytes = minAllowed
		}
		if nbAvailableBytes > nbCompressedBytes {
			nbAvailableBytes = nbCompressedBytes
		}
		if e.vbrCount < 970 {
			e.vbrCount++
		}
		if nbAvailableBytes < nbCompressedBytes {
			nbCompressedBytes = nbAvailableBytes
		}
		enc.Shrink(nbCompressedBytes)
		totalBits = nbCompressedBytes * 8
		targetBytes = nbCompressedBytes
	}

	// === Bit allocation, fine energy, PVQ, anti-collapse, final fine ===
	bitsQ3 := totalBits<<3 - enc.TellFrac() - 1
	antiCollapseRsv := 0
	if isTransient && lm >= 2 && bitsQ3 >= (lm+2)<<3 {
		antiCollapseRsv = 1 << 3
	}
	bitsQ3 -= antiCollapseRsv
	if bitsQ3 < 0 {
		bitsQ3 = 0
	}

	pulses, eBits, finePriority, balance, intensity, codedBands, dualStereo :=
		computeAllocationEncodeScratch(enc, encIntensity, encDualStereo,
			numBands, start, end, lm, ch, allocTrim, bitsQ3, offsets, e.lastCodedBands, e.signalBandwidth(end, equivRate), &e.alloc)
	// clt_compute_allocation writes the coded intensity back through
	// &st->intensity: min(intensity, codedBands), or 0 when no bits are
	// reserved for it. The next frame's hysteresis starts from that value.
	e.intensity = intensity
	// st->lastCodedBands moves by at most one band per frame.
	if e.lastCodedBands != 0 {
		v := codedBands
		if v < e.lastCodedBands-1 {
			v = e.lastCodedBands - 1
		}
		if v > e.lastCodedBands+1 {
			v = e.lastCodedBands + 1
		}
		e.lastCodedBands = v
	} else {
		e.lastCodedBands = codedBands
	}
	if tracing {
		e.lastTrace.Bits = bitsQ3
		e.lastTrace.VBRReservoir, e.lastTrace.VBRDrift, e.lastTrace.VBROffset = e.vbrReservoir, e.vbrDrift, e.vbrOffset
		e.lastTrace.TemporalVBR = temporalVBR
		e.lastTrace.AntiCollapseRsv = antiCollapseRsv
		e.lastTrace.CodedBands = codedBands
		e.lastTrace.Intensity = intensity
		e.lastTrace.DualStereo = dualStereo
		e.lastTrace.Balance = balance
		e.lastTrace.Pulses = append(e.lastTrace.Pulses[:0], pulses...)
		e.lastTrace.FineQuant = append(e.lastTrace.FineQuant[:0], eBits...)
		e.lastTrace.FinePriority = append(e.lastTrace.FinePriority[:0], finePriority...)
	}

	if encDebug && e.frameCount == 10 {
		fmt.Fprintf(os.Stderr, "[ENC] bitsQ3=%d codedBands=%d\n", bitsQ3, codedBands)
		for i := start; i < end; i++ {
			N := M * int(EBands48000[i+1]-EBands48000[i])
			q := celtBits2PulsesQ3(i, lm, pulses[i])
			fmt.Fprintf(os.Stderr, "[ENC] band %d N=%d bandE=%.4f pulsesQ3=%d K=%d eBits=%d\n",
				i, N, bandE[i], pulses[i], getPulses(q), eBits[i])
		}
	}

	// Fine energy (quant_fine_energy) — raw bits, forward band order, on the
	// coarse residual; oldBandE follows the decoder's reconstruction.
	quantFineEnergy(enc, start, end, quantLogE, coarseError, eBits, ch, numBands, totalBits)
	if tracing {
		e.lastTrace.TellFine = enc.ECTell()
	}

	// PVQ for all bands.
	var Y []float32
	if ch == 2 {
		Y = X[frameLen:]
	}
	if cap(e.frame.collapse) < numBands*ch {
		e.frame.collapse = make([]byte, numBands*ch)
	}
	collapse := e.frame.collapse[:numBands*ch]
	for i := range collapse {
		collapse[i] = 0
	}
	totalBitsQ3 := totalBits<<3 - antiCollapseRsv
	var bandTells *[]int
	if tracing {
		e.bandTellScratch = e.bandTellScratch[:0]
		bandTells = &e.bandTellScratch
	}
	e.foldSeed = quantAllBandsEncodeTrace(enc, bandE, start, end, X[:frameLen], Y, collapse,
		pulses, isTransient, spread, dualStereo, intensity, tfRes,
		totalBitsQ3, balance, lm, codedBands, e.foldSeed, e.disableInv, e.complexity, bandTells, &e.qab)

	// Anti-collapse bit (raw, reserved only on transients with LM>=2). libopus
	// enables anti-collapse while the run of consecutive transients is short
	// (consec_transient < 2); the decoder applies it using the PVQ collapse masks.
	// consecTransient is read here (pre-update) and advanced at end of frame.
	if antiCollapseRsv > 0 {
		antiCollapseOn := uint32(0)
		if e.consecTransient < 2 {
			antiCollapseOn = 1
		}
		enc.EncodeBits(antiCollapseOn, 1)
	}

	// Final fine energy (quant_energy_finalise) — one extra bit per
	// (band,channel) by priority, then remember the clamped residual.
	quantEnergyFinalise(enc, start, end, quantLogE, coarseError, eBits, finePriority, totalBits-enc.ECTell(), ch, numBands)
	for i := range e.energyError {
		e.energyError[i] = 0
	}
	for c := 0; c < ch; c++ {
		for i := start; i < end; i++ {
			idx := c*numBands + i
			v := coarseError[idx]
			if v > 0.5 {
				v = 0.5
			} else if v < -0.5 {
				v = -0.5
			}
			e.energyError[idx] = v
		}
	}
	if tracing {
		e.lastTrace.BandTellFrac = e.bandTellScratch
		e.lastTrace.TellFinal = enc.ECTell()
		e.lastTrace.PacketBytes = targetBytes
	}
	// st->rng = enc->rng: the next frame folds from the final range value,
	// not from the LCG state quant_all_bands left behind.
	e.foldSeed = enc.GetRng()
	e.prefilterPeriod = pf.pitchIndex
	e.prefilterGain = pf.gain
	e.prefilterTapset = pf.tapset

	e.finalRange = enc.GetRng()

	if silence {
		for i := 0; i < ch*numBands; i++ {
			e.prevBandEnergies[i] = -28
		}
	}
	if CC == 2 && ch == 1 {
		copy(e.prevBandEnergies[numBands:2*numBands], e.prevBandEnergies[:numBands])
	}
	// In case start or end were to change (libopus zeroes the bands outside
	// the coded range).
	for c := 0; c < CC; c++ {
		for i := 0; i < start; i++ {
			e.prevBandEnergies[c*numBands+i] = 0
		}
		for i := end; i < numBands; i++ {
			e.prevBandEnergies[c*numBands+i] = 0
		}
	}
	e.frameCount++
	// Advance the consecutive-transient run (libopus updates consec_transient at
	// end of frame; the anti-collapse decision above used the pre-update value).
	if isTransient || transientGotDisabled {
		e.consecTransient++
	} else {
		e.consecTransient = 0
	}

	etr(enc, "final")
	if shared {
		return targetBytes, nil, nil
	}
	enc.Flush()

	// BytesInto returns max(capacity, range_front+raw_tail) bytes when there
	// are raw bits, so a genuine over-budget frame is reflected in len(out); the
	// merge byte is shared between the range front and the raw tail, so the
	// physical size is NOT (ec_tell+7)/8 (that would double-count the shared
	// byte). Just pad up to the committed target — for VBR this is the shrunk
	// size, for CBR the full budget.
	out := enc.BytesInto(e.packet)
	for len(out) < targetBytes {
		out = append(out, 0)
	}
	e.packet = out
	return targetBytes, out, nil
}

// Reset resets the encoder state.
func (e *Encoder) Reset() {
	// OPUS_RESET_STATE clears energy_mask too (it lies in the reset region):
	// the multistream encoder sets it again before the next packet.
	e.energyMask = e.energyMask[:0]
	for c := range e.overlap {
		for i := range e.overlap[c] {
			e.overlap[c][i] = 0
		}
		e.preemphMem[c] = 0
	}
	for i := range e.prevBandEnergies {
		e.prevBandEnergies[i] = 0
		e.energyError[i] = 0
	}
	e.delayedIntra = 1
	e.foldSeed = 0
	e.frameCount = 0
	e.tonalAverage = 256
	e.lastSpread = spreadNormal
	e.hfAverage = 0
	e.tapsetDecision = 0
	for c := range e.prefilterMem {
		for i := range e.prefilterMem[c] {
			e.prefilterMem[c][i] = 0
		}
	}
	e.prefilterPeriod = 0
	e.prefilterGain = 0
	e.prefilterTapset = 0
	e.overlapMax = 0
	e.consecTransient = 0
	e.intensity = 0
	e.lastCodedBands = 0
	e.vbrReservoir = 0
	e.vbrDrift = 0
	e.vbrOffset = 0
	e.vbrCount = 0
	e.specAvg = 0
	e.stereoSaving = 0
	// OPUS_RESET_STATE clears everything from st->rng on, including the
	// analysis and SILK info set for the current frame.
	e.finalRange = 0
	e.analysis = AnalysisInfo{}
	e.silkSignalType = 0
	e.silkOffset = 0
}

// SetPhaseInversionDisabled controls intensity-stereo phase inversion.
func (e *Encoder) SetPhaseInversionDisabled(disabled bool) {
	e.disableInv = disabled
}

// PhaseInversionDisabled reports the intensity-stereo phase inversion setting.
func (e *Encoder) PhaseInversionDisabled() bool {
	return e.disableInv
}

// CopyStateFrom copies the inter-frame prediction state from src into e, the
// encoder-side mirror of the decoder's CopyStateFrom. libopus carries its single
// celt_enc across mode transitions; this codebase uses a dedicated 5 ms encoder
// for the redundant frame, so the state must be threaded explicitly:
//
//   - CELT->SILK leading redundancy: the redundant frame continues from the
//     previous CELT-only state (seed = celtEncoder) so it matches the decoder,
//     which decodes it with its previous CELT state.
//   - SILK->CELT trailing redundancy: the next CELT-only packet continues from
//     the trailing redundant frame's state (seed = redundancyCelt), matching the
//     decoder's celtDec.CopyStateFrom(redDec).
//
// Only streaming/prediction state is copied; the configuration (mode, bitrate,
// complexity, rate mode, end band) is left intact. The copy is channel/band
// clamped so a 5 ms encoder and a longer-frame encoder (identical 48 kHz overlap
// and band count) interoperate.
func (e *Encoder) CopyStateFrom(src *Encoder) {
	if src == nil || src == e {
		return
	}

	for c := range e.overlap {
		sc := c
		if sc >= len(src.overlap) {
			sc = len(src.overlap) - 1
		}
		if sc >= 0 {
			copy(e.overlap[c], src.overlap[sc])
		}
	}

	dstBands := e.mode.Bands.NumBands
	srcBands := src.mode.Bands.NumBands
	dstHistCh := 0
	if dstBands > 0 {
		dstHistCh = len(e.prevBandEnergies) / dstBands
	}
	srcHistCh := 0
	if srcBands > 0 {
		srcHistCh = len(src.prevBandEnergies) / srcBands
	}
	for c := 0; c < dstHistCh; c++ {
		sc := c
		if sc >= srcHistCh {
			sc = srcHistCh - 1
		}
		for i := 0; i < dstBands; i++ {
			di := c*dstBands + i
			if i >= srcBands || sc < 0 {
				e.prevBandEnergies[di] = 0
				e.energyError[di] = 0
				continue
			}
			e.prevBandEnergies[di] = src.prevBandEnergies[sc*srcBands+i]
			e.energyError[di] = src.energyError[sc*srcBands+i]
		}
	}
	e.delayedIntra = src.delayedIntra

	for c := range e.preemphMem {
		sc := c
		if sc >= len(src.preemphMem) {
			sc = len(src.preemphMem) - 1
		}
		if sc >= 0 {
			e.preemphMem[c] = src.preemphMem[sc]
		}
	}

	e.foldSeed = src.foldSeed
	e.finalRange = src.finalRange
	e.frameCount = src.frameCount
	e.tonalAverage = src.tonalAverage
	e.lastSpread = src.lastSpread
	e.hfAverage = src.hfAverage
	e.tapsetDecision = src.tapsetDecision
	for c := range e.prefilterMem {
		sc := c
		if sc >= len(src.prefilterMem) {
			sc = len(src.prefilterMem) - 1
		}
		if sc >= 0 {
			copy(e.prefilterMem[c], src.prefilterMem[sc])
		}
	}
	e.prefilterPeriod = src.prefilterPeriod
	e.prefilterGain = src.prefilterGain
	e.prefilterTapset = src.prefilterTapset
	e.overlapMax = src.overlapMax
	e.specAvg = src.specAvg
	e.stereoSaving = src.stereoSaving
	e.vbrReservoir = src.vbrReservoir
	e.vbrDrift = src.vbrDrift
	e.vbrOffset = src.vbrOffset
	e.vbrCount = src.vbrCount
	e.consecTransient = src.consecTransient
	e.intensity = src.intensity
	e.lastCodedBands = src.lastCodedBands
	// The Opus layer switches between frame-size encoders as one logical
	// libopus celt_enc, so the per-frame settings travel with the state.
	e.analysis = src.analysis
	e.silkSignalType = src.silkSignalType
	e.silkOffset = src.silkOffset
	e.lsbDepth = src.lsbDepth
	e.streamChannels = src.streamChannels
	e.forceIntra = src.forceIntra
	e.disablePF = src.disablePF
	e.lossRate = src.lossRate
}

// SetBitrate sets the target bitrate.
func (e *Encoder) SetBitrate(bitrate int) {
	if bitrate > 0 {
		// OPUS_SET_BITRATE on the CELT encoder caps the rate at 750 kb/s
		// per channel.
		e.bitrate = min(bitrate, 750000*e.mode.Channels)
	}
}

// SetBitrateMax is OPUS_SET_BITRATE(OPUS_BITRATE_MAX): no bitrate bound on
// the equivalent rate, the byte budget alone sizes the frame.
func (e *Encoder) SetBitrateMax() { e.bitrate = 0 }

// Bitrate returns the target bitrate (0 = OPUS_BITRATE_MAX).
func (e *Encoder) Bitrate() int { return e.bitrate }

// FrameSize returns the encoder's frame size in samples.
func (e *Encoder) FrameSize() int { return e.mode.FrameSize }

// CopyConfigFrom copies the settings (bitrate, rate mode, complexity, band
// limit, signal type, DTX, phase inversion) from src, so that an encoder of
// another frame size can stand in for src as libopus's single celt_enc.
func (e *Encoder) CopyConfigFrom(src *Encoder) {
	if src == nil || src == e {
		return
	}
	e.bitrate = src.bitrate
	e.rateMode = src.rateMode
	e.complexity = src.complexity
	e.endBand = src.endBand
	e.signalType = src.signalType
	e.dtx = src.dtx
	e.disableInv = src.disableInv
	e.upsample = src.upsample
	e.lossRate = src.lossRate
	e.energyMask = append(e.energyMask[:0], src.energyMask...)
}

// SetComplexity sets the encoding complexity.
// SetLSBDepth is OPUS_SET_LSB_DEPTH: the input precision the dynalloc
// noise floor and the silence test assume (16 for int16 input, 24 for
// float input).
func (e *Encoder) SetLSBDepth(depth int) { e.lsbDepth = depth }

func (e *Encoder) SetComplexity(complexity int) {
	if complexity >= 0 && complexity <= 10 {
		e.complexity = complexity
	}
}

// SetRateMode sets the rate control mode.
func (e *Encoder) SetRateMode(mode RateMode) {
	e.rateMode = mode
}

// SetSignalType sets the content hint used by application-driven heuristics (the
// patch-transient sensitivity). It does not change the bitstream layout, so any
// value round-trips; it only shapes encoder decisions.
func (e *Encoder) SetSignalType(t SignalType) {
	e.signalType = t
}

// SignalTypeHint reports the current content hint.
func (e *Encoder) SignalTypeHint() SignalType { return e.signalType }

// SetEndBand sets the number of coded bands (the CELT "end" band), limiting the
// coded bandwidth. Pass 0 (or a value >= the full band count) for full band. The
// value must match the band count the decoder derives from the packet's TOC
// config bandwidth (NB=13, WB=17, SWB=19, FB=21).
func (e *Encoder) SetEndBand(n int) {
	if n < 0 {
		n = 0
	}
	e.endBand = n
}

// SetDTX enables or disables discontinuous transmission. When enabled, silent
// frames are emitted as minimal packets even in CBR mode (otherwise CBR pads
// silent frames to the target size to preserve the fixed-rate contract).
func (e *Encoder) SetDTX(enabled bool) { e.dtx = enabled }

// DTX reports whether discontinuous transmission is enabled.
func (e *Encoder) DTX() bool { return e.dtx }

// RateMode returns the current rate control mode.
func (e *Encoder) GetRateMode() RateMode { return e.rateMode }

// SetAnalysis is CELT_SET_ANALYSIS: the tonality analysis result the Opus
// encoder computed for this frame (Valid false when the analysis is off).
func (e *Encoder) SetAnalysis(info AnalysisInfo) { e.analysis = info }

// signalBandwidth is the last band the allocation may keep: end-1 without
// the analysis, otherwise the detected bandwidth floored by the bitrate.
func (e *Encoder) signalBandwidth(end, equivRate int) int {
	if e.lfe {
		return 1
	}
	if !e.analysis.Valid {
		return end - 1
	}
	// C is st->stream_channels: a stereo input coded as a mono stream uses
	// the mono thresholds.
	C := e.streamChannels
	if C < 1 {
		C = e.mode.Channels
	}
	var minBandwidth int
	switch {
	case equivRate < 32000*C:
		minBandwidth = 13
	case equivRate < 48000*C:
		minBandwidth = 16
	case equivRate < 60000*C:
		minBandwidth = 18
	case equivRate < 80000*C:
		minBandwidth = 19
	default:
		minBandwidth = 20
	}
	if e.analysis.Bandwidth > minBandwidth {
		return e.analysis.Bandwidth
	}
	return minBandwidth
}

// SetSILKInfo is CELT_SET_SILK_INFO: the SILK signal type and quantisation
// offset of the hybrid packet's SILK part.
// SetUpsample sets st->upsample, the zero-stuffing factor of an input below
// 48 kHz (resampling_factor(Fs): 1 for 48 kHz, 2 for 24, 3 for 16, 4 for
// 12, 6 for 8 kHz).
func (e *Encoder) SetUpsample(n int) {
	if n < 1 {
		n = 1
	}
	e.upsample = n
}

// SetStreamChannels is CELT_SET_CHANNELS: the number of coded channels
// (st->stream_channels). A stereo input coded as a mono stream (1) has
// the two channels' MDCTs averaged before the band analysis.
func (e *Encoder) SetStreamChannels(n int) {
	if n < 1 || n > e.mode.Channels {
		n = e.mode.Channels
	}
	e.streamChannels = n
}

func (e *Encoder) SetSILKInfo(signalType, offset int) {
	e.silkSignalType = signalType
	e.silkOffset = offset
}
