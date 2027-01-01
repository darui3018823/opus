package opus

import (
	"fmt"

	framing "github.com/darui3018823/opus/internal"
	"github.com/darui3018823/opus/internal/kernels"
)

// MultistreamEncoder encodes several elementary Opus streams into one RFC 7845
// multistream packet. Coupled streams precede mono streams. It owns its
// elementary encoders; all parent and child operations must be serialized.
// Encode frame sizes are samples per channel and PCM is interleaved.
type MultistreamEncoder struct {
	// inputBuf, streamBufs and analysisBufs hold the float64 conversion of
	// the caller's PCM and each stream's extracted channels. The stream
	// encoders copy what they keep, so the buffers are reused per call.
	inputBuf     []float64
	streamBufs   [][]float64
	analysisBufs [][]float64
	// rates and packetBuf are encodeLibopus's per-stream rates and packet
	// under construction.
	rates     []int
	packetBuf []byte

	sampleRate        int
	channels          int
	streams           int
	coupledStreams    int
	mapping           []byte
	encoders          []*Encoder
	bitrate           int
	beforeEncodeFloat func(pcm []float64, frameSize int) (commit func(), err error)
	resetPolicy       func()
	// libopusPolicy selects opus_multistream_encode_native (SetModePolicy);
	// mappingType and lfeStream are its MappingType and lfe_stream, and
	// policyChanged lets a wrapper reconfigure the streams for a policy.
	libopusPolicy bool
	mappingType   msMappingType
	lfeStream     int
	policyChanged func()
	// maxPacketSize is SetMaxPacketSize (0: defaultOutDataBytes per
	// stream).
	maxPacketSize int
	// application and expertFrameDuration are st->application (fixed at
	// creation) and st->variable_duration of the multistream encoder.
	application         Application
	expertFrameDuration ExpertFrameDuration
}

// SetMaxPacketSize sets the size of the output buffer that libopus's
// opus_multistream_encode would receive (max_data_bytes) under
// ModePolicyLibopus: it bounds the whole multistream packet and is the
// padded size of a CBR packet at BitrateMax. The default is 1500 bytes per
// elementary stream, the single-stream encoder's default (SetMaxPacketSize
// of Encoder) for each stream. Under ModePolicyLegacy the value is stored
// but does not limit the packet. n must be positive.
func (e *MultistreamEncoder) SetMaxPacketSize(n int) error {
	if n < 1 {
		return fmt.Errorf("%w: max packet size %d", ErrBadArg, n)
	}
	e.maxPacketSize = n
	return nil
}

// MaxPacketSize returns the SetMaxPacketSize value, or the default of
// 1500 bytes per elementary stream.
func (e *MultistreamEncoder) MaxPacketSize() int {
	if e.maxPacketSize > 0 {
		return e.maxPacketSize
	}
	return defaultOutDataBytes * e.streams
}

// NewMultistreamEncoder creates a multistream encoder. channels and streams
// must be 1 through 255, coupledStreams must be between zero and streams,
// streams+coupledStreams may not exceed channels, and
// mapping must contain one entry per input channel. Entries select one of the
// streams+coupledStreams coded channels or 255 to omit an input; every coded
// channel must be referenced at least once. The mapping is copied.
func NewMultistreamEncoder(sampleRate, channels, streams, coupledStreams int, mapping []byte, application Application) (*MultistreamEncoder, error) {
	if err := validateMultistreamLayout(channels, streams, coupledStreams, mapping, true); err != nil {
		return nil, err
	}
	encoders := make([]*Encoder, streams)
	for stream := 0; stream < streams; stream++ {
		streamChannels := 1
		if stream < coupledStreams {
			streamChannels = 2
		}
		enc, err := NewEncoder(sampleRate, streamChannels, application)
		if err != nil {
			return nil, err
		}
		encoders[stream] = enc
	}
	return &MultistreamEncoder{
		sampleRate:          sampleRate,
		channels:            channels,
		streams:             streams,
		coupledStreams:      coupledStreams,
		mapping:             append([]byte(nil), mapping...),
		encoders:            encoders,
		bitrate:             BitrateAuto,
		lfeStream:           -1,
		application:         application,
		expertFrameDuration: ExpertFrameDurationArgument,
		// The libopus policy is the default since v1.5.0, like the
		// elementary encoders'.
		libopusPolicy: true,
	}, nil
}

// NewMultistreamEncoderWithProfile is NewMultistreamEncoder with an explicit
// defaults profile. EncoderProfileLegacy keeps NewMultistreamEncoder's
// defaults (complexity 5 and CBR on every elementary stream).
// EncoderProfileLibopus uses opus_multistream_encoder_create's defaults:
// automatic bitrate, complexity 9 and constrained VBR, as
// NewEncoderWithProfile does for a single stream. An unknown profile
// returns ErrBadArg.
func NewMultistreamEncoderWithProfile(sampleRate, channels, streams, coupledStreams int, mapping []byte, application Application, profile EncoderProfile) (*MultistreamEncoder, error) {
	if err := validateEncoderProfile(profile); err != nil {
		return nil, err
	}
	enc, err := NewMultistreamEncoder(sampleRate, channels, streams, coupledStreams, mapping, application)
	if err != nil {
		return nil, err
	}
	if err := enc.applyEncoderProfile(profile); err != nil {
		return nil, err
	}
	return enc, nil
}

// validateEncoderProfile rejects an unknown EncoderProfile with ErrBadArg.
func validateEncoderProfile(profile EncoderProfile) error {
	if profile != EncoderProfileLegacy && profile != EncoderProfileLibopus {
		return fmt.Errorf("%w: unsupported encoder profile %d", ErrBadArg, profile)
	}
	return nil
}

// applyEncoderProfile sets the elementary streams' defaults of profile:
// libopus creates every stream encoder with automatic bitrate, complexity 9
// and constrained VBR (opus_encoder_init).
func (e *MultistreamEncoder) applyEncoderProfile(profile EncoderProfile) error {
	if profile != EncoderProfileLibopus {
		return nil
	}
	if err := e.SetBitrate(BitrateAuto); err != nil {
		return err
	}
	if err := e.SetComplexity(ComplexityDefault); err != nil {
		return err
	}
	e.SetVBR(true)
	e.SetVBRConstraint(true)
	return nil
}

// Streams returns the number of elementary Opus streams.
func (e *MultistreamEncoder) Streams() int { return e.streams }

// CoupledStreams returns the number of stereo elementary streams.
func (e *MultistreamEncoder) CoupledStreams() int { return e.coupledStreams }

