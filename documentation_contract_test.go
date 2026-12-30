package opus

import (
	"slices"
	"testing"
)

// TestEncoderDTXLibopusGeneralizedTiming pins the documented libopus-policy
// DTX sequence: full frames for the first 200 ms, one-byte TOC-only packets for
// up to 400 ms, and a periodic fully coded refresh frame. InDTX is already true
// for the frame that completes the 200 ms, and stays true for the refresh.
func TestEncoderDTXLibopusGeneralizedTiming(t *testing.T) {
	const (
		frameSize = 960
		frames    = 52
	)
	enc, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBitrate(64000); err != nil {
		t.Fatal(err)
	}
	enc.SetVBR(false)
	enc.SetDTX(true)

	silent := make([]float64, frameSize)
	for i := 0; i < frames; i++ {
		pkt, err := enc.EncodeFloat(silent, frameSize)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		tocOnly := len(pkt) == 1
		switch {
		case i < 10:
			if tocOnly {
				t.Fatalf("frame %d: one-byte TOC-only packet before 200 ms", i)
			}
		case i < 30:
			if !tocOnly {
				t.Fatalf("frame %d: got %d-byte packet, want one-byte TOC-only DTX packet", i, len(pkt))
			}
		case i == 30 || i == 51:
			if tocOnly {
				t.Fatalf("frame %d: one-byte packet at the periodic DTX refresh", i)
			}
		default:
			if !tocOnly {
				t.Fatalf("frame %d: got %d-byte packet, want one-byte TOC-only DTX packet after the refresh", i, len(pkt))
			}
		}
		wantInDTX := i >= 9
		if got := enc.InDTX(); got != wantInDTX {
			t.Fatalf("frame %d: InDTX=%v, want %v", i, got, wantInDTX)
		}
	}
}

// TestDecodeFECWithDurationEmptyPacketConceals guards the documented empty
// packet semantics of DecodeFECWithDuration.
func TestDecodeFECWithDurationEmptyPacketConceals(t *testing.T) {
	enc, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	pkt, err := enc.EncodeFloat(auditTone(960, 1, 48000, 0.3), 960)
	if err != nil {
		t.Fatal(err)
	}
	prime := func() *Decoder {
		dec, err := NewDecoder(48000, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dec.DecodeFloat(pkt); err != nil {
			t.Fatal(err)
		}
		return dec
	}
	fecDec := prime()
	plcDec := prime()
	fecOut := make([]int16, 960)
	if n, err := fecDec.DecodeFECWithDuration(nil, fecOut, 960); err != nil || n != 960 {
		t.Fatalf("DecodeFECWithDuration(nil) = (%d, %v), want (960, nil)", n, err)
	}
	plcOut := make([]int16, 960)
	if n, err := plcDec.DecodePLC(plcOut, 960); err != nil || n != 960 {
		t.Fatalf("DecodePLC = (%d, %v), want (960, nil)", n, err)
	}
	if !slices.Equal(fecOut, plcOut) {
		t.Fatal("empty FEC packet did not match PLC concealment")
	}
	if fecDec.FinalRange() != plcDec.FinalRange() || fecDec.Pitch48kHz() != plcDec.Pitch48kHz() {
		t.Fatal("empty FEC packet left different decoder state than PLC")
	}
}
