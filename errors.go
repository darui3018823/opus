package opus

import "errors"

// Common Opus sentinel errors. Public methods may wrap these with additional
// context; use errors.Is rather than direct equality when inspecting errors.
var (
	// ErrBadArg indicates that one or more arguments are invalid.
	ErrBadArg = errors.New("opus: bad argument")

	// ErrBufferTooSmall indicates that the provided buffer is too small.
	ErrBufferTooSmall = errors.New("opus: buffer too small")

	// ErrInternalError is libopus's OPUS_INTERNAL_ERROR, returned for example
	// for a CELT or hybrid frame that reads past the end of its packet.
	ErrInternalError = errors.New("opus: internal error")

	// ErrInvalidPacket indicates the packet is invalid or corrupted.
	ErrInvalidPacket = errors.New("opus: invalid packet")

	// ErrUnimplemented indicates an unsupported request, such as an unknown
	// channel mapping family or Decoder.DecodeFEC on a CELT-only packet.
	ErrUnimplemented = errors.New("opus: unimplemented")

	// ErrInvalidState indicates the encoder/decoder is in an invalid state.
	ErrInvalidState = errors.New("opus: invalid state")

	// ErrAllocFail is libopus's OPUS_ALLOC_FAIL. NewProjectionEncoder returns
	// it for layouts without a predefined matrix, as libopus does; it does not
	// report memory exhaustion.
	ErrAllocFail = errors.New("opus: allocation failed")

	// ErrUnsupportedSampleRate indicates the sample rate is not supported.
	ErrUnsupportedSampleRate = errors.New("opus: unsupported sample rate")

	// ErrUnsupportedChannels indicates the channel count is not supported.
	ErrUnsupportedChannels = errors.New("opus: unsupported number of channels")

	// ErrUnsupportedFrameSize indicates the frame size is not supported.
	// Invalid frame-size arguments also wrap ErrBadArg (libopus
	// OPUS_BAD_ARG).
	ErrUnsupportedFrameSize = errors.New("opus: unsupported frame size")

	// ErrUnsupportedBandwidth indicates the bandwidth is not supported.
	ErrUnsupportedBandwidth = errors.New("opus: unsupported bandwidth")
)
