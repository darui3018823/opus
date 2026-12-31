package opus

import (
	"fmt"

	framing "github.com/darui3018823/opus/internal"
	"github.com/darui3018823/opus/internal/celt"
	"github.com/darui3018823/opus/internal/kernels"
)

// msMappingType is libopus's MappingType: how opus_multistream_encode_native
// allocates the rate and configures the elementary streams.
type msMappingType int

const (
	// msMappingNone is opus_multistream_encoder_create, mapping families 0
	// and 255, family 1 with one or two channels, and the projection
	// encoder.
	msMappingNone msMappingType = iota
	// msMappingSurround is mapping family 1 with more than two channels.
	msMappingSurround
	// msMappingAmbisonics is mapping family 2.
	msMappingAmbisonics
)

// msFrameTmp is MS_FRAME_TMP, the largest elementary packet (6 x 20 ms).
const msFrameTmp = 6*1275 + 12

// SetModePolicy selects the automatic decision policy of every elementary
// encoder and of the multistream layer. Under ModePolicyLibopus the packets
// follow libopus 1.6.1's opus_multistream_encode_native: its rate
// allocation between the streams, the per-stream packet budget, and the
// self-delimited framing of the repacketizer.
//
// Call it before the first Encode. Changing the policy after encoding has
// started resets the stream state as Reset does (every setting is kept).
// An unknown policy returns ErrBadArg and leaves the encoder unchanged.
func (e *MultistreamEncoder) SetModePolicy(policy ModePolicy) error {
	switch policy {
	case ModePolicyLegacy, ModePolicyLibopus:
	default:
		return fmt.Errorf("%w: unsupported mode policy %d", ErrBadArg, policy)
	}
	libopus := policy == ModePolicyLibopus
	if libopus == e.libopusPolicy {
		return nil
	}
	started := false
	for _, enc := range e.encoders {
		started = started || enc.streamStarted
	}
	for _, enc := range e.encoders {
		if err := enc.SetModePolicy(policy); err != nil {
			return err
		}
	}
	e.libopusPolicy = libopus
	if e.policyChanged != nil {
		e.policyChanged()
	}
	if started {
		return e.Reset()
	}
	return nil
}

// ModePolicy reports the automatic decision policy.
func (e *MultistreamEncoder) ModePolicy() ModePolicy {
	if e.libopusPolicy {
		return ModePolicyLibopus
	}
	return ModePolicyLegacy
}

// libopusRateAllocation is rate_allocation: surround_rate_allocation (also
// used without a surround layout, with no LFE) or
// ambisonics_rate_allocation, each rate at least 500 b/s. It returns the
// rates and their sum.
func (e *MultistreamEncoder) libopusRateAllocation(frameSize int) ([]int, int) {
	if len(e.rates) != e.streams {
		e.rates = make([]int, e.streams)
	}
	rates := e.rates
	fs := e.sampleRate
	if e.mappingType == msMappingAmbisonics {
		var total int
		switch e.bitrate {
		case BitrateAuto:
			total = (e.coupledStreams+e.streams)*(fs+60*fs/frameSize) + e.streams*15000
		case BitrateMax:
			total = (e.streams + e.coupledStreams) * 750000
		default:
			total = e.bitrate
		}
		for i := range rates {
			rates[i] = total / e.streams
		}
	} else {
		nbLFE := 0
		if e.lfeStream >= 0 {
			nbLFE = 1
		}
		nbCoupled := e.coupledStreams
		nbUncoupled := e.streams - nbCoupled - nbLFE
		nbNormal := 2*nbCoupled + nbUncoupled
		channelOffset := 40 * max(50, fs/frameSize)
		var bitrate int
		switch e.bitrate {
		case BitrateAuto:
			bitrate = nbNormal*(channelOffset+fs+10000) + 8000*nbLFE
		case BitrateMax:
			bitrate = nbNormal*750000 + nbLFE*128000
		default:
			bitrate = e.bitrate
		}
		lfeOffset := min(bitrate/20, 3000) + 15*max(50, fs/frameSize)
		streamOffset := (bitrate - channelOffset*nbNormal - lfeOffset*nbLFE) / nbNormal / 2
		streamOffset = max(0, min(20000, streamOffset))
		const coupledRatio, lfeRatio = 512, 32
		total := (nbUncoupled << 8) + coupledRatio*nbCoupled + nbLFE*lfeRatio
		channelRate := int(256 * int64(bitrate-lfeOffset*nbLFE-streamOffset*(nbCoupled+nbUncoupled)-channelOffset*nbNormal) / int64(total))
		for i := range rates {
			switch {
			case i < e.coupledStreams:
				rates[i] = 2*channelOffset + max(0, streamOffset+(channelRate*coupledRatio>>8))
			case i != e.lfeStream:
				rates[i] = channelOffset + max(0, streamOffset+channelRate)
			default:
				rates[i] = max(0, lfeOffset+(channelRate*lfeRatio>>8))
			}
		}
	}
	sum := 0
	for i := range rates {
		rates[i] = max(rates[i], 500)
		sum += rates[i]
	}
	return rates, sum
}

