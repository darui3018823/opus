package silk

import "github.com/darui3018823/opus/internal/kernels"

// SILK encoder front end (silk/enc_API.c, silk/resampler.c,
// silk/float/encode_frame_FLP.c): libopus converts the Opus-layer float input
// to int16 (RES2INT16 = FLOAT2INT16), runs it through silk_resampler — whose
// encoder direction delays the signal by delay_matrix_enc[in][out] input
// samples even when the rates are equal and it only copies — into inputBuf,
// and codes the frame from inputBuf + 1, one sample behind the resampled
// input (inputBuf[0..1] hold the stereo-prediction history sMid). The coded
// x_frame is that int16 frame as float, with eight ±1e-6 anti-denormal
// offsets.
//
// The Go encoder keeps its [-1,1] float64 convention, but every sample it
// stores is an int16 (or int16 ± 1e-6f) divided by 32768, so the ×32768
// conversions downstream recover the libopus float32 values exactly.

// silkEncResamplerDelay returns delay_matrix_enc[fs][fs] (samples): the
// input delay of the equal-rate encoder-direction resampler.
func silkEncResamplerDelay(fsKHz int) int {
	switch fsKHz {
	case 8:
		return 6
	case 12:
		return 7
	case 16:
		return 10
	}
	return 0
}

// SetAPISampleRate tells the encoder the Opus-layer input rate. When it
// equals the SILK rate the libopus resampler is a pure delay that the front
// end reproduces; otherwise the Opus layer resamples with its own filter and
// only the one-sample inputBuf offset is applied (the libopus down-sampling
// FIR path is not ported yet).
func (e *Encoder) SetAPISampleRate(hz int) {
	e.apiSampleRate = hz
	if e.side != nil {
		e.side.SetAPISampleRate(hz)
	}
}

// frontEndDelay returns the number of samples the front end delays the
// input by before the coded frame: the resampler delay plus, for mono, the
// inputBuf + 1 offset (stereo applies that offset inside lrToMS).
func (e *Encoder) frontEndDelay(mono bool) int {
	d := 0
	if e.apiSampleRate == 0 || e.apiSampleRate == e.sampleRate {
		d = silkEncResamplerDelay(e.sampleRate / 1000)
	}
	if mono {
		d++
	}
	return d
}

// Float2Int16Sample is FLOAT2INT16 (RES2INT16 in the float build): scale by
// 32768 in float32, saturate, and round to nearest even like lrintf.
func Float2Int16Sample(v float64) int16 {
	x := float64(float32(v) * 32768)
	if x > 32767 {
		x = 32767
	} else if x < -32768 {
		x = -32768
	}
	return int16(silkFloat2Int(x))
}

// pcmBlock is the block size of the conversions below, whose intermediate
// samples stay on the stack.
const pcmBlock = 256

// Float2Int16s sets dst[i] = Float2Int16Sample(src[i]) for i < len(src). src
// must not hold NaN.
func Float2Int16s(dst []int16, src []float64) {
	var f [pcmBlock]float32
	for len(src) > 0 {
		n := min(len(src), pcmBlock)
		kernels.Float64sToFloat32s(f[:n], src[:n])
		kernels.Float32ToInt16(dst[:n], f[:n])
		dst, src = dst[n:], src[n:]
	}
}

// int16GridInto sets dst[i] = Float2Int16Sample(src[i])/32768 for
// i < len(src).
func int16GridInto(dst, src []float64) {
	var f [pcmBlock]float32
	var q [pcmBlock]int16
	for len(src) > 0 {
		n := min(len(src), pcmBlock)
		kernels.Float64sToFloat32s(f[:n], src[:n])
		kernels.Float32ToInt16(q[:n], f[:n])
		kernels.Int16ToFloat32(f[:n], q[:n])
		kernels.Float32sToFloat64s(dst[:n], f[:n])
		dst, src = dst[n:], src[n:]
	}
}

