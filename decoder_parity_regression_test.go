package opus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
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
	paritySILKNBStereoHex   = "0807c6e0d6e27598"
	paritySILKWBMonoHex     = "480993b0cec0e4f44ea39b00a57bd3a8c120"
	paritySILKWBStereoHex   = "4c07fd57ad6772312585cb5fb5d3fcd02ec21a1c"
	parityHybridFBStereoHex = "7c07fd45340a74ff22fa11c042cb8feddbf35cc88a9fbea927cd93817518c0a37ab4a8d099c6bc9f"
	parityCELTFBStereoHex   = "fc61c1f2fa05a48daafe1f41d7ec22fd77647a6ccb51f082e614ceda14d4cc299fe122453f2d6e21663eb867e8e3c922e670a4142a7c7b64504c92425749f1cf94180ad2e28c09618898b52fa3ff9b5a2c8e43dbc0c67cfb43103101f43a535b6ab3459c7f53ec4107ad0c2e8aa720bbdecdddfd955ae25e57d4b2c5cdb85d950d648465da42d2fb176364312b386d138241839480defe4fabc667114c85bc2b8134c4a220f2c25888ad84ee878de810049b483650f5fa0c3f55"
	parityHybridFECHex      = "78f3c42b53f22257bc0bc664d8c52dce56f69c240c23d6e0"
	paritySILKStereoWrapHex = "3c42dd8eaa64307de785d153c4b35f2c8b3b397cb6e8a242547baa79ce8653343ca8d69880ed4f9f53c5e6422461f3182c053c2cbe9486bec80334b2966d20fb"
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

func TestDecoderParityRedundancyPoolFEC(t *testing.T) {
	// Produce a real SILK packet carrying a trailing 5 ms redundant CELT frame
	// (SILK -> CELT transition) via the pure-Go encoder.
	enc, err := NewEncoder(48000, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	_ = enc.SetBitrate(16000)
	_ = enc.SetBandwidth(BandwidthWideband)
	enc.SetSignalType(SignalVoice)
	pcm := make([]float32, 960)
	for i := range pcm {
		pcm[i] = float32(0.3 * math.Sin(2*math.Pi*440*float64(i)/48000))
	}
	var pkts [][]byte
	for i := 0; i < 6; i++ {
		if i == 3 {
			enc.SetSignalType(SignalMusic)
			_ = enc.SetBitrate(96000)
		}
		p, err := enc.EncodeFloat32(pcm, 960)
		if err != nil {
			t.Fatalf("encode %d: %v", i, err)
		}
		pkts = append(pkts, p)
	}

	d, err := NewDecoder(48000, 1)
	if err != nil {
		t.Fatal(err)
	}
	sawTrailingRed := false
	for i, p := range pkts {
		if _, err := d.DecodeFloat32(p); err != nil {
			t.Fatalf("decode %d: %v", i, err)
		}
		if d.prevRedundancy {
			sawTrailingRed = true
			// DecodeFEC clones decoder state before running CELT PLC when
			// prevRedundancy is true; if decodeRedundancy used an unpooled
			// decoder, cloneState drops lastCeltDec and fails with ErrInvalidState.
			fecPkt := mustDecodeHex(t, parityHybridFECHex)
			// frameSize < packet_frame_size (480 < 960) falls back to PLC in
			// previousLossMode() == ModeCELTOnly (because prevRedundancy is true).
			if _, err := d.DecodeFECFloat32(fecPkt, 480); err != nil {
				t.Fatalf("step %d: DecodeFECFloat32 after trailing redundancy failed: %v", i, err)
			}
			break
		}
	}
	if !sawTrailingRed {
		t.Fatal("encoder sequence did not emit a trailing redundancy frame")
	}
}

func TestDecoderParityPerFrameSILKHybridSetup(t *testing.T) {
	silkNBStereo := mustDecodeHex(t, paritySILKNBStereoHex)
	silkWBMono := mustDecodeHex(t, paritySILKWBMonoHex)
	silkWBStereo := mustDecodeHex(t, paritySILKWBStereoHex)
	hybFBStereo := mustDecodeHex(t, parityHybridFBStereoHex)
	celtFBStereo := mustDecodeHex(t, parityCELTFBStereoHex)

	silkLeadShort := append([]byte{(silkWBMono[0] &^ 3) | 2, 1, 0x00}, silkWBMono[1:]...)
	silkTrailShort := append([]byte{(silkWBStereo[0] &^ 3) | 2, byte(len(silkWBStereo) - 1)}, silkWBStereo[1:]...)
	silkTrailShort = append(silkTrailShort, 0x00)
	hybLeadShort := append([]byte{(hybFBStereo[0] &^ 3) | 2, 1, 0x00}, hybFBStereo[1:]...)

	wantHashes := []string{
		"6d4dd31ddf78240c",
		"0644c511aa18f83d",
		"9b1510ccf43a4ef0",
		"667db06b3c005f4b",
		"4779c519e087b094",
	}

	d, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	for idx, pkt := range [][]byte{silkNBStereo, silkLeadShort, silkTrailShort, celtFBStereo, hybLeadShort} {
		pcm, err := d.DecodeFloat32(pkt)
		if err != nil {
			t.Fatalf("step %d: %v", idx, err)
		}
		if got := hashFloat32PCM(pcm); got != wantHashes[idx] {
			t.Fatalf("step %d pcm hash = %s, want %s (libopus 1.6.1)", idx, got, wantHashes[idx])
		}
	}
	if got := d.FinalRange(); got != 0x009daa06 {
		t.Fatalf("finalRange = %08x, want 009daa06", got)
	}
}

func TestDecoderParitySILKStereoMSToLRWrap(t *testing.T) {
	pkt := mustDecodeHex(t, paritySILKStereoWrapHex)
	d, err := NewDecoder(12000, 2)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, 1440)
	n, err := d.Decode(pkt, pcm)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if n != 720 {
		t.Fatalf("samples = %d, want 720", n)
	}
	if got, want := hashInt16PCM(pcm[:n*2]), "da949219ad50cbe0"; got != want {
		t.Fatalf("i16 pcm hash = %s, want %s (libopus 1.6.1)", got, want)
	}
	if pcm[489*2] != 9063 || pcm[489*2+1] != 19265 {
		t.Fatalf("sample 489 = (%d, %d), want (9063, 19265)", pcm[489*2], pcm[489*2+1])
	}
	if got := d.FinalRange(); got != 0x1db48008 {
		t.Fatalf("finalRange = %08x, want 1db48008", got)
	}
}

