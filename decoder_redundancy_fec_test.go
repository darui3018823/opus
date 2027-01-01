package opus

import (
	"math"
	"testing"
)

// redundancySwitchPackets encodes a stream that switches from SILK-only
// to CELT and returns its packets and the index of the first CELT-only one.
// The packet before it ends with a redundant CELT frame.
func redundancySwitchPackets(t testing.TB, rate int) (packets [][]byte, first int) {
	t.Helper()
	enc, err := NewEncoder(rate, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	frameSize := rate / 50
	first = -1
	for p := 0; p < 12; p++ {
		bitrate := 20000
		if p >= 6 {
			bitrate = 128000
			enc.SetSignalType(SignalMusic)
		}
		if err := enc.SetBitrate(bitrate); err != nil {
			t.Fatal(err)
		}
		pcm := make([]float64, frameSize)
		for i := range pcm {
			at := float64(p*frameSize+i) / float64(rate)
			pcm[i] = .5*math.Sin(2*math.Pi*190*at) + .2*math.Sin(2*math.Pi*1710*at)
		}
		packet, err := enc.EncodeFloat(pcm, frameSize)
		if err != nil {
			t.Fatal(err)
		}
		if mode, err := PacketGetMode(packet); err != nil {
			t.Fatal(err)
		} else if first < 0 && mode == ModeCELTOnly {
			first = p
		}
		packets = append(packets, packet)
	}
	if first < 1 || first+1 >= len(packets) {
		t.Fatalf("first CELT-only packet is %d", first)
	}
	if mode, err := PacketGetMode(packets[first-1]); err != nil || mode != ModeSILKOnly {
		t.Fatalf("mode before the switch = (%d, %v), want SILK-only", mode, err)
	}
	return packets, first
}

// TestDecodeFECAfterRedundantFrame loses the packet after a trailing
// redundant CELT frame. The next packet carries no FEC data, so recovery is
// the same concealment as DecodePLC, from the redundant frame's decoder.
func TestDecodeFECAfterRedundantFrame(t *testing.T) {
	const rate = 16000
	packets, first := redundancySwitchPackets(t, rate)
	fec, err := NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	plc, err := NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	same := func(what string, a, b []float32) {
		t.Helper()
		if len(a) != len(b) {
			t.Fatalf("%s: %d samples, want %d", what, len(a), len(b))
		}
		for i := range a {
			if math.Float32bits(a[i]) != math.Float32bits(b[i]) {
				t.Fatalf("%s: sample %d = %g, want %g", what, i, a[i], b[i])
			}
		}
	}
	decode := func(p int) {
		t.Helper()
		a, err := fec.DecodeFloat32(packets[p])
		if err != nil {
			t.Fatal(err)
		}
		b, err := plc.DecodeFloat32(packets[p])
		if err != nil {
			t.Fatal(err)
		}
		same("packet", a, b)
	}
	for p := 0; p < first; p++ {
		decode(p)
	}
	if !fec.prevRedundancy {
		t.Fatal("the packet before the switch has no trailing redundancy")
	}
	got, err := fec.DecodeFECFloat32(packets[first+1], rate/50)
	if err != nil {
		t.Fatalf("DecodeFECFloat32: %v", err)
	}
	want, err := plc.DecodePLCFloat32(rate / 50)
	if err != nil {
		t.Fatal(err)
	}
	same("concealment", got, want)
	for p := first + 1; p < len(packets); p++ {
		decode(p)
	}
}
