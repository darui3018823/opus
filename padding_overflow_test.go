package opus

import (
	"errors"
	"testing"
)

// TestPaddingCountOverflow32Bit feeds a padding-count run whose accumulated
// length wraps a 32-bit int. The run must be rejected before the addition or
// the slice derived from it can wrap, on every architecture.
func TestPaddingCountOverflow32Bit(t *testing.T) {
	const ffCount = 8_500_000 // 254*ffCount exceeds math.MaxInt32
	packet := make([]byte, 2+ffCount+2)
	packet[0] = 0x03 // code 3, SILK-only NB 10 ms
	packet[1] = 0x41 // one frame, padding flag, CBR
	for i := 2; i < 2+ffCount; i++ {
		packet[i] = 0xFF
	}
	// The first zero ends the padding-count run; the second is the
	// self-delimited length byte of a multistream packet.

	if _, err := InspectPacket(packet, SampleRate48kHz); !errors.Is(err, ErrInvalidPacket) {
		t.Errorf("InspectPacket: got %v, want ErrInvalidPacket", err)
	}
	if _, err := MultistreamPacketGetNumSamples(packet, 2, SampleRate48kHz); !errors.Is(err, ErrInvalidPacket) {
		t.Errorf("MultistreamPacketGetNumSamples: got %v, want ErrInvalidPacket", err)
	}
	if _, err := PacketPad(packet, len(packet)+1); !errors.Is(err, ErrInvalidPacket) {
		t.Errorf("PacketPad: got %v, want ErrInvalidPacket", err)
	}
	if _, err := MultistreamPacketPad(packet, 2, len(packet)+1); !errors.Is(err, ErrInvalidPacket) {
		t.Errorf("MultistreamPacketPad: got %v, want ErrInvalidPacket", err)
	}
}
