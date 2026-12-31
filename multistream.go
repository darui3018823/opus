package opus

import (
	"fmt"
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
	for i := range floatPCM {
		floatPCM[i] = float64(pcm[i])
	}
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
		for codedChannel := 0; codedChannel < streamChannels; codedChannel++ {
			mapped := stream*2 + codedChannel
			if stream >= e.coupledStreams {
				mapped = stream + e.coupledStreams
			}
			inputChannel := findMappedChannel(e.mapping, byte(mapped))
			if inputChannel < 0 {
				return nil, fmt.Errorf("%w: coded channel %d is unmapped", ErrInvalidState, mapped)
			}
			for i := 0; i < selectedFrameSize; i++ {
				streamPCM[i*streamChannels+codedChannel] = pcm[i*e.channels+inputChannel]
			}
		}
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
	// outBuf holds the mapped PCM of the int16 and projection paths, which
	// convert it before returning.
	outBuf []float32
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
	return &MultistreamDecoder{
		sampleRate:     sampleRate,
		channels:       channels,
		streams:        streams,
		coupledStreams: coupledStreams,
		mapping:        append([]byte(nil), mapping...),
		decoders:       decoders,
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
	pcm, err := d.decodeMapped(data, false, true)
	return widenPCM(pcm), err
}

// decodeMapped decodes every elementary stream and maps it to the output
// channels. softClip is opus_multistream_decode's OPTIONAL_CLIP: the int16
// API soft-clips each stream with its own memory before the mapping.
// With reuse the result is d.outBuf, valid until the next decode; otherwise
// it is caller-owned.
func (d *MultistreamDecoder) decodeMapped(data []byte, softClip, reuse bool) ([]float32, error) {
	packets, duration, err := splitMultistreamPackets(data, d.streams, d.sampleRate)
	if err != nil {
		return nil, err
	}
	var out []float32
	if reuse {
		d.outBuf = growFloat32s(d.outBuf, duration*d.channels)
		out = d.outBuf
		clear(out)
	} else {
		out = make([]float32, duration*d.channels)
	}
	for stream, packet := range packets {
		decode := d.decoders[stream].decodeFloatShared
		if softClip {
			decode = d.decoders[stream].decodeSoftClipped
		}
		streamPCM, err := decode(packet)
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
		d.mapStreamFloat(out, streamPCM, stream, duration)
	}
	return out, nil
}

// DecodeFloat32 decodes a multistream packet to interleaved float32 PCM.
func (d *MultistreamDecoder) DecodeFloat32(data []byte) ([]float32, error) {
	return d.decodeMapped(data, false, false)
}

// Decode decodes a multistream packet to interleaved int16 PCM.
// An empty packet conceals len(pcm)/Channels() samples, like DecodePLC.
func (d *MultistreamDecoder) Decode(data []byte, pcm []int16) (int, error) {
	if len(data) == 0 {
		// Like opus_decode with no packet: conceal a buffer's worth.
		return d.DecodePLC(pcm, len(pcm)/d.channels)
	}
	duration, err := multistreamPacketDuration(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	required := duration * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}
	floatPCM, err := d.decodeMapped(data, true, true)
	if err != nil {
		return 0, err
	}
	float32ToInt16(pcm[:required], floatPCM)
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

	floatPCM, err := d.DecodePLCFloat32(frameSize)
	if err != nil {
		return 0, err
	}
	float32ToInt16(pcm[:required], floatPCM)
	return frameSize, nil
}

// DecodePLCFloat performs packet-loss concealment on every elementary stream
// and returns interleaved float64 PCM.
func (d *MultistreamDecoder) DecodePLCFloat(frameSize int) ([]float64, error) {
	pcm, err := d.DecodePLCFloat32(frameSize)
	return widenPCM(pcm), err
}

// DecodePLCFloat32 is DecodePLCFloat with float32 output.
func (d *MultistreamDecoder) DecodePLCFloat32(frameSize int) ([]float32, error) {
	frameSize = clampMultistreamFrameSize(frameSize, d.sampleRate)
	if !isValidLossFrameSize(frameSize, d.sampleRate) {
		return nil, fmt.Errorf("%w: %w: frameSize %d at %d Hz", ErrBadArg, ErrUnsupportedFrameSize, frameSize, d.sampleRate)
	}
	for stream, dec := range d.decoders {
		if err := dec.validatePLCState(frameSize); err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
	}
	out := make([]float32, frameSize*d.channels)
	for stream, dec := range d.decoders {
		streamPCM, err := dec.DecodePLCFloat32(frameSize)
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
		d.mapStreamFloat(out, streamPCM, stream, frameSize)
	}
	return out, nil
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
	floatPCM, err := d.DecodePLCFloat32(frameSize)
	if err != nil {
		return 0, err
	}
	float32ToInt24(pcm[:required], floatPCM)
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
	packets, duration, err := splitMultistreamPackets(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	_ = packets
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
	packets, duration, err := splitMultistreamPackets(data, d.streams, d.sampleRate)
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
	floatPCM, err := d.decodeFECPrepared(packets, frameSize)
	if err != nil {
		return 0, err
	}
	float32ToInt16(pcm[:required], floatPCM)
	return frameSize, nil
}

// DecodeFECFloat decodes recovery data for frameSize lost samples per channel,
// at most 120 ms, and returns interleaved float64 PCM. An empty packet conceals
// frameSize samples (opus_multistream_decode_native: len == 0 runs the PLC
// whatever decode_fec says).
func (d *MultistreamDecoder) DecodeFECFloat(data []byte, frameSize int) ([]float64, error) {
	pcm, err := d.DecodeFECFloat32(data, frameSize)
	return widenPCM(pcm), err
}

// DecodeFECFloat32 is DecodeFECFloat with float32 output.
func (d *MultistreamDecoder) DecodeFECFloat32(data []byte, frameSize int) ([]float32, error) {
	packets, frameSize, err := d.prepareFEC(data, frameSize)
	if err != nil {
		return nil, err
	}
	return d.decodeFECPrepared(packets, frameSize)
}

func (d *MultistreamDecoder) decodeFECPrepared(packets [][]byte, frameSize int) ([]float32, error) {
	if packets == nil {
		return d.DecodePLCFloat32(frameSize)
	}
	// Preflight every child before any decoder state advances.
	for stream, packet := range packets {
		if err := d.decoders[stream].validateFECState(packet, frameSize); err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
	}

	staged := make([]*Decoder, len(d.decoders))
	out := make([]float32, frameSize*d.channels)
	var err error
	for stream, packet := range packets {
		staged[stream], err = d.decoders[stream].stage()
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
		// staged[stream] is already a copy, so decode FEC on it in place
		// instead of through DecodeFECFloat, which would copy it again.
		var streamPCM []float32
		if len(packet) == 0 {
			streamPCM, err = staged[stream].DecodePLCFloat32(frameSize)
		} else if err = staged[stream].validateFECState(packet, frameSize); err == nil {
			streamPCM, err = staged[stream].decodeFECStaged(packet, frameSize, nil)
		}
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", stream, err)
		}
		d.mapStreamFloat(out, streamPCM, stream, frameSize)
	}
	for stream := range staged {
		d.decoders[stream].finishStage(staged[stream], true)
	}
	return out, nil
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
	floatPCM, err := d.decodeFECPrepared(packets, frameSize)
	if err != nil {
		return 0, err
	}
	float32ToInt24(pcm[:required], floatPCM)
	return frameSize, nil
}

func (d *MultistreamDecoder) mapStreamFloat(out, streamPCM []float32, stream, duration int) {
	streamChannels := d.decoders[stream].Channels()
	for outputChannel, mapped := range d.mapping {
		if mapped == 255 {
			continue
		}
		sourceStream, sourceChannel := codedChannelLocation(int(mapped), d.coupledStreams)
		if sourceStream != stream || sourceChannel >= streamChannels {
			continue
		}
		for i := 0; i < duration; i++ {
			out[i*d.channels+outputChannel] = streamPCM[i*streamChannels+sourceChannel]
		}
	}
}

// Decode24 decodes a multistream packet to signed 24-bit PCM in int32 values.
// An empty packet conceals len(pcm)/Channels() samples, like DecodePLC.
func (d *MultistreamDecoder) Decode24(data []byte, pcm []int32) (int, error) {
	if len(data) == 0 {
		// Like opus_decode24 with no packet: conceal a buffer's worth.
		return d.DecodePLC24(pcm, len(pcm)/d.channels)
	}
	duration, err := multistreamPacketDuration(data, d.streams, d.sampleRate)
	if err != nil {
		return 0, err
	}
	required := duration * d.channels
	if len(pcm) < required {
		return 0, fmt.Errorf("%w: got %d samples, need %d", ErrBufferTooSmall, len(pcm), required)
	}
	floatPCM, err := d.decodeMapped(data, false, true)
	if err != nil {
		return 0, err
	}
	float32ToInt24(pcm[:required], floatPCM)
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

func splitMultistreamPackets(data []byte, streams, sampleRate int) ([][]byte, int, error) {
	if streams < 1 {
		return nil, 0, fmt.Errorf("%w: invalid stream count %d", ErrBadArg, streams)
	}
	// Every stream takes at least a byte, so a count the data cannot hold
	// ends in an error below.
	packets := make([][]byte, 0, min(streams, len(data)))
	offset := 0
	duration := 0
	for stream := 0; stream < streams; stream++ {
		var packet []byte
		var used int
		var err error
		if stream == streams-1 {
			if offset >= len(data) {
				return nil, 0, fmt.Errorf("%w: missing stream %d", ErrInvalidPacket, stream)
			}
			// The streams decode synchronously and keep no reference, so
			// the last stream's bytes are not copied.
			packet = data[offset:len(data):len(data)]
			used = len(data) - offset
		} else {
			packet, used, err = parseSelfDelimitedPacket(data[offset:])
			if err != nil {
				return nil, 0, fmt.Errorf("stream %d: %w", stream, err)
			}
		}
		info, err := inspectPacket(packet, sampleRate)
		if err != nil {
			return nil, 0, fmt.Errorf("stream %d: %w", stream, err)
		}
		if stream == 0 {
			duration = info.totalSamples
		} else if info.totalSamples != duration {
			return nil, 0, fmt.Errorf("%w: stream %d duration %d differs from %d", ErrInvalidPacket, stream, info.totalSamples, duration)
		}
		packets = append(packets, packet)
		offset += used
	}
	if offset != len(data) {
		return nil, 0, fmt.Errorf("%w: %d trailing bytes", ErrInvalidPacket, len(data)-offset)
	}
	return packets, duration, nil
}

func multistreamPacketDuration(data []byte, streams, sampleRate int) (int, error) {
	_, duration, err := splitMultistreamPackets(data, streams, sampleRate)
	return duration, err
}

// MultistreamPacketGetNumSamples returns a multistream packet's duration in
// samples per channel. Every elementary stream must have the same duration.
func MultistreamPacketGetNumSamples(data []byte, streams, sampleRate int) (int, error) {
	return multistreamPacketDuration(data, streams, sampleRate)
}

func parseSelfDelimitedPacket(data []byte) ([]byte, int, error) {
	if len(data) < 2 {
		return nil, 0, fmt.Errorf("%w: truncated self-delimited packet", ErrInvalidPacket)
	}
	toc := data[0]
	code := int(toc & 3)
	pos := 1
	count := 1
	cbr := false
	padding := 0
	sizes := make([]int, 0, 48)

	switch code {
	case 0:
	case 1:
		count, cbr = 2, true
	case 2:
		count = 2
		n, used, err := parseOpusFrameLength(data[pos:])
		if err != nil {
			return nil, 0, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
		}
		sizes = append(sizes, n)
		pos += used
	case 3:
		if pos >= len(data) {
			return nil, 0, fmt.Errorf("%w: missing frame count", ErrInvalidPacket)
		}
		ch := data[pos]
		pos++
		count = int(ch & 0x3F)
		if count < 1 || count > 48 {
			return nil, 0, fmt.Errorf("%w: invalid frame count %d", ErrInvalidPacket, count)
		}
		if ch&0x40 != 0 {
			for {
				if pos >= len(data) {
					return nil, 0, fmt.Errorf("%w: missing padding count", ErrInvalidPacket)
				}
				p := int(data[pos])
				pos++
				remaining := len(data) - pos
				if p == 255 {
					// Check before adding so the accumulation cannot wrap a
					// 32-bit int on a long run of 0xFF bytes.
					if remaining < 254 || padding > remaining-254 {
						return nil, 0, fmt.Errorf("%w: self-delimited padding exceeds input", ErrInvalidPacket)
					}
					padding += 254
					continue
				}
				if padding > remaining || p > remaining-padding {
					return nil, 0, fmt.Errorf("%w: self-delimited padding exceeds input", ErrInvalidPacket)
				}
				padding += p
				break
			}
		}
		cbr = ch&0x80 == 0
		if !cbr {
			for i := 0; i < count-1; i++ {
				n, used, err := parseOpusFrameLength(data[pos:])
				if err != nil {
					return nil, 0, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
				}
				sizes = append(sizes, n)
				pos += used
			}
		}
	}

	last, used, err := parseOpusFrameLength(data[pos:])
	if err != nil {
		return nil, 0, fmt.Errorf("%w: missing self-delimited length: %v", ErrInvalidPacket, err)
	}
	pos += used
	if last > MaxFrameBytes {
		return nil, 0, fmt.Errorf("%w: frame length %d", ErrInvalidPacket, last)
	}
	if cbr {
		sizes = sizes[:0]
		for i := 0; i < count; i++ {
			sizes = append(sizes, last)
		}
	} else {
		sizes = append(sizes, last)
	}
	if len(sizes) != count {
		return nil, 0, fmt.Errorf("%w: got %d frame sizes for %d frames", ErrInvalidPacket, len(sizes), count)
	}
	payloadBytes := 0
	for _, size := range sizes {
		if size < 0 || size > MaxFrameBytes {
			return nil, 0, fmt.Errorf("%w: invalid frame length %d", ErrInvalidPacket, size)
		}
		payloadBytes += size
	}
	if padding > len(data)-pos || payloadBytes > len(data)-pos-padding {
		return nil, 0, fmt.Errorf("%w: self-delimited packet exceeds input", ErrInvalidPacket)
	}
	consumed := pos + padding + payloadBytes
	frames := make([][]byte, count)
	framePos := pos
	for i, size := range sizes {
		frames[i] = data[framePos : framePos+size]
		framePos += size
	}
	vbr := !cbr
	if count == 1 {
		vbr = false
	}
	payload, canonicalCode, err := packOpusFrames(frames, vbr)
	if err != nil {
		return nil, 0, err
	}
	packet := make([]byte, 1, 1+len(payload))
	packet[0] = toc&0xFC | byte(canonicalCode)
	packet = append(packet, payload...)
	return packet, consumed, nil
}

// clampMultistreamFrameSize is opus_multistream_decode_native's
// frame_size = IMIN(frame_size, Fs/25*3): one multistream or projection
// call produces at most 120 ms (single-stream concealment has no such
// limit).
func clampMultistreamFrameSize(frameSize, sampleRate int) int {
	return min(frameSize, sampleRate/25*3)
}
