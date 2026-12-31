package opus

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"testing"
)

type silkHybridWorkload struct {
	name       string
	channels   int
	bitrate    int
	vbr        bool
	bandwidth  int // BandwidthAuto or forced bandwidth
	wantMode   string
	wantStream int // expected coded channel count (1 or 2)
}

func silkHybridWorkloads() []silkHybridWorkload {
	return []silkHybridWorkload{
		{name: "silk/mono/12k/cbr", channels: 1, bitrate: 12000, vbr: false, bandwidth: BandwidthAuto, wantMode: "silk", wantStream: 1},
		{name: "silk/mono/12k/vbr", channels: 1, bitrate: 12000, vbr: true, bandwidth: BandwidthAuto, wantMode: "silk", wantStream: 1},
		{name: "silk/stereo/12k/cbr", channels: 2, bitrate: 12000, vbr: false, bandwidth: BandwidthAuto, wantMode: "silk", wantStream: 1},
		{name: "silk/stereo/24k_wb/cbr", channels: 2, bitrate: 24000, vbr: false, bandwidth: BandwidthWideband, wantMode: "silk", wantStream: 2},
		{name: "silk/stereo/24k_wb/vbr", channels: 2, bitrate: 24000, vbr: true, bandwidth: BandwidthWideband, wantMode: "silk", wantStream: 2},
		{name: "hybrid/mono/24k/cbr", channels: 1, bitrate: 24000, vbr: false, bandwidth: BandwidthAuto, wantMode: "hybrid", wantStream: 1},
		{name: "hybrid/mono/24k/vbr", channels: 1, bitrate: 24000, vbr: true, bandwidth: BandwidthAuto, wantMode: "hybrid", wantStream: 1},
		{name: "hybrid/stereo/36k/cbr", channels: 2, bitrate: 36000, vbr: false, bandwidth: BandwidthAuto, wantMode: "hybrid", wantStream: 2},
		{name: "hybrid/stereo/36k/vbr", channels: 2, bitrate: 36000, vbr: true, bandwidth: BandwidthAuto, wantMode: "hybrid", wantStream: 2},
	}
}

func newSILKHybridEncoder(tb testing.TB, wl silkHybridWorkload, complexity int) *Encoder {
	tb.Helper()
	enc, err := NewEncoder(perfSampleRate, wl.channels, ApplicationVOIP)
	if err != nil {
		tb.Fatalf("NewEncoder: %v", err)
	}
	if err := enc.SetBitrate(wl.bitrate); err != nil {
		tb.Fatalf("SetBitrate: %v", err)
	}
	enc.SetSignalType(SignalVoice)
	enc.SetVBR(wl.vbr)
	enc.SetVBRConstraint(true)
	if wl.bandwidth != BandwidthAuto {
		if err := enc.SetBandwidth(wl.bandwidth); err != nil {
			tb.Fatalf("SetBandwidth: %v", err)
		}
	}
	if err := enc.SetComplexity(complexity); err != nil {
		tb.Fatalf("SetComplexity(%d): %v", complexity, err)
	}
	return enc
}

func BenchmarkPerfSILKHybrid(b *testing.B) {
	for _, complexity := range []int{0, 5, 10} {
		for _, wl := range silkHybridWorkloads() {
			name := fmt.Sprintf("c%d/%s", complexity, wl.name)
			b.Run(name, func(b *testing.B) {
				enc := newSILKHybridEncoder(b, wl, complexity)
				frames := perfInputFrames(perfWorkload{channels: wl.channels, gen: perfSpeechFrame})
				for i := 0; i < 4; i++ {
					if _, err := enc.EncodeFloat(frames[i], perfFrameSize); err != nil {
						b.Fatal(err)
					}
				}
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					pkt, err := enc.EncodeFloat(frames[(i+4)%len(frames)], perfFrameSize)
					if err != nil {
						b.Fatal(err)
					}
					perfPacketSink = pkt
					perfRangeSink = enc.FinalRange()
				}
			})
		}
	}
}