func TestDecoderParityMultistreamFECValidation(t *testing.T) {
	silkWBStereo := mustDecodeHex(t, paritySILKWBStereoHex)
	silkWBMono := mustDecodeHex(t, paritySILKWBMonoHex)
	msPkt, err := joinMultistreamPackets([][]byte{silkWBStereo, silkWBMono})
	if err != nil {
		t.Fatal(err)
	}

	d, err := NewMultistreamDecoder(48000, 3, 2, 1, []byte{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, 5760*3)
	n, err := d.Decode(msPkt, pcm)
	if err != nil || n != 960 {
		t.Fatalf("initial decode: n=%d err=%v", n, err)
	}
	wantRange := d.FinalRange()
	wantDur := d.GetLastPacketDuration()

	// duration (960) > frameSize (480) -> ErrBufferTooSmall (not success)
	if _, err := d.DecodeFECFloat32(msPkt, 480); !errors.Is(err, ErrBufferTooSmall) {
		t.Fatalf("fs=480: err=%v, want ErrBufferTooSmall", err)
	}
	// duration (960) > frameSize (100, non-2.5ms) -> ErrBufferTooSmall before ErrBadArg
	if _, err := d.DecodeFECWithDuration(msPkt, pcm, 100); !errors.Is(err, ErrBufferTooSmall) {
		t.Fatalf("fs=100 valid pkt: err=%v, want ErrBufferTooSmall", err)
	}
	// invalid packet with non-2.5ms frameSize -> ErrInvalidPacket before ErrBadArg
	if _, err := d.DecodeFECWithDuration([]byte{0xff}, pcm, 100); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("fs=100 bad pkt: err=%v, want ErrInvalidPacket", err)
	}
	// duration (960) <= frameSize (1000), non-2.5ms -> ErrBadArg
	if _, err := d.DecodeFECWithDuration(msPkt, pcm, 1000); !errors.Is(err, ErrBadArg) {
		t.Fatalf("fs=1000 valid pkt: err=%v, want ErrBadArg", err)
	}
	// frameSize <= 0 -> ErrBadArg
	if _, err := d.DecodeFECWithDuration(msPkt, pcm, 0); !errors.Is(err, ErrBadArg) {
		t.Fatalf("fs=0: err=%v, want ErrBadArg", err)
	}
	// Failed FEC calls must preserve decoder state.
	if d.FinalRange() != wantRange || d.GetLastPacketDuration() != wantDur {
		t.Fatalf("state mutated on error: range=%08x/%08x dur=%d/%d", d.FinalRange(), wantRange, d.GetLastPacketDuration(), wantDur)
	}
	// Valid FEC succeeds.
	n, err = d.DecodeFECWithDuration(msPkt, pcm, 960)
	if err != nil || n != 960 {
		t.Fatalf("valid FEC: n=%d err=%v", n, err)
	}

	// ProjectionDecoder shares the same validation order.
	pe, err := NewProjectionEncoder(48000, 4, 3, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	projPkt, err := joinMultistreamPackets([][]byte{silkWBStereo, silkWBStereo})
	if err != nil {
		t.Fatal(err)
	}
	pd, err := NewProjectionDecoder(48000, 4, pe.Streams(), pe.CoupledStreams(), pe.DemixingMatrixBytes())
	if err != nil {
		t.Fatal(err)
	}
	ppcm := make([]int16, 5760*4)
	if n, err := pd.Decode(projPkt, ppcm); err != nil || n != 960 {
		t.Fatalf("proj initial decode: n=%d err=%v", n, err)
	}
	if _, err := pd.DecodeFECWithDuration(projPkt, ppcm, 480); !errors.Is(err, ErrBufferTooSmall) {
		t.Fatalf("proj fs=480: err=%v, want ErrBufferTooSmall", err)
	}
	if _, err := pd.DecodeFECWithDuration(projPkt, ppcm, 100); !errors.Is(err, ErrBufferTooSmall) {
		t.Fatalf("proj fs=100 valid: err=%v, want ErrBufferTooSmall", err)
	}
	if _, err := pd.DecodeFECWithDuration([]byte{0xff}, ppcm, 100); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("proj fs=100 bad: err=%v, want ErrInvalidPacket", err)
	}
	p24 := make([]int32, 5760*4)
	if _, err := pd.DecodeFEC24(projPkt, p24, 480); !errors.Is(err, ErrBufferTooSmall) {
		t.Fatalf("proj24 fs=480: err=%v, want ErrBufferTooSmall", err)
	}
	if _, err := pd.DecodeFEC24([]byte{0xff}, p24, 100); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("proj24 fs=100 bad: err=%v, want ErrInvalidPacket", err)
	}
}
