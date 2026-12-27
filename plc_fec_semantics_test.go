package opus

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestDecodePLCBeforeFirstPacket(t *testing.T) {
	for _, rate := range []int{8000, 12000, 16000, 24000, 48000} {
		dec, err := NewDecoder(rate, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, quanta := range []int{1, 3, 5, 12, 48} {
			frameSize := quanta * rate / 400
			pcm := make([]int16, frameSize*2)
			n, err := dec.DecodePLC(pcm, frameSize)
			if err != nil || n != frameSize {
				t.Fatalf("rate=%d quanta=%d: DecodePLC=(%d,%v)", rate, quanta, n, err)
			}
			for i, sample := range pcm {
				if sample != 0 {
					t.Fatalf("rate=%d quanta=%d: pcm[%d]=%d, want zero", rate, quanta, i, sample)
				}
			}
			if dec.FinalRange() != 0 || dec.GetLastPacketDuration() != frameSize {
				t.Fatalf("rate=%d quanta=%d: range=%08x duration=%d", rate, quanta, dec.FinalRange(), dec.GetLastPacketDuration())
			}
		}
	}
}

func TestDecodePLCFrameSizeSet(t *testing.T) {
	const rate = 48000
	enc, err := NewEncoder(rate, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	packet, err := enc.Encode(make([]int16, 960), 960)
	if err != nil {
		t.Fatal(err)
	}
	for quanta := 1; quanta <= 48; quanta++ {
		dec, err := NewDecoder(rate, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dec.Decode(packet, make([]int16, 960)); err != nil {
			t.Fatal(err)
		}
		frameSize := quanta * rate / 400
		if n, err := dec.DecodePLC(make([]int16, frameSize), frameSize); err != nil || n != frameSize {
			t.Fatalf("quanta=%d: DecodePLC=(%d,%v), want (%d,nil)", quanta, n, err, frameSize)
		}
		if dec.FinalRange() != 0 {
			t.Fatalf("quanta=%d: FinalRange=%08x, want 0", quanta, dec.FinalRange())
		}
	}
}

func TestDecoderLossPCMVariants(t *testing.T) {
	const (
		rate      = 48000
		frameSize = 360 // 7.5 ms, intentionally not a packet duration.
	)
	intDec, _ := NewDecoder(rate, 1)
	floatDec, _ := NewDecoder(rate, 1)
	float32Dec, _ := NewDecoder(rate, 1)
	int24Dec, _ := NewDecoder(rate, 1)

	i16 := make([]int16, frameSize)
	i24 := make([]int32, frameSize)
	if _, err := intDec.DecodePLC(i16, frameSize); err != nil {
		t.Fatal(err)
	}
	f64, err := floatDec.DecodePLCFloat(frameSize)
	if err != nil {
		t.Fatal(err)
	}
	f32, err := float32Dec.DecodePLCFloat32(frameSize)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := int24Dec.DecodePLC24(i24, frameSize); err != nil {
		t.Fatal(err)
	}
	for i := range i16 {
		if i16[i] != 0 || i24[i] != 0 || f64[i] != 0 || f32[i] != 0 {
			t.Fatalf("sample %d differs: %d %d %g %g", i, i16[i], i24[i], f64[i], f32[i])
		}
	}

	for _, bad := range []int{0, rate/400 + 1} {
		if _, err := intDec.DecodePLC(make([]int16, frameSize), bad); !errors.Is(err, ErrUnsupportedFrameSize) {
			t.Fatalf("frameSize=%d error=%v, want ErrUnsupportedFrameSize", bad, err)
		}
	}
	// Like opus_decode_native, concealment longer than 120 ms is accepted
	// and produced in calls of at most 120 ms.
	long := rate*120/1000 + rate/400
	if n, err := intDec.DecodePLC(make([]int16, long), long); err != nil || n != long {
		t.Fatalf("frameSize=%d: n=%d error=%v, want %d samples", long, n, err, long)
	}
}

func TestDecodeFECPackedUsesFirstOpusFrame(t *testing.T) {
	const (
		rate      = 16000
		frameSize = 320
		lost      = 4
	)
	packets := makeFECPackets(t, rate, frameSize, 8)
	carrier := packets[lost+1]
	if has, err := PacketHasLBRR(carrier); err != nil || !has {
		t.Fatalf("carrier LBRR=(%v,%v), want true", has, err)
	}
	rp := NewRepacketizer()
	if err := rp.Cat(carrier); err != nil {
		t.Fatal(err)
	}
	if err := rp.Cat(packets[lost+2]); err != nil {
		t.Fatal(err)
	}
	packed, err := rp.Out()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := PacketGetNumFrames(packed); err != nil || n != 2 {
		t.Fatalf("packed frame count=(%d,%v), want 2", n, err)
	}

	single := primedLossDecoder(t, rate, packets[:lost])
	combined := primedLossDecoder(t, rate, packets[:lost])
	want, err := single.DecodeFECFloat(carrier, frameSize)
	if err != nil {
		t.Fatal(err)
	}
	got, err := combined.DecodeFECFloat(packed, frameSize)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("packed FEC differs from its first Opus frame")
	}
	if combined.FinalRange() != single.FinalRange() {
		t.Fatalf("packed range=%08x, single=%08x", combined.FinalRange(), single.FinalRange())
	}

	legacy := primedLossDecoder(t, rate, packets[:lost])
	legacyPCM := make([]int16, 2*frameSize)
	if n, err := legacy.DecodeFEC(packed, legacyPCM); err != nil || n != 2*frameSize {
		t.Fatalf("legacy packed DecodeFEC=(%d,%v), want (%d,nil)", n, err, 2*frameSize)
	}
}

func TestDecodeFECExplicitDurationPrependsPLC(t *testing.T) {
	const (
		rate      = 16000
		frameSize = 320
		lost      = 4
	)
	packets := makeFECPackets(t, rate, frameSize, 8)
	combined := primedLossDecoder(t, rate, packets[:lost])
	manual := primedLossDecoder(t, rate, packets[:lost])

	got, err := combined.DecodeFECFloat(packets[lost+1], 2*frameSize)
	if err != nil {
		t.Fatal(err)
	}
	prefix, err := manual.DecodePLCFloat(frameSize)
	if err != nil {
		t.Fatal(err)
	}
	suffix, err := manual.DecodeFECFloat(packets[lost+1], frameSize)
	if err != nil {
		t.Fatal(err)
	}
	want := append(append([]float64(nil), prefix...), suffix...)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("explicit longer loss does not equal PLC prefix plus FEC suffix")
	}
	if combined.GetLastPacketDuration() != 2*frameSize {
		t.Fatalf("last duration=%d, want %d", combined.GetLastPacketDuration(), 2*frameSize)
	}
}

func TestDecodeFECPackedErrorPreservesState(t *testing.T) {
	const (
		rate      = 16000
		frameSize = 320
		lost      = 4
	)
	packets := makeFECPackets(t, rate, frameSize, 8)
	rp := NewRepacketizer()
	if err := rp.Cat(packets[lost+1]); err != nil {
		t.Fatal(err)
	}
	if err := rp.Cat(packets[lost+2]); err != nil {
		t.Fatal(err)
	}
	packed, err := rp.Out()
	if err != nil {
		t.Fatal(err)
	}
	// Force code 2 with a first-frame length that cannot fit in the packet.
	// Truncating the tail is insufficient because RFC packet padding is allowed
	// to shrink without changing the encoded frames.
	corrupt := []byte{packed[0]&^0x03 | 0x02, 252}

	candidate := primedLossDecoder(t, rate, packets[:lost])
	control := primedLossDecoder(t, rate, packets[:lost])
	dst := make([]int16, 2*frameSize)
	for i := range dst {
		dst[i] = 1234
	}
	if _, err := candidate.DecodeFECWithDuration(corrupt, dst, 2*frameSize); err == nil {
		t.Fatal("corrupt packed FEC unexpectedly succeeded")
	}
	for i, sample := range dst {
		if sample != 1234 {
			t.Fatalf("error modified destination[%d]=%d", i, sample)
		}
	}
	got, err := candidate.DecodePLCFloat(frameSize)
	if err != nil {
		t.Fatal(err)
	}
	want, err := control.DecodePLCFloat(frameSize)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("corrupt packed FEC advanced decoder state")
	}
	if candidate.FinalRange() != control.FinalRange() || candidate.Pitch() != control.Pitch() ||
		candidate.Bandwidth() != control.Bandwidth() || candidate.GetLastPacketDuration() != control.GetLastPacketDuration() {
		t.Fatal("corrupt packed FEC changed observable decoder state")
	}
}

