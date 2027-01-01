package opus

import (
	"slices"
	"testing"
)

func lossTestPackets(t *testing.T) [][]byte {
	t.Helper()
	wl := perfWorkload{channels: 2, app: ApplicationVOIP, bitrate: 32000, signal: SignalVoice, gen: perfSpeechFrame}
	enc, err := NewEncoder(48000, wl.channels, wl.app)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBitrate(wl.bitrate); err != nil {
		t.Fatal(err)
	}
	enc.SetSignalType(wl.signal)
	enc.SetInbandFEC(true)
	enc.SetPacketLossPerc(25)
	var packets [][]byte
	for _, frame := range perfInputFrames(wl) {
		packet, err := enc.EncodeFloat(frame, 960)
		if err != nil {
			t.Fatal(err)
		}
		packets = append(packets, slices.Clone(packet))
	}
	return packets
}

// TestLossDecodingReusesBuffers bounds the allocations of the int16 loss
// decoding once its buffers exist.
func TestLossDecodingReusesBuffers(t *testing.T) {
	packets := lossTestPackets(t)
	dec, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, 960*2)
	i := 0
	round := func() {
		if _, err := dec.Decode(packets[i%len(packets)], pcm); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodePLC(pcm, 960); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeFEC(packets[(i+2)%len(packets)], pcm); err != nil {
			t.Fatal(err)
		}
		i += 3
	}
	for range 20 {
		round()
	}
	if allocs := testing.AllocsPerRun(50, round); allocs > 6 {
		t.Errorf("decode, PLC and FEC make %v allocations, want at most 6", allocs)
	}
}

// TestLossDecodingReturnsOwnedSlices checks that later calls leave the slices
// returned by the float methods alone.
func TestLossDecodingReturnsOwnedSlices(t *testing.T) {
	packets := lossTestPackets(t)
	dec, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, 960*2)
	var got, want [][]float32
	for i := 0; i+2 < 60; i += 3 {
		if _, err := dec.Decode(packets[i], pcm); err != nil {
			t.Fatal(err)
		}
		concealed, err := dec.DecodePLCFloat32(960)
		if err != nil {
			t.Fatal(err)
		}
		recovered, err := dec.DecodeFECFloat32(packets[i+2], 960)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, concealed, recovered)
		want = append(want, slices.Clone(concealed), slices.Clone(recovered))
		if _, err := dec.DecodePLC(pcm, 960); err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeFEC(packets[i+2], pcm); err != nil {
			t.Fatal(err)
		}
	}
	for i := range got {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("result %d changed after it was returned", i)
		}
	}
}