// Channels returns the number of interleaved input channels.
func (e *MultistreamEncoder) Channels() int { return e.channels }

// SampleRate returns the encoder input sample rate.
func (e *MultistreamEncoder) SampleRate() int { return e.sampleRate }

// Mapping returns a copy of the channel mapping.
func (e *MultistreamEncoder) Mapping() []byte {
	return append([]byte(nil), e.mapping...)
}

// StreamEncoder returns the parent-owned elementary encoder for stream. Direct
// controls affect future multistream packets, except those that the parent sets
// itself on every encode (such as the bitrate under ModePolicyLibopus); calls
// must be serialized with all other parent and child operations.
func (e *MultistreamEncoder) StreamEncoder(stream int) (*Encoder, error) {
	if stream < 0 || stream >= len(e.encoders) {
		return nil, fmt.Errorf("%w: stream index %d", ErrBadArg, stream)
	}
	return e.encoders[stream], nil
}

// SetBitrate sets the aggregate bitrate. Numeric rates are clamped to
// [500, 750000] bit/s per input channel. ModePolicyLibopus divides the rate
// between the streams on every encode as libopus does; ModePolicyLegacy divides
// it by coded channel count.
func (e *MultistreamEncoder) SetBitrate(bitrate int) error {
	if bitrate == BitrateAuto || bitrate == BitrateMax {
		for _, enc := range e.encoders {
			if err := enc.SetBitrate(bitrate); err != nil {
				return err
			}
		}
		e.bitrate = bitrate
		return nil
	}
	bitrate, err := clampMultistreamBitrate(bitrate, e.channels)
	if err != nil {
		return err
	}
	codedChannels := e.streams + e.coupledStreams
	remaining := bitrate
	for stream, enc := range e.encoders {
		weight := 1
		if stream < e.coupledStreams {
			weight = 2
		}
		streamRate := bitrate * weight / codedChannels
		if stream == len(e.encoders)-1 {
			streamRate = remaining
		}
		if streamRate < 6000 {
			streamRate = 6000
		}
		if streamRate > 510000 {
			streamRate = 510000
		}
		if err := enc.SetBitrate(streamRate); err != nil {
			return err
		}
		remaining -= streamRate
	}
	e.bitrate = bitrate
	return nil
}

// Bitrate returns the configured aggregate bitrate policy.
func (e *MultistreamEncoder) Bitrate() int { return e.bitrate }

// clampMultistreamBitrate is the multistream OPUS_SET_BITRATE: positive
// rates are clamped to [500, 750000] per input channel; BitrateAuto and
// BitrateMax pass through.
func clampMultistreamBitrate(bitrate, channels int) (int, error) {
	if bitrate == BitrateAuto || bitrate == BitrateMax {
		return bitrate, nil
	}
	if bitrate <= 0 {
		return 0, fmt.Errorf("%w: invalid multistream bitrate %d (must be positive)", ErrBadArg, bitrate)
	}
	return max(500*channels, min(750000*channels, bitrate)), nil
}

// SetVBR applies the VBR setting to every elementary stream.
func (e *MultistreamEncoder) SetVBR(enabled bool) {
	for _, enc := range e.encoders {
		enc.SetVBR(enabled)
	}
}

// VBR returns the VBR setting of the first elementary stream, matching
// libopus multistream GET CTL semantics.
func (e *MultistreamEncoder) VBR() bool { return e.encoders[0].VBR() }

// SetVBRConstraint applies constrained VBR to every elementary stream.
func (e *MultistreamEncoder) SetVBRConstraint(enabled bool) {
	for _, enc := range e.encoders {
		enc.SetVBRConstraint(enabled)
	}
}

// VBRConstraint returns the constrained-VBR setting of the first elementary
// stream, matching libopus multistream GET CTL semantics.
func (e *MultistreamEncoder) VBRConstraint() bool { return e.encoders[0].VBRConstraint() }

// SetComplexity applies a complexity setting to every elementary stream.
func (e *MultistreamEncoder) SetComplexity(complexity int) error {
	for _, enc := range e.encoders {
		if err := enc.SetComplexity(complexity); err != nil {
			return err
		}
	}
	return nil
}

// Complexity returns the complexity of the first elementary stream, matching
// libopus multistream GET CTL semantics.
func (e *MultistreamEncoder) Complexity() int { return e.encoders[0].Complexity() }

// SetApplication applies an application mode to every elementary stream.
func (e *MultistreamEncoder) SetApplication(application Application) error {
	for _, enc := range e.encoders {
		if err := enc.SetApplication(application); err != nil {
			return err
		}
	}
	return nil
}

// Application returns the application of the first elementary stream.
func (e *MultistreamEncoder) Application() Application { return e.encoders[0].Application() }

// SetSignalType applies a signal hint to every elementary stream.
func (e *MultistreamEncoder) SetSignalType(signal SignalType) {
	for _, enc := range e.encoders {
		enc.SetSignalType(signal)
	}
}

// SignalType returns the signal hint of the first elementary stream.
func (e *MultistreamEncoder) SignalType() SignalType { return e.encoders[0].SignalType() }

// SetDTX applies discontinuous transmission to every elementary stream.
func (e *MultistreamEncoder) SetDTX(enabled bool) {
	for _, enc := range e.encoders {
		enc.SetDTX(enabled)
	}
}

// DTX returns the DTX setting of the first elementary stream.
func (e *MultistreamEncoder) DTX() bool { return e.encoders[0].DTX() }

// SetInbandFEC applies in-band FEC to every elementary stream.
func (e *MultistreamEncoder) SetInbandFEC(enabled bool) {
	for _, enc := range e.encoders {
		enc.SetInbandFEC(enabled)
	}
}

// InbandFEC returns the in-band FEC setting of the first elementary stream.
func (e *MultistreamEncoder) InbandFEC() bool { return e.encoders[0].InbandFEC() }

// SetInbandFECMode applies Encoder.SetInbandFECMode to every elementary
// stream.
func (e *MultistreamEncoder) SetInbandFECMode(mode int) error {
	for _, enc := range e.encoders {
		if err := enc.SetInbandFECMode(mode); err != nil {
			return err
		}
	}
	return nil
}

// InbandFECMode returns the in-band FEC mode of the first elementary stream.
func (e *MultistreamEncoder) InbandFECMode() int { return e.encoders[0].InbandFECMode() }