func makeFECPackets(t *testing.T, rate, frameSize, count int) [][]byte {
	t.Helper()
	enc, err := NewEncoder(rate, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBitrate(24000); err != nil {
		t.Fatal(err)
	}
	enc.SetInbandFEC(true)
	enc.SetPacketLossPerc(20)
	packets := make([][]byte, count)
	for i := range packets {
		packets[i], err = enc.EncodeFloat(strictSpeechLikeFrame(rate, 1, i*frameSize, frameSize), frameSize)
		if err != nil {
			t.Fatalf("encode packet %d: %v", i, err)
		}
	}
	return packets
}

func primedLossDecoder(t *testing.T, rate int, packets [][]byte) *Decoder {
	t.Helper()
	dec, err := NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	for i, packet := range packets {
		if _, err := dec.DecodeFloat(packet); err != nil {
			t.Fatalf("prime packet %d: %v", i, err)
		}
	}
	return dec
}

func TestDecodeEmptyPacketConceals(t *testing.T) {
	const (
		rate      = 16000
		frameSize = 320
	)
	packets := makeFECPackets(t, rate, frameSize, 4)
	viaDecode := primedLossDecoder(t, rate, packets)
	viaPLC := primedLossDecoder(t, rate, packets)
	for _, size := range []int{frameSize, 2 * frameSize, frameSize / 4} {
		got := make([]int16, size)
		want := make([]int16, size)
		n, err := viaDecode.Decode(nil, got)
		if err != nil || n != size {
			t.Fatalf("size %d: Decode(nil)=(%d,%v)", size, n, err)
		}
		if _, err := viaPLC.DecodePLC(want, size); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("size %d: empty-packet decode differs from DecodePLC", size)
		}
	}
	got24 := make([]int32, frameSize)
	want24 := make([]int32, frameSize)
	if n, err := viaDecode.Decode24([]byte{}, got24); err != nil || n != frameSize {
		t.Fatalf("Decode24(empty)=(%d,%v)", n, err)
	}
	if _, err := viaPLC.DecodePLC24(want24, frameSize); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got24, want24) {
		t.Fatal("empty-packet Decode24 differs from DecodePLC24")
	}
}

