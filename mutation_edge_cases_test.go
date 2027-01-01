package opus

import (
	"errors"
	"math"
	"testing"

	framing "github.com/darui3018823/opus/internal"
	"github.com/darui3018823/opus/internal/celt"
	"github.com/darui3018823/opus/internal/silk"
)

func TestPacketParseBoundariesAndLBRRStereoBit(t *testing.T) {
	// 1. Exact 120 ms (6 x 20 ms = 5760 samples @ 48 kHz) code-3 packet must be accepted;
	// 7 x 20 ms (6720 samples) must be rejected.
	toc20Code3 := byte((9 << 3) | 3) // WB SILK 20 ms, code 3
	pkt120 := []byte{toc20Code3, 6, 0, 0, 0, 0, 0, 0}
	_, frames, offset, err := PacketParse(pkt120)
	if err != nil {
		t.Fatalf("PacketParse rejected valid 120 ms code-3 packet: %v", err)
	}
	if len(frames) != 6 || offset != 2 {
		t.Fatalf("PacketParse 120 ms: got %d frames, offset=%d; want 6, 2", len(frames), offset)
	}
	pkt140 := []byte{toc20Code3, 7, 0, 0, 0, 0, 0, 0, 0}
	if _, _, _, err := PacketParse(pkt140); !errors.Is(err, ErrInvalidPacket) {
		t.Fatalf("PacketParse 140 ms: err=%v, want ErrInvalidPacket", err)
	}

	// 2. Code-2 frame size starting at 252 must be decoded as a 2-byte length
	// (4*data[1] + data[0]), not a 1-byte length.
	for _, tc := range []struct {
		b0, b1 byte
		want0  int
	}{
		{252, 0, 252},
		{252, 1, 256},
	} {
		pkt := make([]byte, 1+2+tc.want0+5)
		pkt[0] = byte((8 << 3) | 2) // code 2
		pkt[1] = tc.b0
		pkt[2] = tc.b1
		_, frames, offset, err := PacketParse(pkt)
		if err != nil {
			t.Fatalf("PacketParse code-2 [%d,%d]: %v", tc.b0, tc.b1, err)
		}
		if offset != 3 || len(frames) != 2 || len(frames[0]) != tc.want0 || len(frames[1]) != 5 {
			t.Fatalf("PacketParse code-2 [%d,%d]: offset=%d lens=[%d,%d], want offset=3 lens=[%d,5]",
				tc.b0, tc.b1, offset, len(frames[0]), len(frames[1]), tc.want0)
		}
	}

	// 3. PacketHasLBRR on stereo 20 ms SILK packet:
	// bit 7 = mid VAD, bit 6 = mid LBRR, bit 5 = side VAD, bit 4 = side LBRR.
	tocStereoSILK := byte((8 << 3) | 0x04) // WB SILK 20 ms stereo, code 0
	has, err := PacketHasLBRR([]byte{tocStereoSILK, 0x20, 0x00})
	if err != nil || has {
		t.Fatalf("PacketHasLBRR(stereo side-VAD only 0x20) = (%v, %v), want (false, nil)", has, err)
	}
	has, err = PacketHasLBRR([]byte{tocStereoSILK, 0x10, 0x00})
	if err != nil || !has {
		t.Fatalf("PacketHasLBRR(stereo side-LBRR only 0x10) = (%v, %v), want (true, nil)", has, err)
	}
}

