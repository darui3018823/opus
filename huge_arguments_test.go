package opus

import (
	"bytes"
	"errors"
	"math"
	"runtime"
	"testing"
)

// TestHugeSizeArguments checks that sizes a packet cannot have give an error
// instead of a panic or an allocation of that size.
func TestHugeSizeArguments(t *testing.T) {
	enc, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enc.Encode(make([]int16, 960), 960)
	if err != nil {
		t.Fatal(err)
	}
	for _, streams := range []int{len(packet) + 1, 1 << 24, math.MaxInt32, math.MaxInt} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		_, err := MultistreamPacketGetNumSamples(packet, streams, 48000)
		runtime.ReadMemStats(&after)
		if !errors.Is(err, ErrInvalidPacket) {
			t.Errorf("%d streams: %v, want ErrInvalidPacket", streams, err)
		}
		// Other tests may allocate too, but not hundreds of megabytes.
		if n := after.TotalAlloc - before.TotalAlloc; n > 64<<20 {
			t.Errorf("%d streams: allocated %d bytes for a packet of %d", streams, n, len(packet))
		}
	}
	if math.MaxInt > math.MaxInt32 {
		tooLong := math.MaxInt32
		tooLong++
		for _, n := range []int{tooLong, math.MaxInt} {
			if _, err := PacketPad(packet, n); !errors.Is(err, ErrBadArg) {
				t.Errorf("PacketPad to %d: %v, want ErrBadArg", n, err)
			}
			if _, err := MultistreamPacketPad(packet, 1, n); !errors.Is(err, ErrBadArg) {
				t.Errorf("MultistreamPacketPad to %d: %v, want ErrBadArg", n, err)
			}
		}
	}
}

// TestPacketPadLarge checks a padding much larger than the first allocation.
func TestPacketPadLarge(t *testing.T) {
	enc, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enc.Encode(make([]int16, 960), 960)
	if err != nil {
		t.Fatal(err)
	}
	const size = 1 << 20
	padded, err := PacketPad(packet, size)
	if err != nil {
		t.Fatal(err)
	}
	if len(padded) != size {
		t.Fatalf("padded to %d bytes, want %d", len(padded), size)
	}
	back, err := PacketUnpad(padded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back, packet) {
		t.Fatal("unpadding does not restore the packet")
	}
}