// SetPacketLossPerc applies the expected packet-loss percentage to every
// elementary stream. Values outside 0 through 100 are ignored, as in the
// single-stream encoder.
func (e *MultistreamEncoder) SetPacketLossPerc(perc int) {
	for _, enc := range e.encoders {
		enc.SetPacketLossPerc(perc)
	}
}

// PacketLossPerc returns the packet-loss setting of the first elementary
// stream.
func (e *MultistreamEncoder) PacketLossPerc() int { return e.encoders[0].PacketLossPerc() }

// SetLSBDepth applies the input precision hint to every elementary stream.
func (e *MultistreamEncoder) SetLSBDepth(depth int) error {
	for _, enc := range e.encoders {
		if err := enc.SetLSBDepth(depth); err != nil {
			return err
		}
	}
	return nil
}

// LSBDepth returns the input precision hint of the first elementary stream.
func (e *MultistreamEncoder) LSBDepth() int { return e.encoders[0].LSBDepth() }

// SetPredictionDisabled applies predictive-mode disabling to every elementary
// stream.
func (e *MultistreamEncoder) SetPredictionDisabled(disabled bool) {
	for _, enc := range e.encoders {
		enc.SetPredictionDisabled(disabled)
	}
}

// PredictionDisabled returns the setting of the first elementary stream.
func (e *MultistreamEncoder) PredictionDisabled() bool {
	return e.encoders[0].PredictionDisabled()
}

// SetPhaseInversionDisabled applies intensity-stereo phase-inversion disabling
// to every elementary stream.
func (e *MultistreamEncoder) SetPhaseInversionDisabled(disabled bool) {
	for _, enc := range e.encoders {
		enc.SetPhaseInversionDisabled(disabled)
	}
}

// PhaseInversionDisabled returns the setting of the first elementary stream.
func (e *MultistreamEncoder) PhaseInversionDisabled() bool {
	return e.encoders[0].PhaseInversionDisabled()
}

// SetMaxBandwidth applies the automatic-bandwidth ceiling to every elementary
// stream.
func (e *MultistreamEncoder) SetMaxBandwidth(bandwidth int) error {
	for _, enc := range e.encoders {
		if err := enc.SetMaxBandwidth(bandwidth); err != nil {
			return err
		}
	}
	return nil
}

// MaxBandwidth returns the automatic-bandwidth ceiling of the first stream.
func (e *MultistreamEncoder) MaxBandwidth() int { return e.encoders[0].MaxBandwidth() }

// SetBandwidth applies an explicit bandwidth request to every elementary
// stream.
func (e *MultistreamEncoder) SetBandwidth(bandwidth int) error {
	for _, enc := range e.encoders {
		if err := enc.SetBandwidth(bandwidth); err != nil {
			return err
		}
	}
	return nil
}

// Bandwidth returns Encoder.Bandwidth of the first elementary stream, a
// prediction from its settings.
func (e *MultistreamEncoder) Bandwidth() int { return e.encoders[0].Bandwidth() }

// GetBandwidth is an alias for Bandwidth.
func (e *MultistreamEncoder) GetBandwidth() int { return e.Bandwidth() }

// Lookahead returns the lookahead of the first elementary stream, matching
// libopus multistream GET CTL semantics.
func (e *MultistreamEncoder) Lookahead() int { return e.encoders[0].Lookahead() }

// SetExpertFrameDuration is the multistream OPUS_SET_EXPERT_FRAME_DURATION:
// it selects the packet duration of the multistream encoder itself, which
// codes every elementary stream with the selected frame size (their own
// expert durations do not apply). Argument restores frameSize-selected
// durations. Like libopus, the value is stored without validation; an
// invalid duration makes the next Encode fail with ErrBadArg.
func (e *MultistreamEncoder) SetExpertFrameDuration(duration ExpertFrameDuration) error {
	e.expertFrameDuration = duration
	return nil
}

// ExpertFrameDuration returns the SetExpertFrameDuration value.
func (e *MultistreamEncoder) ExpertFrameDuration() ExpertFrameDuration {
	return e.expertFrameDuration
}

// selectEncodeFrameSize is frame_size_select with the multistream
// encoder's own application and expert duration
// (opus_multistream_encode_native).
func (e *MultistreamEncoder) selectEncodeFrameSize(frameSize int) (int, error) {
	if len(e.encoders) == 0 {
		return 0, fmt.Errorf("%w: no multistream encoders", ErrInvalidState)
	}
	return frameSizeSelect(e.application, frameSize, e.expertFrameDuration, e.sampleRate)
}

// Encode encodes interleaved int16 PCM.
func (e *MultistreamEncoder) Encode(pcm []int16, frameSize int) ([]byte, error) {
	selectedFrameSize, err := e.selectEncodeFrameSize(frameSize)
	if err != nil {
		return nil, err
	}
	required, err := checkPCMInputLen(len(pcm), frameSize, e.channels)
	if err != nil {
		return nil, err
	}
	floatPCM := msScratch(&e.inputBuf, required)
	for i := range floatPCM {
		floatPCM[i] = float64(pcm[i]) / 32768
	}
	return e.encodeFloatSelected(floatPCM, frameSize, selectedFrameSize, 16, true)
}

// Encode24 encodes interleaved signed 24-bit PCM stored in int32 values.
func (e *MultistreamEncoder) Encode24(pcm []int32, frameSize int) ([]byte, error) {
	selectedFrameSize, err := e.selectEncodeFrameSize(frameSize)
	if err != nil {
		return nil, err
	}
	required, err := checkPCMInputLen(len(pcm), frameSize, e.channels)
	if err != nil {
		return nil, err
	}
	floatPCM := msScratch(&e.inputBuf, required)
	for i := range floatPCM {
		floatPCM[i] = float64(pcm[i]) / 8388608
	}
	return e.encodeFloatSelected(floatPCM, frameSize, selectedFrameSize, 24, true)
}

// EncodeFloat32 encodes interleaved float32 PCM.
func (e *MultistreamEncoder) EncodeFloat32(pcm []float32, frameSize int) ([]byte, error) {
	selectedFrameSize, err := e.selectEncodeFrameSize(frameSize)
	if err != nil {
		return nil, err
	}
	required, err := checkPCMInputLen(len(pcm), frameSize, e.channels)
	if err != nil {
		return nil, err
	}
	floatPCM := msScratch(&e.inputBuf, required)
	kernels.Float32sToFloat64s(floatPCM, pcm[:required])
	return e.encodeFloatSelected(floatPCM, frameSize, selectedFrameSize, 24, false)
}