func TestPerfSILKHybridComplexityRegression(t *testing.T) {
	want := map[string]string{
		"c0/silk/mono/12k/cbr":       "e86bc0701aa5fda3bfe3cc277d4afbba364aad5acddc0a1a8dd6bcfc21adc09a",
		"c0/silk/mono/12k/vbr":       "9cf3efb1e6580a5f040c21c7e6da6b463e5f2f72976cb01117d127004bb818c6",
		"c0/silk/stereo/12k/cbr":     "158ed6b6964491ed4b30953fdd82224d1577163b6a6b68a139f1522b7f95f284",
		"c0/silk/stereo/24k_wb/cbr":  "deaeb375ed2e79c238f7599deaead758685502cb0bb82061de13a691d364deb5",
		"c0/silk/stereo/24k_wb/vbr":  "5d31998695de081fcecfe8121726a6f730975853789974c9b2f08fa936dce791",
		"c0/hybrid/mono/24k/cbr":     "707d57a4682a510296164cabe0f0f8cac37631799c02cef0cc622e2616bf92fa",
		"c0/hybrid/mono/24k/vbr":     "c2bc4dbff7c76d9e5fc682ff437ed2caefe632488726387f99c69494b1bd17ad",
		"c0/hybrid/stereo/36k/cbr":   "37f3a06dbd043ffa32903393549d5050ae1d3eddb7370b86488a5cf49f5a0f65",
		"c0/hybrid/stereo/36k/vbr":   "6d7e8f6362ba3203ece71a7c541a11ed751707b373376d5283cac349b7d8eb58",
		"c5/silk/mono/12k/cbr":       "9b5d7e63a4541dca9101a7e83ce12aa1673933f01c78b329833aa25689203ecd",
		"c5/silk/mono/12k/vbr":       "0e85f7a821bb1bf92470cd9d862181ba6aacbdfbd656715d1751fe12be272438",
		"c5/silk/stereo/12k/cbr":     "7bb33b38f8129ef0c66d5488219098abd9d0992eca2141eadd62496ed27647a8",
		"c5/silk/stereo/24k_wb/cbr":  "1d710f68f4220cc17350cb20937b72fcffa97aba27cf1a9a52d78a989fa2ff53",
		"c5/silk/stereo/24k_wb/vbr":  "d31fa847ad37b37da1504f7c068d120bfcdd23e57248880aabb9023c2c26344f",
		"c5/hybrid/mono/24k/cbr":     "b2eeef34f100ed56f0f1151adb5d61feafcff5e451d96844639e8858a484466c",
		"c5/hybrid/mono/24k/vbr":     "e5c922bc1a66d0ec4035e0f2c89cf0e0f84a1f7e08da8235a3d5c4d2e86935a5",
		"c5/hybrid/stereo/36k/cbr":   "c0ff5d552ca4727c71420a1063d8fc09362c0973514293d08a1b1e568e981678",
		"c5/hybrid/stereo/36k/vbr":   "f4237654e3a820d6df841e1239e1e31180f0af47f52b7a24673a8023d559462e",
		"c10/silk/mono/12k/cbr":      "e4f5a2fafb85ec98ab38634927e0af972cf2992aac6a3ed72e1d597f7d1762ef",
		"c10/silk/mono/12k/vbr":      "1a1ceb8752c377255a3de7ef6a56ea6930c0ae46eea63fe0d0f38842a64af51c",
		"c10/silk/stereo/12k/cbr":    "17f55dfe248a4942f59a23cb6399719d74d53912e2215368fd9243470d61bda1",
		"c10/silk/stereo/24k_wb/cbr": "234a59530ce722071c72dc82a21090bafe18099a3103480dcb23502485235849",
		"c10/silk/stereo/24k_wb/vbr": "ecac4db3cb3c888f7f976388fb3f2cc0206ec9195e444bd6db2632242461d618",
		"c10/hybrid/mono/24k/cbr":    "dec37cd7641620ebcfbaf0293063ec25679e9bb92298363a74758f6cd939e80b",
		"c10/hybrid/mono/24k/vbr":    "06011187f26400ad7a19b6edbfdbade69e4a4107bd141b3638ef6473efdc5622",
		"c10/hybrid/stereo/36k/cbr":  "8067e85ad245e7449df6563cb5126f0ee98837a28820b7180f112f66889e32cd",
		"c10/hybrid/stereo/36k/vbr":  "832a9775d35052e83a7db8e39f68ccee21d46dee284a1b8aa3cde7b3a375f3a6",
	}
	for _, complexity := range []int{0, 5, 10} {
		for _, wl := range silkHybridWorkloads() {
			key := fmt.Sprintf("c%d/%s", complexity, wl.name)
			t.Run(key, func(t *testing.T) {
				enc := newSILKHybridEncoder(t, wl, complexity)
				dec, err := NewDecoder(perfSampleRate, wl.channels)
				if err != nil {
					t.Fatalf("NewDecoder: %v", err)
				}
				frames := perfInputFrames(perfWorkload{channels: wl.channels, gen: perfSpeechFrame})
				pcmOut := make([]int16, perfFrameSize*wl.channels)
				h := sha256.New()
				var word [4]byte
				var pcmBytes [2]byte
				modes := map[string]int{}
				chCounts := map[int]int{}
				for i, frame := range frames {
					pkt, err := enc.EncodeFloat(frame, perfFrameSize)
					if err != nil {
						t.Fatalf("frame %d: EncodeFloat: %v", i, err)
					}
					modes[strictOpusMode(int(pkt[0]>>3))]++
					ch, err := PacketGetNumChannels(pkt)
					if err != nil {
						t.Fatalf("frame %d: PacketGetNumChannels: %v", i, err)
					}
					chCounts[ch]++
					encRng := enc.FinalRange()
					n, err := dec.Decode(pkt, pcmOut)
					if err != nil {
						t.Fatalf("frame %d: Decode: %v", i, err)
					}
					if n != perfFrameSize {
						t.Fatalf("frame %d: decoded %d samples, want %d", i, n, perfFrameSize)
					}
					if decRng := dec.FinalRange(); decRng != encRng {
						t.Fatalf("frame %d: dec FinalRange=%#x != enc FinalRange=%#x", i, decRng, encRng)
					}
					binary.LittleEndian.PutUint32(word[:], uint32(len(pkt)))
					h.Write(word[:])
					h.Write(pkt)
					binary.LittleEndian.PutUint32(word[:], encRng)
					h.Write(word[:])
					for _, s := range pcmOut {
						binary.LittleEndian.PutUint16(pcmBytes[:], uint16(s))
						h.Write(pcmBytes[:])
					}
				}
				if modes[wl.wantMode] != perfFrames {
					t.Errorf("%s: modes=%v, want all %s", key, modes, wl.wantMode)
				}
				if chCounts[wl.wantStream] != perfFrames {
					t.Errorf("%s: stream channels=%v, want all %d", key, chCounts, wl.wantStream)
				}
				got := fmt.Sprintf("%x", h.Sum(nil))
				if wantDigest, ok := want[key]; !ok {
					t.Errorf("%s: golden %q", key, got)
				} else if got != wantDigest {
					t.Errorf("%s: digest=%s, want %s", key, got, wantDigest)
				}
			})
		}
	}
}

func TestApplyHybridFadesIntoExact(t *testing.T) {
	enc, err := NewEncoder(48000, 2, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	src := make([]float64, 960*2)
	for i := range src {
		src[i] = float64((i%97)-48) / 64.0
	}
	for _, tc := range []struct {
		name            string
		doGain, doWidth bool
		g1, g2          float32
		prevW, currW    int
	}{
		{"gain_only", true, false, 0.75, 0.9, 16384, 16384},
		{"width_only", false, true, 1, 1, 8192, 12288},
		{"gain_and_width", true, true, 0.6, 0.85, 6000, 14000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := append([]float64(nil), src...)
			if tc.doGain {
				applyGainFade(want, tc.g1, tc.g2, 2, 48000)
			}
			if tc.doWidth {
				enc.applyStereoWidthFadeFrom(want, tc.prevW, tc.currW)
			}
			got := make([]float64, len(src))
			enc.applyHybridFadesInto(got, src, tc.doGain, tc.g1, tc.g2, tc.doWidth, tc.prevW, tc.currW)
			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("sample %d: got=%v want=%v", i, got[i], want[i])
				}
			}
		})
	}
}