func TestSoftClipClampDomainStartRampAndFrameCarry(t *testing.T) {
	// 1. Samples outside [-2, 2] must be clamped to [-2, 2] before applying the
	// quadratic curve so all output samples stay within [-1, 1].
	pcmClamp := []float32{3.0, 2.0, -3.0, -2.0}
	mem := []float32{0}
	if err := SoftClipFloat32(pcmClamp, 1, mem); err != nil {
		t.Fatal(err)
	}
	for i, v := range pcmClamp {
		if v > 1.0 || v < -1.0 {
			t.Fatalf("SoftClipFloat32 clamp domain sample[%d] = %g outside [-1, 1]", i, v)
		}
	}
	if math.Abs(float64(mem[0])-0.25) > 1e-4 {
		t.Fatalf("SoftClipFloat32 clamp domain mem[0] = %g, want ~0.25", mem[0])
	}

	// 2. Clipping before the first zero crossing with peakPos >= 2 must apply
	// the start-of-frame linear ramp (smoothing sample 0 back toward x0).
	pcmRamp := []float32{0.5, 0.8, 1.5, 0.5, -0.1}
	memRamp := []float32{0}
	if err := SoftClipFloat32(pcmRamp, 1, memRamp); err != nil {
		t.Fatal(err)
	}
	// Without ramp: a = -(0.5/2.25) = -2/9, x[0] = 0.5 - (2/9)*0.25 = 0.444444.
	// With ramp (peakPos=2): j=0 adds (0.5 - x[0])/2 -> ~0.472222.
	if pcmRamp[0] < 0.465 {
		t.Fatalf("SoftClipFloat32 start ramp missing: pcm[0] = %g, want ~0.472 (> 0.465)", pcmRamp[0])
	}

	// 3. Carried mem[c] must apply to the start of the following frame until sign change.
	memCarry := []float32{0}
	frame1 := []float32{1.5}
	if err := SoftClipFloat32(frame1, 1, memCarry); err != nil {
		t.Fatal(err)
	}
	if memCarry[0] >= 0 {
		t.Fatalf("expected negative carried mem[0] after positive clip, got %g", memCarry[0])
	}
	frame2 := []float32{0.8, -0.5}
	if err := SoftClipFloat32(frame2, 1, memCarry); err != nil {
		t.Fatal(err)
	}
	if frame2[0] >= 0.75 {
		t.Fatalf("SoftClipFloat32 did not apply carried mem[0]: frame2[0] = %g, want < 0.75", frame2[0])
	}
	if frame2[1] != -0.5 {
		t.Fatalf("SoftClipFloat32 modified sample after zero crossing: frame2[1] = %g, want -0.5", frame2[1])
	}
}

func TestRepacketizerPaddingZerosAnd255Boundary(t *testing.T) {
	basePkt := []byte{byte(8 << 3), 0x11, 0x22, 0x33} // 1 frame of 3 bytes (4 bytes total)

	// 1. Padding without extensions must zero-fill the padding bytes (RFC 6716 3.2.5).
	padded, err := PacketPad(basePkt, 16)
	if err != nil {
		t.Fatalf("PacketPad(16): %v", err)
	}
	if len(padded) != 16 {
		t.Fatalf("PacketPad(16) len = %d, want 16", len(padded))
	}
	// Header: TOC(1) + count|pad(1) + padLen(1) + payload(3) = 6 bytes; trailing 10 bytes are padding.
	for i := 6; i < len(padded); i++ {
		if padded[i] != 0x00 {
			t.Fatalf("padding byte[%d] = 0x%02x, want 0x00", i, padded[i])
		}
	}

	// 2. Exact padAmount == 255 boundary: code-3 CBR header(2) + frame(3) = 5 bytes,
	// so maxlen = 5 + 255 = 260 gives padAmount == 255 -> nb255s == 0, pad byte == 254.
	padded255, err := PacketPad(basePkt, 260)
	if err != nil {
		t.Fatalf("PacketPad(260): %v", err)
	}
	if len(padded255) != 260 {
		t.Fatalf("PacketPad(260) len = %d, want 260", len(padded255))
	}
	if padded255[2] != 254 {
		t.Fatalf("padAmount==255 length byte = %d, want 254 (no 255 continuation byte)", padded255[2])
	}
	_, parsedFrames, offset, err := PacketParse(padded255)
	if err != nil {
		t.Fatalf("PacketParse on padAmount==255 packet failed: %v", err)
	}
	if offset != 3 || len(parsedFrames) != 1 || len(parsedFrames[0]) != 3 {
		t.Fatalf("PacketParse padAmount==255: offset=%d len=%d, want offset=3 len=3", offset, len(parsedFrames[0]))
	}
}