// EncodeFloat encodes interleaved float64 PCM.
func (e *MultistreamEncoder) EncodeFloat(pcm []float64, frameSize int) ([]byte, error) {
	selectedFrameSize, err := e.selectEncodeFrameSize(frameSize)
	if err != nil {
		return nil, err
	}
	required, err := checkPCMInputLen(len(pcm), frameSize, e.channels)
	if err != nil {
		return nil, err
	}
	return e.encodeFloatSelected(pcm[:required], frameSize, selectedFrameSize, 24, false)
}

// encodeFloatSelected encodes one packet of the first selectedFrameSize
// samples of the caller's frameSize samples (callerPCM); lsbDepth is the
// input's sample depth (the libopus policy's lsb_depth) and integerInput
// marks Encode / Encode24 input (downmix_int / downmix_int24).
func (e *MultistreamEncoder) encodeFloatSelected(callerPCM []float64, frameSize, selectedFrameSize, lsbDepth int, integerInput bool) ([]byte, error) {
	if e.libopusPolicy {
		return e.encodeLibopus(callerPCM, frameSize, selectedFrameSize, lsbDepth, integerInput, nil)
	}
	pcm := callerPCM[:selectedFrameSize*e.channels]
	var commitPolicy func()
	if e.beforeEncodeFloat != nil {
		var err error
		commitPolicy, err = e.beforeEncodeFloat(pcm, selectedFrameSize)
		if err != nil {
			return nil, err
		}
	}
	packets := make([][]byte, e.streams)
	for stream, enc := range e.encoders {
		streamChannels := enc.Channels()
		streamPCM := e.streamScratch(stream, selectedFrameSize*streamChannels)
		left, right, err := e.streamInputs(stream)
		if err != nil {
			return nil, err
		}
		gatherPCM(streamPCM, pcm, e.channels, left, right)
		// The multistream encoder selected the frame size: the stream's
		// own expert duration does not apply.
		enc.inputLSBDepth, enc.inputIntegerAPI = 24, integerInput
		packet, err := enc.encodeFloat(streamPCM, selectedFrameSize)
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
		packets[stream] = packet
	}
	packet, err := joinMultistreamPackets(packets)
	if err != nil {
		return nil, err
	}
	if commitPolicy != nil {
		commitPolicy()
	}
	return packet, nil
}

// msScratch returns *buf resized to n elements; every element is
// overwritten by the caller.
func msScratch(buf *[]float64, n int) []float64 {
	if cap(*buf) < n {
		*buf = make([]float64, n)
	}
	*buf = (*buf)[:n]
	return *buf
}

// streamScratch returns stream's reused extraction buffer of n samples.
func (e *MultistreamEncoder) streamScratch(stream, n int) []float64 {
	if len(e.streamBufs) != e.streams {
		e.streamBufs = make([][]float64, e.streams)
	}
	return msScratch(&e.streamBufs[stream], n)
}

// analysisScratch returns stream's reused analysis-PCM buffer of n samples.
func (e *MultistreamEncoder) analysisScratch(stream, n int) []float64 {
	if len(e.analysisBufs) != e.streams {
		e.analysisBufs = make([][]float64, e.streams)
	}
	return msScratch(&e.analysisBufs[stream], n)
}

// Reset resets every elementary encoder while retaining configuration.
func (e *MultistreamEncoder) Reset() error {
	for _, enc := range e.encoders {
		if err := enc.Reset(); err != nil {
			return err
		}
	}
	if e.resetPolicy != nil {
		e.resetPolicy()
	}
	return nil
}

// FinalRange returns the XOR of all elementary stream final ranges.
func (e *MultistreamEncoder) FinalRange() uint32 {
	var final uint32
	for _, enc := range e.encoders {
		final ^= enc.FinalRange()
	}
	return final
}

// MultistreamDecoder decodes RFC 7845 multistream packets. It owns its
// elementary decoders; all parent and child operations must be serialized.
// Integer decode destinations need packetDuration*Channels() interleaved
// values, and integer decode methods return samples per channel.
type MultistreamDecoder struct {
	sampleRate     int
	channels       int
	streams        int
	coupledStreams int
	mapping        []byte
	decoders       []*Decoder
	// routes and silent are the mapping per stream (decoderRoutes).
	routes [][]msRoute
	silent []int
	// streamPCM holds every stream's PCM of the current call. A decoded
	// packet's PCM is the elementary decoder's own buffer.
	streamPCM [][]float32
	// Buffers reused between calls.
	split    msPacketSplitter
	int16Buf []int16
	int32Buf []int32
}

// NewMultistreamDecoder creates a multistream decoder. channels and streams
// must be 1 through 255, coupledStreams must be between zero and streams,
// streams+coupledStreams may not exceed 255, and
// mapping must contain one entry per output channel. Entries select one of the
// streams+coupledStreams coded channels or 255 for a silent output. The mapping
// is copied.
func NewMultistreamDecoder(sampleRate, channels, streams, coupledStreams int, mapping []byte) (*MultistreamDecoder, error) {
	if err := validateMultistreamLayout(channels, streams, coupledStreams, mapping, false); err != nil {
		return nil, err
	}
	decoders := make([]*Decoder, streams)
	for stream := 0; stream < streams; stream++ {
		streamChannels := 1
		if stream < coupledStreams {
			streamChannels = 2
		}
		dec, err := NewDecoder(sampleRate, streamChannels)
		if err != nil {
			return nil, err
		}
		decoders[stream] = dec
	}
	routes, silent := decoderRoutes(mapping, streams, coupledStreams)
	return &MultistreamDecoder{
		sampleRate:     sampleRate,
		channels:       channels,
		streams:        streams,
		coupledStreams: coupledStreams,
		mapping:        append([]byte(nil), mapping...),
		decoders:       decoders,
		routes:         routes,
		silent:         silent,
		streamPCM:      make([][]float32, streams),
	}, nil
}

// Streams returns the number of elementary Opus streams.
func (d *MultistreamDecoder) Streams() int { return d.streams }

// CoupledStreams returns the number of stereo elementary streams.
func (d *MultistreamDecoder) CoupledStreams() int { return d.coupledStreams }

// Channels returns the number of interleaved output channels.
func (d *MultistreamDecoder) Channels() int { return d.channels }

// SampleRate returns the decoder output sample rate in Hz.
func (d *MultistreamDecoder) SampleRate() int { return d.sampleRate }

// Mapping returns a copy of the output channel mapping.
func (d *MultistreamDecoder) Mapping() []byte {
	return append([]byte(nil), d.mapping...)
}