// frontEndFrameInt16 delays an already int16-quantised frame through the
// front-end delay line, returning the frame the VAD sees and the coder pushes
// into x_buf. When the delay is zero it returns input directly.
func (e *Encoder) frontEndFrameInt16(input []int16, mono bool) []int16 {
	n := len(input)
	d := e.frontEndDelay(mono)
	if d == 0 {
		return input
	}
	if len(e.encInputDelay) != d {
		e.encInputDelay = make([]int16, d)
	}
	if d >= n {
		joined := append(append([]int16(nil), e.encInputDelay...), input...)
		copy(e.encInputDelay, joined[n:])
		return joined[:n]
	}
	out := growInt16Slice(e.frontEndOut16, n)
	e.frontEndOut16 = out
	if mono && e.firstSideAvgActive && d > 1 {
		// Equal-rate mid resampler (delay d-1) averaged with an old-rate side
		// resampler output before applying the inputBuf + 1 (sMid[1]) offset.
		e.firstSideAvgActive = false
		resD := d - 1
		midDelay := e.encInputDelay[1:]
		out[0] = e.encInputDelay[0]
		var lastAvg int16
		for i := 0; i < n; i++ {
			var midV, sideV int32
			if i < resD {
				midV = int32(midDelay[i])
			} else {
				midV = int32(input[i-resD])
			}
			if i < len(e.firstSideOut) {
				sideV = int32(e.firstSideOut[i])
			} else if 2+i < len(e.firstSideStaleBuf) {
				sideV = int32(e.firstSideStaleBuf[2+i])
			}
			avg := int16((midV + sideV) >> 1)
			if i+1 < n {
				out[i+1] = avg
			} else {
				lastAvg = avg
			}
		}
		e.encInputDelay[0] = lastAvg
		copy(e.encInputDelay[1:], input[n-resD:])
		e.firstSideOut = nil
		e.firstSideStaleBuf = nil
		return out
	}
	copy(out, e.encInputDelay)
	copy(out[d:], input[:n-d])
	copy(e.encInputDelay, input[n-d:])
	return out
}

// frontEndFrame quantises one input frame to the int16 grid and delays it
// through the front-end delay line, returning the frame the VAD sees and the
// coder pushes into x_buf. Values stay in [-1,1] (int16 / 32768).
func (e *Encoder) frontEndFrame(input []float64, mono bool) []float64 {
	n := len(input)
	q16 := growInt16Slice(e.frontEndScratch16, n)
	e.frontEndScratch16 = q16
	Float2Int16s(q16, input)
	delayed := e.frontEndFrameInt16(q16, mono)
	if cap(e.frontEndOut) < n {
		e.frontEndOut = make([]float64, n)
	}
	out := e.frontEndOut[:n]
	int16FrameToFloatInto(out, delayed)
	return out
}

// SideDelayLine returns the side channel's equal-rate encoder-resampler delay
// line in int16 samples (length silkEncResamplerDelay(fs_kHz)). Used when a
// stereo -> mono rate switch leaves the side resampler at the API rate.
func (e *Encoder) SideDelayLine() []int16 {
	if e.side == nil {
		return nil
	}
	d := silkEncResamplerDelay(e.sampleRate / 1000)
	if d <= 0 {
		return nil
	}
	out := make([]int16, d)
	copy(out, e.side.encInputDelay)
	return out
}

// SetFirstFrameSideAverage installs the old-rate side resampler output for the
// first mono frame after a stereo -> mono switch into an equal-rate SILK mode.
func (e *Encoder) SetFirstFrameSideAverage(out1, staleSideBuf []int16) {
	e.firstSideAvgActive = true
	e.firstSideOut = out1
	e.firstSideStaleBuf = staleSideBuf
}

// SetStreamChannels sets nChannelsInternal for a stereo encoder (1 or 2).
// With 1 the caller hands EncodeMulti the L/R downmix (silk_Encode's
// RES2INT16(L + R) halved with rounding) as a mono frame per SILK frame and
// the packet is a mono SILK stream. toMono marks the last stereo frame before
// a stereo->mono transition (silk_stereo_LR_to_MS collapses the width and
// predictors). Mono encoders ignore both.
func (e *Encoder) SetStreamChannels(n int, toMono bool) {
	if e.channels != 2 {
		return
	}
	if n < 1 || n > 2 {
		n = 2
	}
	e.streamChannels = n
	e.toMono = toMono
}

// StreamChannels returns nChannelsInternal (1 or 2).
func (e *Encoder) StreamChannels() int {
	if e.channels != 2 || e.streamChannels == 0 {
		return e.channels
	}
	return e.streamChannels
}

// DownmixToMono is silk_Encode's nChannelsAPI == 2 / nChannelsInternal == 1
// input combination: L + R summed in float, converted with RES2INT16 and
// halved with rounding, returned in the [-1,1] int16 grid.
func DownmixToMono(lr []float64) []float64 {
	return DownmixToMonoInto(nil, lr)
}

