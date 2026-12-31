package opus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"
)

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatalf("hex %q: %v", s, err)
	}
	return b
}

func hashFloat32PCM(pcm []float32) string {
	h := sha256.New()
	var buf [4]byte
	for _, v := range pcm {
		binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func hashInt16PCM(pcm []int16) string {
	h := sha256.New()
	var buf [2]byte
	for _, v := range pcm {
		binary.LittleEndian.PutUint16(buf[:], uint16(v))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// Golden packet payloads verified bit-exact against plain-C libopus 1.6.1.
const (
	paritySILKWBStereoHex = "4c07fd57ad6772312585cb5fb5d3fcd02ec21a1c"
	parityCELTFBStereoHex = "fc61c1f2fa05a48daafe1f41d7ec22fd77647a6ccb51f082e614ceda14d4cc299fe122453f2d6e21663eb867e8e3c922e670a4142a7c7b64504c92425749f1cf94180ad2e28c09618898b52fa3ff9b5a2c8e43dbc0c67cfb43103101f43a535b6ab3459c7f53ec4107ad0c2e8aa720bbdecdddfd955ae25e57d4b2c5cdb85d950d648465da42d2fb176364312b386d138241839480defe4fabc667114c85bc2b8134c4a220f2c25888ad84ee878de810049b483650f5fa0c3f55"
)

func TestDecoderParityTransitionPLCGain(t *testing.T) {
	silkPkt := mustDecodeHex(t, paritySILKWBStereoHex)
	celtPkt := mustDecodeHex(t, parityCELTFBStereoHex)

	d, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetGain(1536); err != nil { // +6 dB
		t.Fatal(err)
	}
	p0, err := d.DecodeFloat32(silkPkt)
	if err != nil {
		t.Fatalf("silk: %v", err)
	}
	p1, err := d.DecodeFloat32(celtPkt)
	if err != nil {
		t.Fatalf("celt after silk: %v", err)
	}
	r1 := d.FinalRange()
	p2, err := d.DecodeFloat32(silkPkt)
	if err != nil {
		t.Fatalf("silk after celt: %v", err)
	}
	r2 := d.FinalRange()

	if got, want := hashFloat32PCM(p0), "4fee666711aba6b3"; got != want {
		t.Fatalf("silk pcm hash = %s, want %s", got, want)
	}
	if got, want := hashFloat32PCM(p1), "219bd33154f16faa"; got != want {
		t.Fatalf("silk->celt transition pcm hash = %s, want %s (libopus 1.6.1)", got, want)
	}
	if r1 != 0x0e23d100 {
		t.Fatalf("silk->celt range = %08x, want 0e23d100", r1)
	}
	if got, want := hashFloat32PCM(p2), "c74e733105f779e1"; got != want {
		t.Fatalf("celt->silk transition pcm hash = %s, want %s (libopus 1.6.1)", got, want)
	}
	if r2 != 0x569fdea9 {
		t.Fatalf("celt->silk range = %08x, want 569fdea9", r2)
	}
}