// StreamDecoder returns the parent-owned elementary decoder for stream. Calls
// must be serialized with all other parent and child operations.
func (d *MultistreamDecoder) StreamDecoder(stream int) (*Decoder, error) {
	if stream < 0 || stream >= len(d.decoders) {
		return nil, fmt.Errorf("%w: stream index %d", ErrBadArg, stream)
	}
	return d.decoders[stream], nil
}

// SetGain applies Q8 dB output gain to every elementary decoder.
func (d *MultistreamDecoder) SetGain(gainQ8 int) error {
	for _, dec := range d.decoders {
		if err := dec.SetGain(gainQ8); err != nil {
			return err
		}
	}
	return nil
}

// Gain returns the gain of the first elementary decoder, matching libopus
// multistream GET CTL semantics.
func (d *MultistreamDecoder) Gain() int { return d.decoders[0].Gain() }

// SetPhaseInversionDisabled applies intensity-stereo phase-inversion disabling
// to every elementary decoder.
func (d *MultistreamDecoder) SetPhaseInversionDisabled(disabled bool) {
	for _, dec := range d.decoders {
		dec.SetPhaseInversionDisabled(disabled)
	}
}

// PhaseInversionDisabled returns the setting of the first elementary decoder.
func (d *MultistreamDecoder) PhaseInversionDisabled() bool {
	return d.decoders[0].PhaseInversionDisabled()
}

// Bandwidth returns the last decoded bandwidth of the first elementary stream.
func (d *MultistreamDecoder) Bandwidth() int { return d.decoders[0].Bandwidth() }

// GetBandwidth is an alias for Bandwidth.
func (d *MultistreamDecoder) GetBandwidth() int { return d.Bandwidth() }

// GetLastPacketDuration returns the last decoded duration of the first
// elementary stream in output-rate samples per channel.
func (d *MultistreamDecoder) GetLastPacketDuration() int {
	return d.decoders[0].GetLastPacketDuration()
}

// DecodeFloat decodes a multistream packet to interleaved float64 PCM.
func (d *MultistreamDecoder) DecodeFloat(data []byte) ([]float64, error) {
	duration, err := d.decodePacket(data, false)
	if err != nil {
		return nil, err
	}
	out := make([]float64, duration*d.channels)
	d.writeFloat64(out, duration)
	return out, nil
}