// encodeLibopus is opus_multistream_encode_native. callerPCM holds the
// caller's callerFrameSize samples per channel (analysis_pcm and
// analysis_frame_size), of which the first frameSize are coded. lsbDepth
// is the input's depth (16 for int16, 24 otherwise). mixed, when not nil,
// holds the frameSize samples of every channel to code, one channel after the
// other, in place of callerPCM, which then only feeds the elementary
// encoders' tonality analysis (the projection encoder's unmixed channels).
func (e *MultistreamEncoder) encodeLibopus(callerPCM []float64, callerFrameSize, frameSize, lsbDepth int, integerInput bool, mixed []float32) ([]byte, error) {
	fs := e.sampleRate
	pcm := callerPCM[:frameSize*e.channels]
	separateAnalysis := mixed != nil || callerFrameSize > frameSize
	vbr := e.encoders[0].rateMode != celt.RateModeCBR
	smallest := e.streams*2 - 1
	if fs/frameSize == 10 {
		smallest += e.streams
	}
	// max_data_bytes is the caller's output buffer (MaxPacketSize).
	maxDataBytes := e.MaxPacketSize()
	if maxDataBytes < smallest {
		return nil, fmt.Errorf("%w: %d bytes for %d streams", ErrBufferTooSmall, maxDataBytes, e.streams)
	}
	var commit func()
	// No surround analysis without the CELT layer (RESTRICTED_SILK).
	if e.beforeEncodeFloat != nil && e.encoders[0].application != ApplicationRestrictedSILK {
		var err error
		commit, err = e.beforeEncodeFloat(pcm, frameSize)
		if err != nil {
			return nil, err
		}
	}
	rates, rateSum := e.libopusRateAllocation(frameSize)
	if !vbr {
		switch e.bitrate {
		case BitrateAuto:
			maxDataBytes = min(maxDataBytes, (bitrateToBits(rateSum, fs, frameSize)+4)/8)
		case BitrateMax:
		default:
			maxDataBytes = min(maxDataBytes, max(smallest, (bitrateToBits(e.bitrate, fs, frameSize)+4)/8))
		}
	}
	for s, enc := range e.encoders {
		enc.setLibopusBitrate(rates[s])
		switch e.mappingType {
		case msMappingSurround:
			equivRate := e.bitrate
			if frameSize*50 < fs {
				equivRate -= 60 * (fs/frameSize - 50) * e.channels
			}
			switch {
			case equivRate > 10000*e.channels:
				enc.forcedBandwidth = BandwidthFullband
			case equivRate > 7000*e.channels:
				enc.forcedBandwidth = BandwidthSuperWideband
			case equivRate > 5000*e.channels:
				enc.forcedBandwidth = BandwidthWideband
			default:
				enc.forcedBandwidth = BandwidthNarrowband
			}
			if s < e.coupledStreams {
				// To preserve the spatial image, force stereo CELT on
				// coupled streams.
				enc.libopusForcedMode = framing.ModeCELTOnly
				enc.forceChannels = ChannelsStereo
			}
		case msMappingAmbisonics:
			enc.libopusForcedMode = framing.ModeCELTOnly
		}
	}

	out := e.packetBuf[:0]
	last := e.streams - 1
	for s, enc := range e.encoders {
		streamChannels := enc.Channels()
		streamPCM := e.streamScratch(s, frameSize*streamChannels)
		left, right, err := e.streamInputs(s)
		if err != nil {
			return nil, err
		}
		if mixed == nil {
			gatherPCM(streamPCM, pcm, e.channels, left, right)
		} else {
			e.gatherPlanes(streamPCM, mixed, frameSize, left, right)
		}
		var streamAnalysis []float64
		if separateAnalysis {
			streamAnalysis = e.analysisScratch(s, callerFrameSize*streamChannels)
			gatherPCM(streamAnalysis, callerPCM, e.channels, left, right)
		}
		// Number of bytes left (+ToC); reserve one byte for the last stream
		// and two for the others.
		currMax := maxDataBytes - len(out)
		currMax -= max(0, 2*(e.streams-s-1)-1)
		// For 100 ms, reserve an extra byte per stream for the ToC.
		if fs/frameSize == 10 {
			currMax -= e.streams - s - 1
		}
		currMax = min(currMax, msFrameTmp)
		// The repacketizer adds one or two bytes for self-delimited frames.
		if s != last {
			if currMax > 253 {
				currMax -= 2
			} else {
				currMax--
			}
		}
		if !vbr && s == last {
			enc.setLibopusBitrate(bitsToBitrate(currMax*8, fs, frameSize))
		}
		enc.outDataBytes = currMax
		enc.inputLSBDepth, enc.inputIntegerAPI = lsbDepth, integerInput
		if streamAnalysis != nil {
			enc.callerPCM, enc.callerFrameSize = streamAnalysis, callerFrameSize
		}
		packet, err := enc.encodeFloat(streamPCM, frameSize)
		enc.outDataBytes = 0
		enc.callerPCM, enc.callerFrameSize = nil, 0
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", s, err)
		}
		out, err = appendRepacketized(out, packet, s != last, !vbr && s == last, maxDataBytes-len(out))
		if err != nil {
			return nil, fmt.Errorf("stream %d: %w", s, err)
		}
	}
	e.packetBuf = out
	if commit != nil {
		commit()
	}
	return append([]byte(nil), out...), nil
}