// DownmixToMonoInto is DownmixToMono writing into dst (grown as needed).
func DownmixToMonoInto(dst, lr []float64) []float64 {
	n := len(lr) / 2
	mono := dst[:0]
	if cap(mono) < n {
		mono = make([]float64, n)
	}
	mono = mono[:n]
	for i := 0; i < n; i++ {
		sum := Float2Int16Sample(float64(float32(lr[2*i]) + float32(lr[2*i+1])))
		mono[i] = float64(silkRShiftRound(int64(sum), 1)) / 32768
	}
	return mono
}

// DownmixToMonoInt16Into is DownmixToMono writing int16 samples directly into dst.
func DownmixToMonoInt16Into(dst []int16, lr []float64) []int16 {
	n := len(lr) / 2
	dst = growInt16Slice(dst, n)
	for i := 0; i < n; i++ {
		sum := Float2Int16Sample(float64(float32(lr[2*i]) + float32(lr[2*i+1])))
		dst[i] = int16(silkRShiftRound(int64(sum), 1))
	}
	return dst
}

// enterMonoStream continues a stereo encoder as a mono stream: silk_Encode
// runs the mono channel's resampler on the downmix and, for the first mono
// frame, averages it with the side channel's resampler output
// (silk_RSHIFT(a + b, 1)); at the SILK rate both resamplers are pure delay
// lines, so their pending samples are averaged. inputBuf + 1 keeps the
// buffered sMid[1] sample in front of the frame.
func (e *Encoder) enterMonoStream() {
	if e.side == nil {
		return
	}
	if e.firstSideAvgActive {
		e.clearTransitionLBRR()
		return
	}
	d := e.frontEndDelay(false)
	line := make([]int16, d+1)
	line[0] = e.stereoState.sMid[1]
	for i := 0; i < d; i++ {
		var a, b int32
		if i < len(e.encInputDelay) {
			a = int32(e.encInputDelay[i])
		}
		if i < len(e.side.encInputDelay) {
			b = int32(e.side.encInputDelay[i])
		}
		line[i+1] = int16((a + b) >> 1)
	}
	e.encInputDelay = line
	e.clearTransitionLBRR()
}

// clearTransitionLBRR is silk_Encode's `transition` rule: a change of the
// internal channel count clears both channels' pending LBRR flags, so the
// transition packet carries no redundancy.
func (e *Encoder) clearTransitionLBRR() {
	e.pendingLBRR = nil
	e.pendingLBRRFrames = 0
	e.pendingLBRRStereoPred = nil
	e.pendingLBRRStereoMidOnly = nil
	if e.side != nil {
		e.side.pendingLBRR = nil
		e.side.pendingLBRRFrames = 0
	}
}

// trackMonoStreamHistory keeps stereo_enc_state.sMid in step while a stereo
// encoder codes a mono stream (silk_Encode buffers the two samples following
// the coded frame), so a later stereo frame starts from the right history.
func (e *Encoder) trackMonoStreamHistory(frame []float64) {
	if len(frame) == 0 || len(e.encInputDelay) == 0 {
		return
	}
	e.stereoState.sMid[0] = Float2Int16Sample(frame[len(frame)-1])
	e.stereoState.sMid[1] = e.encInputDelay[0]
}

func (e *Encoder) trackMonoStreamHistoryInt16(frame []int16) {
	if len(frame) == 0 || len(e.encInputDelay) == 0 {
		return
	}
	e.stereoState.sMid[0] = frame[len(frame)-1]
	e.stereoState.sMid[1] = e.encInputDelay[0]
}

// enterStereoStream continues a stereo encoder after mono frames:
// silk_Encode re-initialises the side channel encoder and starts its
// resampler from the mid channel's state; the mono line's leading inputBuf +
// 1 sample is already held in sMid.
func (e *Encoder) enterStereoStream() {
	if e.side == nil {
		return
	}
	e.side.Reset()
	e.side.stereoComponent = true
	if len(e.encInputDelay) > e.frontEndDelay(false) {
		e.encInputDelay = append([]int16(nil), e.encInputDelay[1:]...)
	}
	e.side.encInputDelay = append([]int16(nil), e.encInputDelay...)
	// Mono -> stereo: the predictor history, side buffer, norms and width
	// restart (sMid and silent_side_len carry on).
	e.stereoState.predPrevQ13 = [2]int16{}
	e.stereoState.sSide = [2]int16{}
	e.stereoState.midSideAmpQ0 = [4]int32{0, 1, 0, 1}
	e.stereoState.widthPrevQ14 = 0
	e.stereoState.smthWidthQ14 = 1 << 14
	e.clearTransitionLBRR()
}