func TestDecoderPitchUnits(t *testing.T) {
	const rate = 16000
	packets := makeFECPackets(t, rate, 320, 6)
	dec := primedLossDecoder(t, rate, packets)
	if dec.Pitch48kHz() == 0 {
		t.Fatal("no pitch after voiced packets")
	}
	if got, want := dec.Pitch(), dec.Pitch48kHz()*rate/48000; got != want {
		t.Fatalf("Pitch()=%d, want Pitch48kHz()*rate/48000=%d", got, want)
	}
}

func TestDecodePLCFECFrameSizeOverflowReturnsBadArg(t *testing.T) {
	dec, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	overflow := (math.MaxInt / 120) * 120
	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"DecodePLC", func() error { _, err := dec.DecodePLC(nil, overflow); return err }},
		{"DecodePLC24", func() error { _, err := dec.DecodePLC24(nil, overflow); return err }},
		{"DecodePLCFloat32", func() error { _, err := dec.DecodePLCFloat32(overflow); return err }},
		{"DecodePLCFloat", func() error { _, err := dec.DecodePLCFloat(overflow); return err }},
		{"DecodeFECWithDuration", func() error { _, err := dec.DecodeFECWithDuration(nil, nil, overflow); return err }},
		{"DecodeFEC24", func() error { _, err := dec.DecodeFEC24(nil, nil, overflow); return err }},
		{"DecodeFECFloat32", func() error { _, err := dec.DecodeFECFloat32(nil, overflow); return err }},
		{"DecodeFECFloat", func() error { _, err := dec.DecodeFECFloat(nil, overflow); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("unexpected panic: %v", r)
				}
			}()
			if err := tc.call(); !errors.Is(err, ErrBadArg) {
				t.Fatalf("got err=%v, want ErrBadArg", err)
			}
		})
	}
}

func TestDecodeFECUpdatesPitch(t *testing.T) {
	enc, err := NewEncoderWithProfile(48000, 1, ApplicationVOIP, EncoderProfileLibopus)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBitrate(24000); err != nil {
		t.Fatal(err)
	}
	enc.SetInbandFEC(true)
	enc.SetPacketLossPerc(30)

	var pkts [][]byte
	for f := 0; f < 10; f++ {
		freq := 140.0
		if f >= 5 {
			freq = 280.0
		}
		pcm := make([]int16, 960)
		for i := range pcm {
			t0 := float64(f*960+i) / 48000.0
			v := 0.4*math.Sin(2*math.Pi*freq*t0) + 0.25*math.Sin(2*math.Pi*2*freq*t0) + 0.15*math.Sin(2*math.Pi*3*freq*t0)
			pcm[i] = int16(v * 20000)
		}
		p, err := enc.Encode(pcm, 960)
		if err != nil {
			t.Fatal(err)
		}
		pkts = append(pkts, p)
	}

	dec, err := NewDecoder(48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int16, 960)
	for f := 0; f < 5; f++ {
		if _, err := dec.Decode(pkts[f], out); err != nil {
			t.Fatal(err)
		}
	}
	before := dec.Pitch48kHz()
	if before == 0 {
		t.Fatal("expected non-zero pitch before FEC")
	}
	if _, err := dec.DecodeFECWithDuration(pkts[9], out, 960); err != nil {
		t.Fatal(err)
	}
	after := dec.Pitch48kHz()
	if after == 0 || after == before {
		t.Fatalf("Pitch48kHz did not update after FEC: before=%d after=%d", before, after)
	}
	if got := dec.Pitch(); got != after {
		t.Fatalf("Pitch()=%d at 48 kHz, want Pitch48kHz()=%d", got, after)
	}
}