// streamInputs returns the input channels stream codes; right is -1 for a
// mono stream.
func (e *MultistreamEncoder) streamInputs(stream int) (left, right int, err error) {
	first, last := stream+e.coupledStreams, stream+e.coupledStreams
	if stream < e.coupledStreams {
		first, last = 2*stream, 2*stream+1
	}
	inputs := [2]int{-1, -1}
	for coded := first; coded <= last; coded++ {
		input := findMappedChannel(e.mapping, byte(coded))
		if input < 0 {
			return 0, 0, fmt.Errorf("%w: coded channel %d is unmapped", ErrInvalidState, coded)
		}
		inputs[coded-first] = input
	}
	return inputs[0], inputs[1], nil
}

// gatherPlanes is gatherPCM for planar input of frames samples per channel.
func (e *MultistreamEncoder) gatherPlanes(dst []float64, planes []float32, frames, left, right int) {
	l := planes[left*frames:][:frames]
	if right < 0 {
		kernels.Float32sToFloat64s(dst, l)
		return
	}
	r := planes[right*frames:][:frames]
	dst = dst[:2*len(l)]
	for i, v := range l {
		dst[2*i], dst[2*i+1] = float64(v), float64(r[i])
	}
}

// appendRepacketized is opus_repacketizer_cat followed by
// opus_repacketizer_out_range_impl over all frames of packet (no
// extensions), appended to dst: the frames are reframed (dropping the
// packet's padding), self-delimited when selfDelimited, and padded to maxLen
// when pad.
func appendRepacketized(dst, packet []byte, selfDelimited, pad bool, maxLen int) ([]byte, error) {
	if _, err := inspectPacket(packet, SampleRate48kHz); err != nil {
		return nil, err
	}
	toc := packet[0] & 0xfc
	var frameBuf [maxPacketFrames][]byte
	frames, err := splitOpusFramesInto(frameBuf[:0], packet[1:], int(packet[0]&3))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPacket, err)
	}
	count := len(frames)
	sizeLen := func(n int) int {
		if n >= 252 {
			return 2
		}
		return 1
	}
	lastLen := len(frames[count-1])
	vbr := false
	payload := 0
	sizes := 0 // bytes of the sizes of all frames but the last
	for i, f := range frames {
		vbr = vbr || len(f) != len(frames[0])
		payload += len(f)
		if i < count-1 {
			sizes += sizeLen(len(f))
		}
	}
	delimiter := 0
	if selfDelimited {
		delimiter = sizeLen(lastLen)
	}

	totSize := delimiter + 1 + payload
	if count == 2 && vbr {
		totSize += sizes
	}
	switch {
	case count > 2 || (pad && totSize < maxLen):
		// Code 3.
		totSize = delimiter + 2 + payload
		flags := byte(count)
		if vbr {
			totSize += sizes
			flags |= 0x80
		}
		if totSize > maxLen {
			return nil, ErrBufferTooSmall
		}
		padAmount := 0
		if pad {
			padAmount = maxLen - totSize
		}
		if padAmount != 0 {
			flags |= 0x40
		}
		dst = append(dst, toc|3, flags)
		if padAmount != 0 {
			nb255 := (padAmount - 1) / 255
			for i := 0; i < nb255; i++ {
				dst = append(dst, 255)
			}
			dst = append(dst, byte(padAmount-255*nb255-1))
			padAmount -= nb255 + 1
		}
		if vbr {
			for _, f := range frames[:count-1] {
				dst = appendOpusFrameLength(dst, len(f))
			}
		}
		if selfDelimited {
			dst = appendOpusFrameLength(dst, lastLen)
		}
		for _, f := range frames {
			dst = append(dst, f...)
		}
		// Without extensions the padding is filled with zeros.
		for ; padAmount > 0; padAmount-- {
			dst = append(dst, 0)
		}
		return dst, nil
	case totSize > maxLen:
		return nil, ErrBufferTooSmall
	case count == 1:
		dst = append(dst, toc)
	case !vbr:
		dst = append(dst, toc|1)
	default:
		dst = appendOpusFrameLength(append(dst, toc|2), len(frames[0]))
	}
	if selfDelimited {
		dst = appendOpusFrameLength(dst, lastLen)
	}
	for _, f := range frames {
		dst = append(dst, f...)
	}
	return dst, nil
}