// addAntiDenormalOffsets applies encode_frame_FLP's eight ±1e-6f offsets to
// the new input region of xBuf (x_frame + LA_SHAPE_MS*fs_kHz), in float32
// like libopus.
func (e *Encoder) addAntiDenormalOffsets() {
	base := e.ltpMemLength() + e.laShapeLength()
	step := e.frameSize >> 3
	for i := 0; i < 8; i++ {
		idx := base + i*step
		if idx >= len(e.xBuf) {
			break
		}
		v := float32(e.xBuf[idx] * 32768)
		v += float32(float32(1-(i&2)) * 1e-6)
		e.xBuf[idx] = float64(v) / 32768
		if idx < len(e.xBuf32) {
			e.xBuf32[idx] = v
		}
	}
}

func (e *Encoder) addAntiDenormalOffsets32() {
	base := e.ltpMemLength() + e.laShapeLength()
	step := e.frameSize >> 3
	for i := 0; i < 8; i++ {
		idx := base + i*step
		if idx >= len(e.xBuf32) {
			break
		}
		e.xBuf32[idx] += float32(float32(1-(i&2)) * 1e-6)
	}
}

// InputBufferFLP returns the float32 x_buf (int16 scale) as it stood when the
// most recent frame was coded, for oracle comparisons.
func (e *Encoder) InputBufferFLP() []float32 {
	if len(e.lastXBuf32) > 0 {
		return append([]float32(nil), e.lastXBuf32...)
	}
	x := make([]float32, len(e.lastXBuf))
	for i, v := range e.lastXBuf {
		x[i] = float32(v * 32768)
	}
	return x
}

// LastSpeechActivityQ8 returns speech_activity_Q8 of the most recently coded
// frame, for oracle comparisons.
func (e *Encoder) LastSpeechActivityQ8() int {
	return e.speechActivityQ8
}

// PitchResidualTrace returns the pitch-analysis residual (res_pitch) of the
// last coded frame, in the int16 scale, for oracle comparisons.
func (e *Encoder) PitchResidualTrace() []float64 {
	if len(e.pitchResidual32) > 0 {
		out := make([]float64, len(e.pitchResidual32))
		kernels.Float32sToFloat64s(out, e.pitchResidual32)
		return out
	}
	return append([]float64(nil), e.pitchResidual...)
}

// recordInputBuf updates the side channel's inputBuf mirror after a stereo
// frame: silk_resampler writes the frame at inputBuf[2:2+n], then
// silk_stereo_LR_to_MS overwrites inputBuf[1:1+n] with the predicted side
// signal, which silk_LP_variable_cutoff filters in place when the side is
// coded. side is that final frame (int16/32768), resampled the resampler
// output. Samples beyond the current frame keep what longer frames left
// there, which the first mono frame after a rate switch averages with
// (see InputBuf).
func (e *Encoder) recordInputBuf(resampled []int16, side []float64) {
	if len(e.inputBuf) != silkMaxFrameLength+2 {
		e.inputBuf = make([]int16, silkMaxFrameLength+2)
	}
	copy(e.inputBuf[2:], resampled)
	for i, v := range side {
		if 1+i < len(e.inputBuf) {
			e.inputBuf[1+i] = Float2Int16Sample(v)
		}
	}
}

func (e *Encoder) recordInputBufInt16(resampled, side []int16) {
	if len(e.inputBuf) != silkMaxFrameLength+2 {
		e.inputBuf = make([]int16, silkMaxFrameLength+2)
	}
	copy(e.inputBuf[2:], resampled)
	copy(e.inputBuf[1:], side)
}

// SideInputBuf returns the side channel's inputBuf mirror (nil before the
// first stereo frame or after a reset): on a stereo -> mono switch whose
// rate changes, silk_Encode averages the mono frame with the side
// channel's inputBuf over the new, longer frame length, so the samples past
// the side channel's own resampler output come from earlier frames.
func (e *Encoder) SideInputBuf() []int16 {
	if e.side == nil {
		return nil
	}
	return e.side.inputBuf
}