// decodePacket splits a multistream packet and decodes every elementary
// stream into d.streamPCM. It returns the duration.
func (d *MultistreamDecoder) decodePacket(data []byte, softClip bool) (int, error) {
	packets, duration, err := d.split.split(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	return duration, d.decodeStreams(packets, softClip)
}

// decodeStreams decodes every elementary packet into d.streamPCM. softClip is
// opus_multistream_decode's OPTIONAL_CLIP: the int16 API soft-clips each
// stream with its own memory before the mapping.
func (d *MultistreamDecoder) decodeStreams(packets [][]byte, softClip bool) error {
	for stream, packet := range packets {
		var err error
		if softClip {
			d.streamPCM[stream], err = d.decoders[stream].decodeSoftClipped(packet)
		} else {
			d.streamPCM[stream], err = d.decoders[stream].decodeFloatShared(packet)
		}
		if err != nil {
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	return nil
}

// DecodeFloat32 decodes a multistream packet to interleaved float32 PCM.
func (d *MultistreamDecoder) DecodeFloat32(data []byte) ([]float32, error) {
	duration, err := d.decodePacket(data, false)
	if err != nil {
		return nil, err
	}
	out := make([]float32, duration*d.channels)
	d.writeFloat32(out, duration)
	return out, nil
}

// decodePacketSized is decodePacket for a caller's buffer: it fails before
// any stream is decoded if the buffer holds fewer than duration*channels
// samples.
func (d *MultistreamDecoder) decodePacketSized(data []byte, have, channels int, softClip bool) (int, error) {
	packets, duration, err := d.split.split(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	if required := duration * channels; have < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, have, required)
	}
	return duration, d.decodeStreams(packets, softClip)
}

// Decode decodes a multistream packet to interleaved int16 PCM.
// An empty packet conceals len(pcm)/Channels() samples, like DecodePLC.
func (d *MultistreamDecoder) Decode(data []byte, pcm []int16) (int, error) {
	if len(data) == 0 {
		// Like opus_decode with no packet: conceal a buffer's worth.
		return d.DecodePLC(pcm, len(pcm)/d.channels)
	}
	duration, err := d.decodePacketSized(data, len(pcm), d.channels, true)
	if err != nil {
		return 0, err
	}
	d.writeInt16(pcm[:duration*d.channels], duration)
	return duration, nil
}

// DecodePLC performs packet-loss concealment for frameSize samples per channel
// on every elementary stream. As in libopus, one call conceals at most 120 ms;
// the returned count tells how many samples were written. This limit applies to
// every PLC and FEC method and to an empty packet.
func (d *MultistreamDecoder) DecodePLC(pcm []int16, frameSize int) (int, error) {
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if !isValidLossFrameSize(frameSize, d.sampleRate) {
		return 0, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	required := frameSize * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}

	if err := d.concealStreams(frameSize); err != nil {
		return 0, err
	}
	d.writeInt16(pcm[:required], frameSize)
	return frameSize, nil
}

// DecodePLCFloat performs packet-loss concealment on every elementary stream
// and returns interleaved float64 PCM.
func (d *MultistreamDecoder) DecodePLCFloat(frameSize int) ([]float64, error) {
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if err := d.concealStreams(frameSize); err != nil {
		return nil, err
	}
	out := make([]float64, frameSize*d.channels)
	d.writeFloat64(out, frameSize)
	return out, nil
}

// DecodePLCFloat32 is DecodePLCFloat with float32 output.
func (d *MultistreamDecoder) DecodePLCFloat32(frameSize int) ([]float32, error) {
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if err := d.concealStreams(frameSize); err != nil {
		return nil, err
	}
	out := make([]float32, frameSize*d.channels)
	d.writeFloat32(out, frameSize)
	return out, nil
}

// concealStreams conceals frameSize samples, already clamped, of every
// elementary stream into d.streamPCM.
func (d *MultistreamDecoder) concealStreams(frameSize int) error {
	if !isValidLossFrameSize(frameSize, d.sampleRate) {
		return fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	for stream, dec := range d.decoders {
		if err := dec.validatePLCState(frameSize); err != nil {
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	for stream, dec := range d.decoders {
		var err error
		if d.streamPCM[stream], err = dec.DecodePLCFloat32(frameSize); err != nil {
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	return nil
}

// DecodePLC24 performs packet-loss concealment to signed 24-bit PCM in int32.
func (d *MultistreamDecoder) DecodePLC24(pcm []int32, frameSize int) (int, error) {
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if !isValidLossFrameSize(frameSize, d.sampleRate) {
		return 0, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	required := frameSize * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}
	if err := d.concealStreams(frameSize); err != nil {
		return 0, err
	}
	d.writeInt24(pcm[:required], frameSize)
	return frameSize, nil
}

// DecodeFEC decodes in-band forward-error-correction data from the multistream
// packet following a loss. Elementary CELT streams, which carry no FEC data,
// are recovered with packet-loss concealment for the shared packet duration.
// An empty packet conceals len(pcm)/Channels() samples, as
// opus_multistream_decode does with no packet.
func (d *MultistreamDecoder) DecodeFEC(data []byte, pcm []int16) (int, error) {
	if len(data) == 0 {
		return d.DecodePLC(pcm, len(pcm)/d.channels)
	}
	duration, err := multistreamPacketDuration(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	return d.DecodeFECWithDuration(data, pcm, duration)
}

// prepareFEC validates multistream FEC arguments in the order of
// opus_multistream_decode_native: positive frameSize (clamped to 120 ms),
// packet framing and duration <= frameSize for non-empty data, then the
// 2.5 ms loss-duration quantum.
func (d *MultistreamDecoder) prepareFEC(data []byte, frameSize int) ([][]byte, int, error) {
	if frameSize <= 0 {
		return nil, 0, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if len(data) == 0 {
		if !isValidLossFrameSize(frameSize, d.sampleRate) {
			return nil, 0, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
		}
		return nil, frameSize, nil
	}
	packets, duration, err := d.split.split(data, d.streams, d.sampleRate)
	if err != nil {
		return nil, 0, err
	}
	if duration > frameSize {
		return nil, 0, fmt.Errorf("%w: packet duration %d exceeds frameSize %d", ErrBufferTooSmall, duration, frameSize)
	}
	if !isValidLossFrameSize(frameSize, d.sampleRate) {
		return nil, 0, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	return packets, frameSize, nil
}

// DecodeFECWithDuration decodes recovery data for frameSize lost samples per
// channel, at most 120 ms, on every elementary stream.
func (d *MultistreamDecoder) DecodeFECWithDuration(data []byte, pcm []int16, frameSize int) (int, error) {
	packets, frameSize, err := d.prepareFEC(data, frameSize)
	if err != nil {
		return 0, err
	}
	required := frameSize * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}
	if err := d.recoverStreams(packets, frameSize); err != nil {
		return 0, err
	}
	d.writeInt16(pcm[:required], frameSize)
	return frameSize, nil
}

// DecodeFECFloat decodes recovery data for frameSize lost samples per channel,
// at most 120 ms, and returns interleaved float64 PCM. An empty packet conceals
// frameSize samples (opus_multistream_decode_native: len == 0 runs the PLC
// whatever decode_fec says).
func (d *MultistreamDecoder) DecodeFECFloat(data []byte, frameSize int) ([]float64, error) {
	packets, frameSize, err := d.prepareFEC(data, frameSize)
	if err != nil {
		return nil, err
	}
	if err := d.recoverStreams(packets, frameSize); err != nil {
		return nil, err
	}
	out := make([]float64, frameSize*d.channels)
	d.writeFloat64(out, frameSize)
	return out, nil
}

// DecodeFECFloat32 is DecodeFECFloat with float32 output.
func (d *MultistreamDecoder) DecodeFECFloat32(data []byte, frameSize int) ([]float32, error) {
	packets, frameSize, err := d.prepareFEC(data, frameSize)
	if err != nil {
		return nil, err
	}
	if err := d.recoverStreams(packets, frameSize); err != nil {
		return nil, err
	}
	out := make([]float32, frameSize*d.channels)
	d.writeFloat32(out, frameSize)
	return out, nil
}

// recoverStreams decodes the recovery data of the packets from prepareFEC for
// frameSize lost samples of every elementary stream into d.streamPCM. No
// stream's state changes unless every stream succeeds.
func (d *MultistreamDecoder) recoverStreams(packets [][]byte, frameSize int) error {
	if packets == nil {
		return d.concealStreams(frameSize)
	}
	// Preflight every child before any decoder state advances.
	for stream, packet := range packets {
		if err := d.decoders[stream].validateFECState(packet, frameSize); err != nil {
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}

	// Only reading SILK recovery data can still fail, so only those streams
	// decode on a copy of their state; the others wait until these have
	// succeeded and then conceal in place.
	var stagedBuf [8]*Decoder
	staged := stagedBuf[:]
	if len(packets) > len(staged) {
		staged = make([]*Decoder, len(packets))
	}
	finish := func(commit bool) {
		for stream := range packets {
			if staged[stream] != nil {
				d.decoders[stream].finishStage(staged[stream], commit)
			}
		}
	}
	for stream, packet := range packets {
		dec := d.decoders[stream]
		if dec.fecConceals(packet, frameSize) {
			continue
		}
		var err error
		if staged[stream], err = dec.stage(); err == nil {
			d.streamPCM[stream], err = staged[stream].decodeFECStaged(packet, frameSize, nil)
		}
		if err != nil {
			finish(false)
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	finish(true)
	for stream, packet := range packets {
		if staged[stream] != nil {
			continue
		}
		var err error
		if d.streamPCM[stream], err = d.decoders[stream].decodeFECStaged(packet, frameSize, nil); err != nil {
			return fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	return nil
}

// fecConceals reports whether decodeFECFloat only conceals: a packet that
// passed validateFECState holds no SILK layer, follows a CELT-only one, or
// has frames longer than the loss.
func (d *Decoder) fecConceals(packet []byte, frameSize int) bool {
	config, _, _ := framing.ParseTOC(packet[0])
	mode, _, frameSize48 := framing.ParseTOCConfig(config)
	return frameSize < frameSize48*d.sampleRate/SampleRate48kHz ||
		mode == framing.ModeCELTOnly || d.previousPacketMode() == framing.ModeCELTOnly
}

// DecodeFEC24 decodes recovery data to signed 24-bit PCM stored in int32.
func (d *MultistreamDecoder) DecodeFEC24(data []byte, pcm []int32, frameSize int) (int, error) {
	packets, frameSize, err := d.prepareFEC(data, frameSize)
	if err != nil {
		return 0, err
	}
	required := frameSize * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}
	if err := d.recoverStreams(packets, frameSize); err != nil {
		return 0, err
	}
	d.writeInt24(pcm[:required], frameSize)
	return frameSize, nil
}

// Decode24 decodes a multistream packet to signed 24-bit PCM in int32 values.
// An empty packet conceals len(pcm)/Channels() samples, like DecodePLC.
func (d *MultistreamDecoder) Decode24(data []byte, pcm []int32) (int, error) {
	if len(data) == 0 {
		// Like opus_decode24 with no packet: conceal a buffer's worth.
		return d.DecodePLC24(pcm, len(pcm)/d.channels)
	}
	duration, err := d.decodePacketSized(data, len(pcm), d.channels, false)
	if err != nil {
		return 0, err
	}
	d.writeInt24(pcm[:duration*d.channels], duration)
	return duration, nil
}

// Reset resets every elementary decoder.
func (d *MultistreamDecoder) Reset() error {
	for _, dec := range d.decoders {
		if err := dec.Reset(); err != nil {
			return err
		}
	}
	return nil
}

// FinalRange returns the XOR of all elementary stream final ranges.
func (d *MultistreamDecoder) FinalRange() uint32 {
	var final uint32
	for _, dec := range d.decoders {
		final ^= dec.FinalRange()
	}
	return final
}

func validateMultistreamLayout(channels, streams, coupledStreams int, mapping []byte, encoder bool) error {
	if channels < 1 || channels > 255 || streams < 1 || streams > 255 ||
		coupledStreams < 0 || coupledStreams > streams ||
		streams+coupledStreams > 255 || len(mapping) != channels {
		return fmt.Errorf("%w: invalid multistream layout", ErrBadArg)
	}
	if encoder && streams+coupledStreams > channels {
		return fmt.Errorf("%w: %d coded channels exceed %d input channels", ErrBadArg, streams+coupledStreams, channels)
	}
	maxMapped := streams + coupledStreams
	for channel, mapped := range mapping {
		if mapped != 255 && int(mapped) >= maxMapped {
			return fmt.Errorf("%w: mapping[%d]=%d exceeds coded channel count %d", ErrBadArg, channel, mapped, maxMapped)
		}
	}
	if encoder {
		for mapped := 0; mapped < maxMapped; mapped++ {
			if findMappedChannel(mapping, byte(mapped)) < 0 {
				return fmt.Errorf("%w: coded channel %d is not mapped", ErrBadArg, mapped)
			}
		}
	}
	return nil
}

func findMappedChannel(mapping []byte, coded byte) int {
	for channel, mapped := range mapping {
		if mapped == coded {
			return channel
		}
	}
	return -1
}

func codedChannelLocation(coded, coupledStreams int) (stream, channel int) {
	if coded < 2*coupledStreams {
		return coded / 2, coded & 1
	}
	return coded - coupledStreams, 0
}

func joinMultistreamPackets(packets [][]byte) ([]byte, error) {
	if len(packets) == 0 {
		return nil, fmt.Errorf("%w: no elementary streams", ErrBadArg)
	}
	var out []byte
	for i, packet := range packets {
		if i == len(packets)-1 {
			out = append(out, packet...)
			continue
		}
		selfDelimited, err := makeSelfDelimitedPacket(packet)
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", i, err)
		}
		out = append(out, selfDelimited...)
	}
	return out, nil
}

func makeSelfDelimitedPacket(packet []byte) ([]byte, error) {
	if _, err := inspectPacket(packet, 48000); err != nil {
		return nil, err
	}
	toc := packet[0]
	frames, err := splitOpusFrames(packet[1:], int(toc&3))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}
	allEqual := true
	for i := 1; i < len(frames); i++ {
		allEqual = allEqual && len(frames[i]) == len(frames[0])
	}
	vbr := !allEqual
	payload, code, err := packOpusFrames(frames, vbr)
	if err != nil {
		return nil, err
	}
	headerLen := len(payload)
	for _, frame := range frames {
		headerLen -= len(frame)
	}
	lastLength, err := encodeOpusFrameLength(len(frames[len(frames)-1]))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, 1+len(payload)+len(lastLength))
	out = append(out, toc&0xFC|byte(code))
	out = append(out, payload[:headerLen]...)
	out = append(out, lastLength...)
	out = append(out, payload[headerLen:]...)
	return out, nil
}

// msPacketSplitter splits multistream packets into elementary ones, reusing
// its buffers: a result is valid until the next split.
type msPacketSplitter struct {
	packets [][]byte
	buf     []byte
}

func splitMultistreamPackets(data []byte, streams, sampleRate int) ([][]byte, int, error) {
	return new(msPacketSplitter).split(data, streams, sampleRate)
}

func (s *msPacketSplitter) split(data []byte, streams, sampleRate int) ([][]byte, int, error) {
	// Every stream takes at least a byte, so a count the data cannot hold
	// ends in an error.
	if n := min(streams, len(data)); cap(s.packets) < n {
		s.packets = make([][]byte, 0, n)
	}
	s.packets, s.buf = s.packets[:0], s.buf[:0]
	duration, err := walkMultistreamPacket(data, streams, sampleRate, s)
	if err != nil {
		return nil, 0, err
	}
	return s.packets, duration, nil
}

// walkMultistreamPacket validates a multistream packet and returns its
// duration. With a non-nil s it also collects the elementary packets.
func walkMultistreamPacket(data []byte, streams, sampleRate int, s *msPacketSplitter) (int, error) {
	if streams < 1 {
		return 0, fmt.Errorf("%w: invalid stream count %d", ErrBadArg, streams)
	}
	offset := 0
	duration := 0
	for stream := 0; stream < streams; stream++ {
		var samples int
		var err error
		if stream == streams-1 {
			if offset >= len(data) {
				return 0, fmt.Errorf("%w: missing stream %d", ErrInvalidPacket, stream)
			}
			// The streams decode synchronously and keep no reference, so
			// the last stream's bytes are not copied.
			packet := data[offset:len(data):len(data)]
			var info packetMetadata
			info, err = inspectPacket(packet, sampleRate)
			samples = info.totalSamples
			if s != nil {
				s.packets = append(s.packets, packet)
			}
		} else {
			var h selfDelimitedHeader
			if err = h.parse(data[offset:]); err == nil {
				samples, err = h.duration(sampleRate)
			}
			if err == nil && s != nil {
				start := len(s.buf)
				s.buf = h.appendPacket(s.buf, data[offset:])
				s.packets = append(s.packets, s.buf[start:len(s.buf):len(s.buf)])
			}
			offset += h.consumed
		}
		if err != nil {
			return 0, fmt.Errorf("stream %d: %w", stream, err)
		}
		if stream == 0 {
			duration = samples
		} else if samples != duration {
			return 0, fmt.Errorf("%w: stream %d duration %d differs from %d", ErrInvalidPacket, stream, samples, duration)
		}
	}
	return duration, nil
}

func multistreamPacketDuration(data []byte, streams, sampleRate int) (int, error) {
	return walkMultistreamPacket(data, streams, sampleRate, nil)
}

// MultistreamPacketGetNumSamples returns a multistream packet's duration in
// samples per channel. Every elementary stream must have the same duration.
func MultistreamPacketGetNumSamples(data []byte, streams, sampleRate int) (int, error) {
	return multistreamPacketDuration(data, streams, sampleRate)
}

// parseSelfDelimitedPacket returns the ordinary form of the self-delimited
// packet data starts with, without its padding, and the bytes it takes.
func parseSelfDelimitedPacket(data []byte) ([]byte, int, error) {
	var h selfDelimitedHeader
	if err := h.parse(data); err != nil {
		return nil, 0, err
	}
	return h.appendPacket(nil, data), h.consumed, nil
}

// selfDelimitedHeader is the framing of a self-delimited packet (RFC 6716
// appendix B).
type selfDelimitedHeader struct {
	toc      byte
	cbr      bool // equal frame sizes, not coded one by one
	count    int
	sizes    [maxPacketFrames]int16
	payload  int // offset of the first frame
	size     int // bytes of all frames
	consumed int // bytes of the packet, padding included
}

func (h *selfDelimitedHeader) parse(data []byte) error {
	if len(data) < 2 {
		return fmt.Errorf("%w: truncated self-delimited packet", ErrInvalidPacket)
	}
	h.toc = data[0]
	pos := 1
	count := 1
	cbr := false
	padding := 0
	coded := 0 // frame sizes read so far

	switch h.toc & 3 {
	case 0:
	case 1:
		count, cbr = 2, true
	case 2:
		count = 2
	case 3:
		if pos >= len(data) {
			return fmt.Errorf("%w: missing frame count", ErrInvalidPacket)
		}
		ch := data[pos]
		pos++
		count = int(ch & 0x3F)
		if count < 1 || count > maxPacketFrames {
			return fmt.Errorf("%w: invalid frame count %d", ErrInvalidPacket, count)
		}
		if ch&0x40 != 0 {
			for {
				if pos >= len(data) {
					return fmt.Errorf("%w: missing padding count", ErrInvalidPacket)
				}
				p := int(data[pos])
				pos++
				remaining := len(data) - pos
				if p == 255 {
					// Check before adding so the accumulation cannot wrap a
					// 32-bit int on a long run of 0xFF bytes.
					if remaining < 254 || padding > remaining-254 {
						return fmt.Errorf("%w: self-delimited padding exceeds input", ErrInvalidPacket)
					}
					padding += 254
					continue
				}
				if padding > remaining || p > remaining-padding {
					return fmt.Errorf("%w: self-delimited padding exceeds input", ErrInvalidPacket)
				}
				padding += p
				break
			}
		}
		cbr = ch&0x80 == 0
	}
	total := 0
	if !cbr {
		for ; coded < count-1; coded++ {
			n, used, err := parseOpusFrameLength(data[pos:])
			if err != nil {
				return fmt.Errorf("%w: %v", ErrInvalidPacket, err)
			}
			h.sizes[coded] = int16(n) // at most MaxFrameBytes
			total += n
			pos += used
		}
	}

	last, used, err := parseOpusFrameLength(data[pos:])
	if err != nil {
		return fmt.Errorf("%w: missing self-delimited length: %v", ErrInvalidPacket, err)
	}
	pos += used
	for ; coded < count; coded++ {
		h.sizes[coded] = int16(last)
		total += last
	}
	h.cbr, h.count = cbr, count
	h.payload, h.size = pos, total
	if padding > len(data)-pos || total > len(data)-pos-padding {
		return fmt.Errorf("%w: self-delimited packet exceeds input", ErrInvalidPacket)
	}
	h.consumed = pos + total + padding
	return nil
}

// duration is inspectPacket's totalSamples of the packet, with its errors.
func (h *selfDelimitedHeader) duration(sampleRate int) (int, error) {
	if sampleRate == 0 {
		return 0, nil
	}
	if !isValidOpusRate(sampleRate) {
		return 0, fmt.Errorf("%w: %w: %d", ErrBadArg, ErrUnsupportedSampleRate, sampleRate)
	}
	config, _, _ := framing.ParseTOC(h.toc)
	return packetDurationSamples(config, h.count, sampleRate)
}

// appendPacket appends the ordinary packet with the frames of data, framed
// as packOpusFrames does.
func (h *selfDelimitedHeader) appendPacket(dst, data []byte) []byte {
	if dst == nil {
		dst = make([]byte, 0, h.payload+h.size)
	}
	toc := h.toc &^ 3
	switch {
	case h.count == 1:
		dst = append(dst, toc)
	case h.count == 2 && h.cbr:
		dst = append(dst, toc|1)
	case h.count == 2:
		dst = appendOpusFrameLength(append(dst, toc|2), int(h.sizes[0]))
	case h.cbr:
		dst = append(dst, toc|3, byte(h.count))
	default:
		dst = append(dst, toc|3, 0x80|byte(h.count))
		for _, n := range h.sizes[:h.count-1] {
			dst = appendOpusFrameLength(dst, int(n))
		}
	}
	return append(dst, data[h.payload:h.payload+h.size]...)
}

// appendOpusFrameLength appends encodeOpusFrameLength(n) for an n of at most
// MaxFrameBytes.
func appendOpusFrameLength(dst []byte, n int) []byte {
	if n < 252 {
		return append(dst, byte(n))
	}
	b0 := 252 + (n & 3)
	return append(dst, byte(b0), byte((n-b0)>>2))
}

// clampMultistreamFrameSize is opus_multistream_decode_native's
// frame_size = IMIN(frame_size, Fs/25*3): one multistream or projection
// call produces at most 120 ms (single-stream concealment has no such
// limit).
func clampMultistreamFrameSize(frameSize, sampleRate int) int {
	return min(frameSize, sampleRate/25*3)
}