func TestDTXSilenceBoundaryAndMaxConsecutiveRefresh(t *testing.T) {
	// 1. Exact 1-LSB amplitude is digital silence; > 1-LSB is not.
	oneLSB := 1.0 / float64(1<<16)
	if !isDigitalSilence([]float64{oneLSB, -oneLSB}, 16) {
		t.Fatalf("isDigitalSilence rejected exact 1-LSB boundary (%g)", oneLSB)
	}
	if isDigitalSilence([]float64{oneLSB * 1.5}, 16) {
		t.Fatalf("isDigitalSilence accepted 1.5-LSB sample")
	}

	// 2. decideDTXMode must emit at most MAX_CONSECUTIVE_DTX (20 x 20ms = 400ms)
	// DTX packets before forcing a refresh frame.
	enc, err := NewEncoder(48000, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 10; i++ {
		if enc.decideDTXMode(silk.VADNoActivity, 40) {
			t.Fatalf("frame %d entered DTX before NB_SPEECH_FRAMES_BEFORE_DTX (10)", i)
		}
	}
	for i := 11; i <= 30; i++ {
		if !enc.decideDTXMode(silk.VADNoActivity, 40) {
			t.Fatalf("frame %d should be DTX (within 20 consecutive DTX frames)", i)
		}
	}
	// Frame 31 exceeds 400 ms consecutive DTX -> must return false (refresh frame).
	if enc.decideDTXMode(silk.VADNoActivity, 40) {
		t.Fatalf("frame 31 stayed in DTX past MAX_CONSECUTIVE_DTX (400 ms)")
	}
	if enc.nbNoActivityMsQ1 != dtxNBSpeechFramesBeforeDTX*20*2 {
		t.Fatalf("after DTX refresh, nbNoActivityMsQ1 = %d, want %d",
			enc.nbNoActivityMsQ1, dtxNBSpeechFramesBeforeDTX*20*2)
	}
}

func TestFECDecisionLossCapAndBandwidthStepDown(t *testing.T) {
	// 1. Loss percentage is capped at 25% in threshold scaling:
	// at loss=50%, WB threshold (17000 * (125-25) * 655 >> 16 = 16991) > 15000,
	// so decideFEC must step down from WB to MB rather than keeping WB.
	useFEC, bw := decideFEC(true, 50, false, framing.ModeSILKOnly, framing.BandwidthWideband, 15000)
	if !useFEC || bw != framing.BandwidthMediumband {
		t.Fatalf("decideFEC(loss=50, WB, 15000) = (%v, %d), want (true, MB=%d)",
			useFEC, bw, framing.BandwidthMediumband)
	}

	// 2. Bandwidth step-down triggers when lossPerc > 5 (e.g. 6%), not only > 10%.
	useFEC, bw = decideFEC(true, 6, false, framing.ModeSILKOnly, framing.BandwidthWideband, 15500)
	if !useFEC || bw >= framing.BandwidthWideband {
		t.Fatalf("decideFEC(loss=6, WB, 15500) = (%v, %d), want (true, < WB=%d)",
			useFEC, bw, framing.BandwidthWideband)
	}
}

func TestModePolicyMaxRate15kHybridGuard(t *testing.T) {
	enc, err := NewEncoder(48000, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBandwidth(BandwidthFullband); err != nil {
		t.Fatal(err)
	}
	if err := enc.SetBitrate(12000); err != nil {
		t.Fatal(err)
	}
	// 20 ms frame (960 @ 48 kHz), maxDataBytes=30 -> maxRate = 12000 (< 15000, >= 6000).
	dec := enc.decideLibopusMode(960, 30, celt.AnalysisInfo{})
	if dec.mode != framing.ModeSILKOnly || dec.bandwidth != framing.BandwidthWideband {
		t.Fatalf("decideLibopusMode(maxRate=12000, forced FB) = (mode=%d, bw=%d), want (SILK=%d, WB=%d)",
			dec.mode, dec.bandwidth, framing.ModeSILKOnly, framing.BandwidthWideband)
	}
}

func TestMappingMatrixByteLimitAndOddLength(t *testing.T) {
	// 1. RFC 8486 caps the mapping matrix at 65004 bytes = 32502 int16 coefficients.
	if _, err := NewMappingMatrix(200, 200, 0, make([]int16, 40000)); !errors.Is(err, ErrBadArg) {
		t.Fatalf("NewMappingMatrix(200x200 = 80000 bytes): err=%v, want ErrBadArg", err)
	}

	// 2. Odd byte length must be rejected even when len(data)/2 == rows*cols.
	if _, err := NewMappingMatrixFromBytes(1, 1, 0, []byte{1, 2, 3}); !errors.Is(err, ErrBadArg) {
		t.Fatalf("NewMappingMatrixFromBytes(1x1, 3 bytes): err=%v, want ErrBadArg", err)
	}
}

func TestDecoderSILKStereoMonoResamplerStateTransitions(t *testing.T) {
	// Build a stereo WB SILK packet with strongly asymmetric L/R and a mono WB SILK packet.
	encStereo, err := NewEncoder(48000, 2, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	_ = encStereo.SetBandwidth(BandwidthWideband)
	_ = encStereo.SetBitrate(32000)
	_ = encStereo.SetForceChannels(ChannelsStereo)

	encMono, err := NewEncoder(48000, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	_ = encMono.SetBandwidth(BandwidthWideband)
	_ = encMono.SetBitrate(24000)

	const frameSize = 960
	pcmAsym := make([]float32, frameSize*2)
	pcmDualMono := make([]float32, frameSize*2)
	pcmMono := make([]float32, frameSize)
	for i := 0; i < frameSize; i++ {
		s := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/48000))
		pcmAsym[2*i] = s
		pcmAsym[2*i+1] = -s
		pcmDualMono[2*i] = s
		pcmDualMono[2*i+1] = s
		pcmMono[i] = s
	}

	// Warm up both encoders so SILK outputs non-zero signal on the transition packets.
	var pktStereoAsym, pktStereoSame, pktMono []byte
	for f := 0; f < 4; f++ {
		pktStereoAsym, err = encStereo.EncodeFloat32(pcmAsym, frameSize)
		if err != nil {
			t.Fatal(err)
		}
		pktMono, err = encMono.EncodeFloat32(pcmMono, frameSize)
		if err != nil {
			t.Fatal(err)
		}
	}
	// Fresh stereo encoder for dual-mono packet (L == R).
	encStereoSame, err := NewEncoder(48000, 2, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	_ = encStereoSame.SetBandwidth(BandwidthWideband)
	_ = encStereoSame.SetBitrate(32000)
	_ = encStereoSame.SetForceChannels(ChannelsStereo)
	for f := 0; f < 4; f++ {
		pktStereoSame, err = encStereoSame.EncodeFloat32(pcmDualMono, frameSize)
		if err != nil {
			t.Fatal(err)
		}
	}

	// 1. Stereo -> mono on a 2-channel 48 kHz decoder: channel 1 must resample the
	// first mono frame through the still-warm channel-1 resampler, so initial L != R.
	decS2M, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decS2M.DecodeFloat32(pktStereoAsym); err != nil {
		t.Fatal(err)
	}
	outS2M, err := decS2M.DecodeFloat32(pktMono)
	if err != nil {
		t.Fatal(err)
	}
	var maxDiffS2M float64
	for i := 0; i < 64; i++ {
		if diff := math.Abs(float64(outS2M[2*i] - outS2M[2*i+1])); diff > maxDiffS2M {
			maxDiffS2M = diff
		}
	}
	if maxDiffS2M < 1e-4 {
		t.Fatalf("stereo->mono transition did not use warm channel-1 resampler: max|L-R|=%g, want >= 1e-4", maxDiffS2M)
	}

	// 2. Mono -> stereo on a 2-channel 48 kHz decoder: channel 1 resampler must be
	// seeded from channel 0 so a dual-mono stereo packet stays continuous across L and R
	// without a cold-start transient on channel 1.
	decM2S, err := NewDecoder(48000, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decM2S.DecodeFloat32(pktMono); err != nil {
		t.Fatal(err)
	}
	outM2S, err := decM2S.DecodeFloat32(pktStereoSame)
	if err != nil {
		t.Fatal(err)
	}
	var maxDiffM2S float64
	for i := 0; i < 16; i++ {
		if diff := math.Abs(float64(outM2S[2*i] - outM2S[2*i+1])); diff > maxDiffM2S {
			maxDiffM2S = diff
		}
	}
	if maxDiffM2S > 1e-3 {
		t.Fatalf("mono->stereo transition did not seed channel-1 resampler from channel 0: max|L-R|=%g, want <= 1e-3", maxDiffM2S)
	}
}

func TestComputeRedundancyBytesBoundaries(t *testing.T) {
	// 1. Exact threshold 4+8*channels (= 12 for mono) must return 0, while 13 is kept.
	if got := computeRedundancyBytes(200, 4000, 50, 1); got != 0 {
		t.Fatalf("computeRedundancyBytes(200, 4000, 50, 1) = %d, want 0 (exact 4+8*1 boundary)", got)
	}
	if got := computeRedundancyBytes(200, 5000, 50, 1); got != 13 {
		t.Fatalf("computeRedundancyBytes(200, 5000, 50, 1) = %d, want 13", got)
	}

	// 2. Upper cap must be 257 bytes (not 256).
	if got := computeRedundancyBytes(1500, 510000, 50, 2); got != 257 {
		t.Fatalf("computeRedundancyBytes(1500, 510000, 50, 2) = %d, want 257", got)
	}
}

func TestEncoderFloatEnergyGuardMultiframeSILK80msCBRDTXAndSurroundBandwidth(t *testing.T) {
	// 1. conditionInput must zero out frames with NaN or energy >= 1e9 and reset hpMem.
	encGuard, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	encGuard.hpMem = [4]float32{0.25, 0.5, 0, 0}
	huge := make([]float64, 960)
	huge[0] = 1e6 // sumSquares = 1e12 >= 1e9
	outHuge := encGuard.conditionInput(huge, 960, 1)
	if outHuge[0] != 0 || encGuard.hpMem != [4]float32{} {
		t.Fatalf("conditionInput did not guard huge energy: out[0]=%g hpMem=%v", outHuge[0], encGuard.hpMem)
	}

	// 2. 80 ms SILK-only packet under ModePolicyLibopus must split into 2 x 40 ms frames,
	// not 4 x 20 ms frames.
	enc80, err := NewEncoder(48000, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	_ = enc80.SetBandwidth(BandwidthWideband)
	_ = enc80.SetBitrate(16000)
	pcm80 := make([]float32, 3840) // 80 ms @ 48 kHz
	for i := range pcm80 {
		pcm80[i] = float32(0.3 * math.Sin(2*math.Pi*300*float64(i)/48000))
	}
	pkt80, err := enc80.EncodeFloat32(pcm80, 3840)
	if err != nil {
		t.Fatalf("EncodeFloat32 80 ms SILK: %v", err)
	}
	info80, err := InspectPacket(pkt80, 48000)
	if err != nil {
		t.Fatal(err)
	}
	if info80.FrameCount != 2 || info80.SamplesPerFrame != 1920 {
		t.Fatalf("80 ms SILK packet framing = %d x %d samples, want 2 x 1920 (2x40ms)",
			info80.FrameCount, info80.SamplesPerFrame)
	}

	// 3. Multi-frame CBR packet where every subframe is DTX must NOT be padded to CBR size.
	encDTX, err := NewEncoder(48000, 1, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	_ = encDTX.SetBitrate(64000)
	encDTX.SetVBR(false) // CBR: 40 ms @ 64 kbps = 320 bytes when active
	encDTX.SetDTX(true)
	silent40 := make([]float32, 1920)
	var dtxPkt []byte
	for i := 0; i < 8; i++ {
		dtxPkt, err = encDTX.EncodeFloat32(silent40, 1920)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(dtxPkt) > 4 {
		t.Fatalf("all-DTX 40 ms CBR packet was padded: len=%d, want <= 4", len(dtxPkt))
	}

	// 4. applySurroundBandwidth must choose BandwidthWideband when equivalentRate
	// is in (5000*channels, 7000*channels].
	sEnc, err := NewSurroundEncoder(48000, 6, MappingFamilyVorbis, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	if err := sEnc.SetModePolicy(ModePolicyLegacy); err != nil {
		t.Fatal(err)
	}
	if err := sEnc.SetBitrate(36000); err != nil { // 6000 bps/ch
		t.Fatal(err)
	}
	sEnc.applySurroundBandwidth(960)
	if got := sEnc.encoders[0].Bandwidth(); got != BandwidthWideband {
		t.Fatalf("applySurroundBandwidth(36000 bps, 6ch) = %v, want BandwidthWideband (%v)",
			got, BandwidthWideband)
	}
}
