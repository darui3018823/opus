package audit

import (
	"encoding/hex"
	"fmt"
	"math/rand"
	"testing"

	opus "github.com/darui3018823/opus"
)

// strictCompare compares every operation's return value, final range,
// last-packet duration, bandwidth, pitch, and bit-exact PCM against the
// plain-C libopus 1.6.1 oracle.
func strictCompare(t testing.TB, cfg decCfg, ops []op, g goDecoder, checkMeta bool) *cmpStats {
	t.Helper()
	ref := runOracle(t, cfg, ops)
	st := &cmpStats{firstDiffOp: -1, firstDiffSample: -1}
	seenSuccess := false
	for i, o := range ops {
		got, err := g.run(o, cfg.ch)
		r := ref[i]
		if o.code == 2 {
			seenSuccess = false
		}
		if o.code != 1 {
			if got.ret != r.ret {
				st.retMismatch++
				if len(st.notes) < 12 {
					st.notes = append(st.notes, fmt.Sprintf("op%d(code=%d,val=%d) ret go=%d(%v) lib=%d", i, o.code, o.val, got.ret, err, r.ret))
				}
				if st.firstDiffOp < 0 {
					st.firstDiffOp = i
					st.firstNote = fmt.Sprintf("ctl code=%d val=%d ret go=%d(%v) lib=%d", o.code, o.val, got.ret, err, r.ret)
				}
			}
			continue
		}
		if r.ret > 0 {
			seenSuccess = true
		}
		st.decOps++
		if got.ret != r.ret {
			st.retMismatch++
			if len(st.notes) < 12 {
				st.notes = append(st.notes, fmt.Sprintf("op%d(fmt=%d,fec=%v,fs=%d,len=%d,pkt=%s) ret go=%d(%v) lib=%d",
					i, o.fmt, o.fec, o.frameSize, len(o.data), shortHex(o.data), got.ret, err, r.ret))
			}
			if st.firstDiffOp < 0 {
				st.firstDiffOp = i
				st.firstNote = fmt.Sprintf("ret go=%d(%v) lib=%d fmt=%d fec=%v fs=%d pkt=%s", got.ret, err, r.ret, o.fmt, o.fec, o.frameSize, shortHex(o.data))
			}
			continue
		}
		// Check FinalRange even on errors, PLC, and FEC.
		if got.rng != r.rng {
			st.rngMis++
			if len(st.notes) < 12 {
				st.notes = append(st.notes, fmt.Sprintf("op%d(ret=%d,fec=%v,plc=%v,pkt=%s) rng go=%08x lib=%08x",
					i, r.ret, o.fec, o.data == nil, shortHex(o.data), got.rng, r.rng))
			}
			if st.firstDiffOp < 0 {
				st.firstDiffOp = i
				st.firstNote = fmt.Sprintf("rng go=%08x lib=%08x ret=%d fec=%v plc=%v pkt=%s", got.rng, r.rng, r.ret, o.fec, o.data == nil, shortHex(o.data))
			}
		}
		if checkMeta {
			// Documented difference: before the first successful decode (and
			// after Reset), Go reports 20ms default duration while libopus reports 0.
			durBeforeFirst := !seenSuccess && r.lastDur == 0 && got.lastDur == cfg.rate/50
			if cfg.kind != 2 && got.lastDur != r.lastDur && !durBeforeFirst {
				st.durMis++
				if len(st.notes) < 12 {
					st.notes = append(st.notes, fmt.Sprintf("op%d(ret=%d,fec=%v,plc=%v) lastDur go=%d lib=%d",
						i, r.ret, o.fec, o.data == nil, got.lastDur, r.lastDur))
				}
				if st.firstDiffOp < 0 {
					st.firstDiffOp = i
					st.firstNote = fmt.Sprintf("lastDur go=%d lib=%d", got.lastDur, r.lastDur)
				}
			}
			bwBeforeFirstPacket := r.bw == 0 && got.bw == -1000
			if cfg.kind != 2 && got.bw != r.bw && !bwBeforeFirstPacket {
				st.bwMis++
				if len(st.notes) < 12 {
					st.notes = append(st.notes, fmt.Sprintf("op%d(ret=%d,fec=%v,plc=%v) bw go=%d lib=%d",
						i, r.ret, o.fec, o.data == nil, got.bw, r.bw))
				}
				if st.firstDiffOp < 0 {
					st.firstDiffOp = i
					st.firstNote = fmt.Sprintf("bw go=%d lib=%d", got.bw, r.bw)
				}
			}
			if cfg.kind == 0 && got.pitch != r.pitch {
				st.pitchMis++
				if len(st.notes) < 12 {
					st.notes = append(st.notes, fmt.Sprintf("op%d(ret=%d,fec=%v,plc=%v) pitch go=%d lib=%d",
						i, r.ret, o.fec, o.data == nil, got.pitch, r.pitch))
				}
				if st.firstDiffOp < 0 {
					st.firstDiffOp = i
					st.firstNote = fmt.Sprintf("pitch go=%d lib=%d", got.pitch, r.pitch)
				}
			}
		}
		if r.ret <= 0 {
			st.exactOps++
			continue
		}
		var n, exact int
		var maxAbs float64
		first := -1
		switch o.fmt {
		case fmtI16:
			n = len(r.i16)
			for k := range r.i16 {
				if got.i16[k] == r.i16[k] {
					exact++
				} else {
					d := float64(got.i16[k]) - float64(r.i16[k])
					if d < 0 {
						d = -d
					}
					if d > maxAbs {
						maxAbs = d
					}
					if first < 0 {
						first = k
					}
				}
			}
		case fmtI24:
			n = len(r.i24)
			for k := range r.i24 {
				if got.i24[k] == r.i24[k] {
					exact++
				} else {
					d := float64(got.i24[k]) - float64(r.i24[k])
					if d < 0 {
						d = -d
					}
					if d > maxAbs {
						maxAbs = d
					}
					if first < 0 {
						first = k
					}
				}
			}
		case fmtF32:
			n = len(r.f32)
			for k := range r.f32 {
				if got.f32[k] == r.f32[k] {
					exact++
				} else {
					d := float64(got.f32[k]) - float64(r.f32[k])
					if d < 0 {
						d = -d
					}
					if d > maxAbs {
						maxAbs = d
					}
					if first < 0 {
						first = k
					}
				}
			}
		}
		st.samples += n
		st.exactSamples += exact
		if maxAbs > st.maxAbs {
			st.maxAbs = maxAbs
		}
		if exact == n {
			st.exactOps++
		} else {
			if len(st.notes) < 12 {
				st.notes = append(st.notes, fmt.Sprintf("op%d(fmt=%d,fec=%v,plc=%v,fs=%d,pkt=%s) pcm diff at sample %d maxAbs=%.6g",
					i, o.fmt, o.fec, o.data == nil, o.frameSize, shortHex(o.data), first/cfg.ch, maxAbs))
			}
			if st.firstDiffOp < 0 {
				st.firstDiffOp = i
				st.firstDiffSample = first / cfg.ch
				st.firstNote = fmt.Sprintf("pcm fmt=%d fec=%v plc=%v fs=%d maxAbs=%.6g pkt=%s", o.fmt, o.fec, o.data == nil, o.frameSize, maxAbs, shortHex(o.data))
			}
		}
	}
	return st
}

func shortHex(b []byte) string {
	if b == nil {
		return "nil"
	}
	if len(b) > 24 {
		return hex.EncodeToString(b[:24]) + fmt.Sprintf("...(%d)", len(b))
	}
	return hex.EncodeToString(b)
}

// buildRichPacketPool constructs a diverse packet corpus covering all modes,
// bandwidths, channel counts, frame durations, LBRR/FEC, DTX, redundancy,
// and multi-frame packing.
func buildRichPacketPool(t *testing.T) (valid [][]byte, fecPackets [][]byte) {
	t.Helper()
	for v := 1; v <= 12; v++ {
		for _, p := range loadBit(t, v) {
			if len(p.data) > 0 {
				valid = append(valid, p.data)
			}
		}
	}
	speech48m := audio(t, speechSrc, 48000, 1, 3, 1)
	speech48s := audio(t, speechSrc, 48000, 2, 3, 1)
	music48s := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 3, 2.5)
	specs := []struct {
		pcm        []float32
		ch, app    int
		br, bw, fs int
		fec, dtx   int
		sig        int
		isFEC      bool
	}{
		// SILK NB/MB/WB mono & stereo, 10/20/40/60ms with FEC
		{speech48m, 1, appVOIP, 12000, bwNB, 480, 1, 0, sigVoice, true},
		{speech48m, 1, appVOIP, 14000, 1102, 960, 1, 0, sigVoice, true},
		{speech48m, 1, appVOIP, 20000, bwWB, 1920, 1, 0, sigVoice, true},
		{speech48m, 1, appVOIP, 20000, bwWB, 2880, 1, 0, sigVoice, true},
		{speech48s, 2, appVOIP, 24000, bwWB, 960, 1, 0, sigVoice, true},
		{speech48s, 2, appVOIP, 28000, bwNB, 1920, 1, 0, sigVoice, true},
		// Hybrid SWB/FB mono & stereo 10/20ms with FEC
		{speech48m, 1, appVOIP, 36000, 1104, 480, 1, 0, sigVoice, true},
		{speech48m, 1, appVOIP, 48000, bwFB, 960, 1, 0, sigVoice, true},
		{speech48s, 2, appVOIP, 64000, bwFB, 960, 1, 0, sigVoice, true},
		// DTX packets (1-byte / short frames)
		{speech48m, 1, appVOIP, 16000, bwWB, 960, 1, 1, sigVoice, true},
		// CELT NB/WB/SWB/FB 2.5/5/10/20ms loud
		{music48s, 2, appLowDelay, 96000, bwFB, 120, 0, 0, sigMusic, false},
		{music48s, 2, appLowDelay, 96000, bwFB, 240, 0, 0, sigMusic, false},
		{music48s, 2, appAudio, 64000, bwNB, 480, 0, 0, sigMusic, false},
		{music48s, 2, appAudio, 96000, 1104, 960, 0, 0, sigMusic, false},
	}
	for _, s := range specs {
		enc := oracleEncode(t, encCfg{
			rate: 48000, ch: s.ch, app: s.app, bitrate: s.br, complexity: 9,
			fec: s.fec, loss: 30 * s.fec, vbr: 1, bandwidth: s.bw, dtx: s.dtx,
			signal: s.sig, frameSize: s.fs,
		}, s.pcm)
		for _, p := range enc.packets {
			if len(p) > 0 {
				valid = append(valid, p)
				if s.isFEC {
					fecPackets = append(fecPackets, p)
				}
			}
		}
	}
	return valid, fecPackets
}

// makeMixedMultiFrame builds a valid RFC 6716 code-2 or code-3 VBR packet
// mixing 0-byte, 1-byte, and real frames under the same TOC.
func makeMixedMultiFrame(rng *rand.Rand, base []byte) []byte {
	if len(base) < 3 {
		return base
	}
	tocBase := base[0] &^ 3
	// Extract first frame payload from base if code 0
	var realFrame []byte
	if base[0]&3 == 0 {
		realFrame = base[1:]
	} else {
		_, frames, _, err := opus.PacketParse(base)
		if err != nil || len(frames) == 0 {
			return base
		}
		realFrame = frames[0]
	}
	if len(realFrame) > 250 {
		realFrame = realFrame[:250]
	}
	oneByte := []byte{0x00}
	if len(realFrame) > 0 {
		oneByte = []byte{realFrame[0]}
	}
	switch rng.Intn(4) {
	case 0: // code 2: [1-byte, real]
		out := []byte{tocBase | 2, 1, oneByte[0]}
		out = append(out, realFrame...)
		return out
	case 1: // code 2: [0-byte, real]
		out := []byte{tocBase | 2, 0}
		out = append(out, realFrame...)
		return out
	case 2: // code 2: [real, 1-byte]
		out := []byte{tocBase | 2, byte(len(realFrame))}
		out = append(out, realFrame...)
		out = append(out, oneByte[0])
		return out
	default: // code 3 VBR: [1-byte, real, 0-byte] or [real, 1-byte, real]
		var frames [][]byte
		if rng.Intn(2) == 0 {
			frames = [][]byte{oneByte, realFrame, {}}
		} else {
			frames = [][]byte{realFrame, oneByte, realFrame}
		}
		out := []byte{tocBase | 3, 0x80 | byte(len(frames))}
		for i := 0; i < len(frames)-1; i++ {
			out = append(out, byte(len(frames[i])))
		}
		for _, f := range frames {
			out = append(out, f...)
		}
		return out
	}
}

// TestChaosStatefulSingleStream hammers single-stream decoders across all
// 10 (rate, ch) combinations with long stateful sequences mixing:
// - all modes/bandwidths/channels/durations
// - format switching (int16 / float32 / int24) on the same decoder
// - corrupted, truncated, mutated, and mixed-short multi-frame packets
// - short output buffer errors
// - PLC with varied 2.5ms-multiple durations
// - FEC with varied durations, valid/corrupted/short/CELT packets
// - mid-stream SetGain, SetPhaseInversionDisabled, Reset
func TestChaosStatefulSingleStream(t *testing.T) {
	valid, fecPackets := buildRichPacketPool(t)
	gains := []int{0, 100, -100, 768, -1536, 3072, -4096, 6000, -10000}
	plcMsList := []float64{2.5, 5, 7.5, 10, 12.5, 15, 17.5, 20, 25, 30, 40, 60, 80, 120}

	for _, o := range allOutputs {
		for seed := int64(1); seed <= 3; seed++ {
			t.Run(fmt.Sprintf("%d/%dch/s%d", o.rate, o.ch, seed), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(seed*100000 + int64(o.rate) + int64(o.ch)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op

				for step := 0; step < 1500; step++ {
					fmtChoice := rng.Intn(3) // 0=i16, 1=f32, 2=i24
					roll := rng.Intn(100)
					switch {
					case roll < 3: // SetGain
						ops = append(ops, op{code: 3, val: gains[rng.Intn(len(gains))]})
					case roll < 5: // SetPhaseInversionDisabled
						ops = append(ops, op{code: 4, val: rng.Intn(2)})
					case roll < 6: // Reset
						ops = append(ops, op{code: 2})
					case roll < 18: // PLC with varied duration
						ms := plcMsList[rng.Intn(len(plcMsList))]
						fs := int(ms * float64(o.rate) / 1000.0)
						ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: fs, data: nil})
					case roll < 33: // FEC (mix valid LBRR, any valid, mixed multi-frame, corrupted/truncated)
						ms := plcMsList[rng.Intn(len(plcMsList))]
						fs := int(ms * float64(o.rate) / 1000.0)
						var pkt []byte
						switch rng.Intn(5) {
						case 0, 1:
							pkt = fecPackets[rng.Intn(len(fecPackets))]
						case 2:
							pkt = valid[rng.Intn(len(valid))]
						case 3:
							pkt = makeMixedMultiFrame(rng, fecPackets[rng.Intn(len(fecPackets))])
						default:
							pkt = mutate(rng, fecPackets[rng.Intn(len(fecPackets))])
						}
						ops = append(ops, op{code: 1, fmt: fmtChoice, fec: true, frameSize: fs, data: pkt})
					case roll < 45: // Mixed 0/1-byte + real multi-frame packet
						p := makeMixedMultiFrame(rng, valid[rng.Intn(len(valid))])
						ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: maxFS, data: p})
					case roll < 62: // Corrupted / truncated / random packet
						p := mutate(rng, valid[rng.Intn(len(valid))])
						if len(p) == 0 {
							p = []byte{}
						}
						fs := maxFS
						if fmtChoice != fmtF32 && rng.Intn(4) == 0 {
							// Also exercise short output buffers on int16/int24.
							ms := plcMsList[rng.Intn(6)]
							fs = int(ms * float64(o.rate) / 1000.0)
						}
						ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: fs, data: p})
					case roll < 66 && fmtChoice != fmtF32: // Valid packet with too-small buffer (int16/int24)
						p := valid[rng.Intn(len(valid))]
						fs := o.rate / 400 // 2.5 ms
						ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: fs, data: p})
					default: // Valid packet (abrupt mode/bw/ch/dur switch)
						p := valid[rng.Intn(len(valid))]
						ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: maxFS, data: p})
					}
				}

				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	}
}

// TestChaosExhaustiveTruncation truncates representative packets of every
// mode, bandwidth, channel count, duration, and framing code at EVERY prefix
// length 0..len(pkt) in stateful sequences (both normal decode and FEC).
func TestChaosExhaustiveTruncation(t *testing.T) {
	_, fecPackets := buildRichPacketPool(t)
	// Pick one representative packet per distinct (config, stereo, countCode)
	seen := map[byte]bool{}
	var reps [][]byte
	for v := 1; v <= 12; v++ {
		for _, p := range loadBit(t, v) {
			if len(p.data) >= 4 && len(p.data) <= 120 && !seen[p.data[0]] {
				seen[p.data[0]] = true
				reps = append(reps, p.data)
			}
		}
	}
	for _, p := range fecPackets {
		if len(p) >= 4 && len(p) <= 120 && !seen[p[0]] {
			seen[p[0]] = true
			reps = append(reps, p)
		}
	}
	t.Logf("truncating %d distinct TOC representatives", len(reps))

	for _, o := range []struct{ rate, ch int }{{48000, 2}, {48000, 1}, {16000, 1}, {12000, 2}, {8000, 1}} {
		t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
			t.Parallel()
			cfg, g := newSingle(t, o.rate, o.ch)
			maxFS := 5760 * o.rate / 48000
			fs20 := o.rate / 50
			var ops []op
			ops = append(ops, op{code: 3, val: 512}) // non-zero gain
			for idx, p := range reps {
				// Seed with full valid packet first.
				ops = append(ops, op{code: 1, fmt: idx % 3, frameSize: maxFS, data: p})
				// Every prefix length up to min(len(p), 40) plus tail prefixes.
				for n := 0; n <= len(p); n++ {
					if n > 32 && n < len(p)-8 && n%5 != 0 {
						continue
					}
					prefix := append([]byte(nil), p[:n]...)
					ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: maxFS, data: prefix})
					if n > 0 && n%4 == 0 {
						ops = append(ops, op{code: 1, fmt: fmtI16, fec: true, frameSize: fs20, data: prefix})
					}
				}
				// Follow up with full valid packet to verify post-truncation state.
				ops = append(ops, op{code: 1, fmt: fmtF32, frameSize: maxFS, data: p})
			}
			st := strictCompare(t, cfg, ops, g, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
				t.Errorf("DIFF")
			}
		})
	}
}

// TestChaosMultistreamMalformed tests multistream and projection decoders with
// long stateful sequences mixing valid packets, truncated/corrupted packets,
// PLC, FEC (including short/long frameSize), gain, phase inversion, reset,
// and format switching across multiple sample rates and layouts.
func TestChaosMultistreamMalformed(t *testing.T) {
	type layout struct {
		name              string
		kind, family, ch  int
		rate, br, frameUs int
		app               int
	}
	layouts := []layout{
		{"ms-5.1-48k-voip", 1, 1, 6, 48000, 96000, 20000, appVOIP},
		{"ms-5.1-16k-voip", 1, 1, 6, 16000, 64000, 20000, appVOIP},
		{"ms-3ch-255-8k", 1, 255, 3, 8000, 48000, 20000, appVOIP},
		{"ms-2ch-12k-audio", 1, 1, 2, 12000, 64000, 10000, appAudio},
		{"ms-4ch-24k-audio", 1, 1, 4, 24000, 128000, 20000, appAudio},
		{"proj-4ch-48k", 2, 3, 4, 48000, 128000, 20000, appAudio},
		{"proj-9ch-16k", 2, 3, 9, 16000, 144000, 20000, appAudio},
	}
	gains := []int{0, 512, -1024, 2048}
	plcMsList := []float64{2.5, 5, 10, 20, 40, 60}

	for _, ly := range layouts {
		t.Run(ly.name, func(t *testing.T) {
			t.Parallel()
			fs := ly.rate * ly.frameUs / 1000000
			pcm := multichannel(t, ly.rate, ly.ch, 4)
			enc := oracleEncode(t, encCfg{
				kind: ly.kind, rate: ly.rate, ch: ly.ch, app: ly.app, family: ly.family,
				bitrate: ly.br, complexity: 9, fec: 1, loss: 25, vbr: 1, frameSize: fs,
			}, pcm)

			var cfg decCfg
			var g goDecoder
			if ly.kind == 2 {
				d, err := opus.NewProjectionDecoder(ly.rate, ly.ch, enc.streams, enc.coupled, enc.mapping)
				if err != nil {
					t.Fatal(err)
				}
				cfg = decCfg{kind: 2, rate: ly.rate, ch: ly.ch, streams: enc.streams, coupl: enc.coupled, mapping: enc.mapping}
				g = projDec{d}
			} else {
				d, err := opus.NewMultistreamDecoder(ly.rate, ly.ch, enc.streams, enc.coupled, enc.mapping)
				if err != nil {
					t.Fatal(err)
				}
				cfg = decCfg{kind: 1, rate: ly.rate, ch: ly.ch, streams: enc.streams, coupl: enc.coupled, mapping: enc.mapping}
				g = msDec{d}
			}

			rng := rand.New(rand.NewSource(int64(ly.rate + ly.ch*13 + ly.family*31)))
			maxFS := 5760 * ly.rate / 48000
			var ops []op
			for step := 0; step < 600; step++ {
				fmtChoice := rng.Intn(3)
				roll := rng.Intn(100)
				switch {
				case roll < 4:
					ops = append(ops, op{code: 3, val: gains[rng.Intn(len(gains))]})
				case roll < 6 && ly.kind != 2:
					ops = append(ops, op{code: 4, val: rng.Intn(2)})
				case roll < 8:
					ops = append(ops, op{code: 2})
				case roll < 22:
					ms := plcMsList[rng.Intn(len(plcMsList))]
					pfs := int(ms * float64(ly.rate) / 1000.0)
					ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: pfs, data: nil})
				case roll < 40:
					ms := plcMsList[rng.Intn(len(plcMsList))]
					pfs := int(ms * float64(ly.rate) / 1000.0)
					p := enc.packets[rng.Intn(len(enc.packets))]
					if rng.Intn(3) == 0 {
						p = mutate(rng, p)
					}
					ops = append(ops, op{code: 1, fmt: fmtChoice, fec: true, frameSize: pfs, data: p})
				case roll < 60:
					p := mutate(rng, enc.packets[rng.Intn(len(enc.packets))])
					if len(p) == 0 {
						p = []byte{}
					}
					pfs := maxFS
					if fmtChoice != fmtF32 && rng.Intn(4) == 0 {
						pfs = ly.rate / 200 // 5ms (short buffer)
					}
					ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: pfs, data: p})
				default:
					p := enc.packets[rng.Intn(len(enc.packets))]
					ops = append(ops, op{code: 1, fmt: fmtChoice, frameSize: maxFS, data: p})
				}
			}

			st := strictCompare(t, cfg, ops, g, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() || st.durMis+st.bwMis > 0 {
				t.Errorf("DIFF")
			}
		})
	}
}

// TestChaosTargetedEdgeCases specifically probes tricky libopus corner cases:
//  1. SILK-only inactive frame + trailing redundancy where remaining mainBytes == 1.
//  2. Stereo decoder: mono CELT 20ms -> 10ms/5ms/2.5ms PLC, and stereo 1-byte
//     DTX frame after mono CELT (stream_channels propagation into CELT PLC).
//  3. Extreme gains (-32768, +32767, +16000) across int16/float32/int24.
//  4. Range overrun (OPUS_INTERNAL_ERROR) in CELT, Hybrid, and redundancy,
//     plus multistream overrun on stream 1 after stream 0 succeeds.
//  5. Trailing SILK->CELT and Hybrid->CELT redundancy followed by FEC/PLC/mode switches.
func TestChaosTargetedEdgeCases(t *testing.T) {
	t.Run("silk-redundancy-mainBytes-eq-1", func(t *testing.T) {
		// SILK NB 20ms mono (config 1, toc=0x08): first byte 0x00 means VAD=0, LBRR=0
		// (ec_tell <= 8 even after celt_to_silk bit), so with 4 bytes total
		// redundancy_bytes = 3 and remaining main len = 1.
		for _, toc := range []byte{0x00, 0x08, 0x20, 0x28, 0x40, 0x48, 0x04, 0x4c} {
			for _, b1 := range []byte{0x00, 0x01, 0x08, 0x10, 0x20, 0x40} {
				pkt := []byte{toc, b1, 0xab, 0xcd, 0xef, 0x12, 0x34, 0x56}
				cfg, g := newSingle(t, 48000, 2)
				ops := []op{
					{code: 1, fmt: fmtI16, frameSize: 5760, data: pkt},
					{code: 1, fmt: fmtF32, frameSize: 960, data: nil},
				}
				st := strictCompare(t, cfg, ops, g, true)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("toc=%02x b1=%02x: %s %v", toc, b1, st, st.notes)
				}
			}
		}
	})

	t.Run("celt-plc-stream-channels-switch", func(t *testing.T) {
		// Encode mono CELT 20ms FB and stereo CELT 20ms FB.
		musicM := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 1, 1, 1)
		musicS := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 1, 1)
		monoPkts := oracleEncode(t, encCfg{rate: 48000, ch: 1, app: appAudio, bitrate: 64000, complexity: 9, vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960}, musicM).packets
		stereoPkts := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appAudio, bitrate: 96000, complexity: 9, vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960}, musicS).packets

		for _, rate := range []int{48000, 24000, 16000, 12000, 8000} {
			t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
				cfg, g := newSingle(t, rate, 2)
				maxFS := 5760 * rate / 48000
				fs10 := rate / 100
				fs5 := rate / 200
				fs2_5 := rate / 400
				ops := []op{
					// Warm up mono CELT 20ms on a stereo decoder
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: monoPkts[0]},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: monoPkts[1]},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: monoPkts[2]},
					// Now PLC at 10ms, 5ms, 2.5ms (switches to different LM CELT decoder!)
					{code: 1, fmt: fmtF32, frameSize: fs10, data: nil},
					{code: 1, fmt: fmtF32, frameSize: fs5, data: nil},
					{code: 1, fmt: fmtF32, frameSize: fs2_5, data: nil},
					// Now stereo 1-byte CELT packet (len<=1 -> PLC, but TOC stereo=1!)
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: []byte{0xfc}},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: []byte{0xfc, 0x00}},
					// Follow with stereo packet, then mono 1-byte packet!
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: stereoPkts[3]},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: stereoPkts[4]},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: []byte{0xf8}}, // mono CELT 20ms 0-byte
					{code: 1, fmt: fmtF32, frameSize: fs10, data: nil},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: monoPkts[5]},
					// Also 1-byte SILK stereo packet after mono CELT!
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: []byte{0x4c}},
					{code: 1, fmt: fmtF32, frameSize: maxFS, data: stereoPkts[6]},
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("extreme-gains-all-formats", func(t *testing.T) {
		pk := loadBit(t, 5)
		pkCelt := loadBit(t, 1)
		for _, gain := range []int{-32768, -16384, -3072, 0, 1536, 6144, 16384, 32767} {
			for _, f := range []int{fmtI16, fmtF32, fmtI24} {
				t.Run(fmt.Sprintf("g%d/f%d", gain, f), func(t *testing.T) {
					cfg, g := newSingle(t, 48000, 2)
					ops := []op{
						{code: 3, val: gain},
						{code: 1, fmt: f, frameSize: 5760, data: pk[5].data},
						{code: 1, fmt: f, frameSize: 5760, data: pkCelt[5].data}, // SILK/Hyb -> CELT transition with gain!
						{code: 1, fmt: f, frameSize: 5760, data: pk[6].data},     // CELT -> SILK/Hyb transition with gain!
						{code: 1, fmt: f, frameSize: 960, data: nil},             // PLC with gain
						{code: 1, fmt: f, fec: true, frameSize: 960, data: pk[7].data},
						{code: 1, fmt: f, frameSize: 5760, data: pk[8].data},
					}
					st := strictCompare(t, cfg, ops, g, true)
					if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
						t.Errorf("DIFF %s %v", st, st.notes)
					}
				})
			}
		}
	})

	t.Run("celt-and-hybrid-overruns", func(t *testing.T) {
		// Construct packets that trigger CELT range overrun (OPUS_INTERNAL_ERROR)
		// across CELT-only, Hybrid, multi-frame, and SILK/Hybrid redundancy.
		rng := rand.New(rand.NewSource(999))
		cfg, g := newSingle(t, 48000, 2)
		var ops []op
		ops = append(ops, op{code: 3, val: 768})
		// Seed with valid packet
		pk1 := loadBit(t, 1)
		pk5 := loadBit(t, 5)
		ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: 5760, data: pk1[10].data})
		// Short high-entropy CELT/Hybrid frames (2..8 bytes) frequently overrun
		tocs := []byte{0xf8, 0xfc, 0x80, 0x84, 0x60, 0x64, 0x68, 0x6c, 0x70, 0x74, 0x78, 0x7c, 0x48, 0x4c}
		for i := 0; i < 400; i++ {
			toc := tocs[rng.Intn(len(tocs))]
			n := 2 + rng.Intn(10)
			p := make([]byte, 1+n)
			p[0] = toc
			rng.Read(p[1:])
			// Sometimes make it a 2-frame packet [valid, overrun] or [overrun, valid]
			if i%7 == 0 {
				p[0] = (toc &^ 3) | 1
				p = append(p, p[1:]...)
			}
			ops = append(ops, op{code: 1, fmt: i % 3, frameSize: 5760, data: p})
			if i%5 == 0 {
				ops = append(ops, op{code: 1, fmt: i % 3, frameSize: 480, data: nil})
			}
			if i%9 == 0 {
				ops = append(ops, op{code: 1, fmt: i % 3, fec: true, frameSize: 960, data: pk5[(i%20)+1].data})
			}
		}
		st := strictCompare(t, cfg, ops, g, true)
		t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
		if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
			t.Errorf("DIFF")
		}
	})
}

// buildSelfDelimited encodes a single-stream packet (code 0/1/2/3) into
// RFC 6716 Appendix B self-delimited format so arbitrary elementary packets
// can be combined into a multistream packet.
func buildSelfDelimited(p []byte, addPadding int) []byte {
	toc, frames, _, err := opus.PacketParse(p)
	if err != nil || len(frames) == 0 {
		return p
	}
	encLen := func(n int) []byte {
		if n < 252 {
			return []byte{byte(n)}
		}
		b0 := byte(252 + (n & 3))
		b1 := byte((n - int(b0)) >> 2)
		return []byte{b0, b1}
	}
	out := make([]byte, 0, len(p)+8+addPadding)
	if addPadding > 0 || len(frames) > 2 {
		// Code 3 VBR with optional padding
		out = append(out, (toc&0xFC)|3)
		ch := byte(0x80 | len(frames))
		if addPadding > 0 {
			ch |= 0x40
		}
		out = append(out, ch)
		if addPadding > 0 {
			rem := addPadding
			for rem >= 255 {
				out = append(out, 255)
				rem -= 254
			}
			out = append(out, byte(rem))
		}
		for _, f := range frames {
			out = append(out, encLen(len(f))...)
		}
		for _, f := range frames {
			out = append(out, f...)
		}
		for range addPadding {
			out = append(out, 0)
		}
		return out
	}
	switch len(frames) {
	case 1:
		out = append(out, toc&0xFC)
		out = append(out, encLen(len(frames[0]))...)
		out = append(out, frames[0]...)
	case 2:
		if len(frames[0]) == len(frames[1]) {
			out = append(out, (toc&0xFC)|1)
			out = append(out, encLen(len(frames[0]))...)
			out = append(out, frames[0]...)
			out = append(out, frames[1]...)
		} else {
			out = append(out, (toc&0xFC)|2)
			out = append(out, encLen(len(frames[0]))...)
			out = append(out, encLen(len(frames[1]))...)
			out = append(out, frames[0]...)
			out = append(out, frames[1]...)
		}
	}
	return out
}

// TestChaosMultistreamMixedModesAndLayouts tests custom multistream layouts
// (duplicate mappings, muted 255 channels, unused coded channels), mixed-mode
// elementary streams (e.g. 20ms SILK + 2x10ms SILK + 20ms CELT + overrun),
// self-delimited padding, and ProjectionDecoder with channels < codedChannels.
func TestChaosMultistreamMixedModesAndLayouts(t *testing.T) {
	speechM := audio(t, speechSrc, 48000, 1, 2, 1)
	speechS := audio(t, speechSrc, 48000, 2, 2, 1)
	musicS := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 2, 2.5)

	silk20m := oracleEncode(t, encCfg{rate: 48000, ch: 1, app: appVOIP, bitrate: 16000, complexity: 9, fec: 1, loss: 30, vbr: 1, bandwidth: bwWB, signal: sigVoice, frameSize: 960}, speechM).packets
	silk10s := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appVOIP, bitrate: 28000, complexity: 9, fec: 1, loss: 30, vbr: 1, bandwidth: bwWB, signal: sigVoice, frameSize: 480}, speechS).packets
	hyb20s := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appVOIP, bitrate: 48000, complexity: 9, fec: 1, loss: 30, vbr: 1, bandwidth: bwFB, signal: sigVoice, frameSize: 960}, speechS).packets
	celt20s := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appAudio, bitrate: 96000, complexity: 9, vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960}, musicS).packets

	// Pack pairs of 10ms SILK frames into 20ms 2-frame packets.
	var silk2x10s [][]byte
	for i := 0; i+1 < len(silk10s); i += 2 {
		f0, f1 := silk10s[i][1:], silk10s[i+1][1:]
		if silk10s[i][0] == silk10s[i+1][0] && len(f0) < 252 {
			p := []byte{(silk10s[i][0] &^ 3) | 2, byte(len(f0))}
			p = append(p, f0...)
			p = append(p, f1...)
			silk2x10s = append(silk2x10s, p)
		}
	}

	// Build 3-stream 20ms packets mixing modes, padding, short frames, and overruns.
	makeMS3 := func(s0, s1, s2 []byte, pad0, pad1 int) []byte {
		var out []byte
		out = append(out, buildSelfDelimited(s0, pad0)...)
		out = append(out, buildSelfDelimited(s1, pad1)...)
		out = append(out, s2...)
		return out
	}

	layouts := []struct {
		name    string
		rate    int
		ch      int
		streams int
		coupled int
		mapping []byte
	}{
		{"dup-and-muted-48k", 48000, 6, 3, 2, []byte{0, 255, 0, 1, 4, 255}},
		{"unused-coded-16k", 16000, 3, 3, 2, []byte{0, 2, 4}},
		{"muted-only-8k", 8000, 2, 3, 2, []byte{255, 255}},
		{"dup-all-24k", 24000, 5, 3, 2, []byte{1, 1, 3, 4, 0}},
		{"dup-12k", 12000, 4, 3, 2, []byte{2, 3, 4, 255}},
	}

	for _, ly := range layouts {
		t.Run(ly.name, func(t *testing.T) {
			t.Parallel()
			d, err := opus.NewMultistreamDecoder(ly.rate, ly.ch, ly.streams, ly.coupled, ly.mapping)
			if err != nil {
				t.Fatal(err)
			}
			cfg := decCfg{kind: 1, rate: ly.rate, ch: ly.ch, streams: ly.streams, coupl: ly.coupled, mapping: ly.mapping}
			rng := rand.New(rand.NewSource(int64(ly.rate + ly.ch*17)))
			maxFS := 5760 * ly.rate / 48000
			fs20 := ly.rate / 50
			fs10 := ly.rate / 100
			fs40 := ly.rate / 25
			var ops []op
			for i := 0; i < 300; i++ {
				if i%40 == 10 {
					ops = append(ops, op{code: 3, val: []int{0, 768, -1536, 2048}[rng.Intn(4)]})
				}
				if i%60 == 25 {
					ops = append(ops, op{code: 4, val: rng.Intn(2)})
				}
				if i%90 == 89 {
					ops = append(ops, op{code: 2})
				}
				s0 := silk2x10s[i%len(silk2x10s)]
				s1 := hyb20s[i%len(hyb20s)]
				s2 := silk20m[i%len(silk20m)]
				if i%3 == 0 {
					s0 = celt20s[i%len(celt20s)]
				}
				if i%5 == 0 {
					s1 = []byte{0xfc} // 0-byte 20ms CELT frame
				}
				if i%11 == 0 {
					// Overrun-prone 2-byte CELT frame on stream 1 after valid stream 0!
					s1 = []byte{0xfc, 0xff, 0xff, 0xaa, 0x55}
				}
				pad0, pad1 := 0, 0
				if i%4 == 0 {
					pad0 = 1 + rng.Intn(12)
				}
				if i%7 == 0 {
					pad1 = 260 // multi-byte padding count (>254)
				}
				pkt := makeMS3(s0, s1, s2, pad0, pad1)
				f := i % 3
				switch i % 6 {
				case 0:
					ops = append(ops, op{code: 1, fmt: f, frameSize: fs20, data: nil})
				case 1:
					// FEC with 20ms (matches 20ms total; stream 0 may be 2x10ms -> prefix PLC + 10ms FEC!)
					ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs20, data: pkt})
				case 2:
					// FEC with 40ms (> 20ms packet duration)
					ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs40, data: pkt})
				case 3:
					// FEC with 10ms (< 20ms packet duration -> ErrBufferTooSmall!)
					ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs10, data: pkt})
				default:
					ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: pkt})
				}
			}
			st := strictCompare(t, cfg, ops, msDec{d}, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() || st.durMis+st.bwMis > 0 {
				t.Errorf("DIFF")
			}
		})
	}

	// ProjectionDecoder with fewer output channels than coded channels (partial demixing)
	// plus loud gain + soft-clip + PLC + FEC across int16/float32/int24.
	t.Run("projection-partial-channels-and-gain", func(t *testing.T) {
		for _, rate := range []int{48000, 16000, 8000} {
			t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
				t.Parallel()
				fs := rate / 50
				pcm := multichannel(t, rate, 4, 3)
				enc := oracleEncode(t, encCfg{
					kind: 2, rate: rate, ch: 4, app: appAudio, family: 3,
					bitrate: 128000, complexity: 9, fec: 1, loss: 20, vbr: 1, frameSize: fs,
				}, pcm)
				// Build a 2-row x 4-col demixing matrix (channels=2 < coded=4)
				outCh := 2
				codedCh := enc.streams + enc.coupled
				matBytes := make([]byte, outCh*codedCh*2)
				// Copy first 2 rows from each column of enc.mapping (which is 4 rows x codedCh cols)
				for col := 0; col < codedCh; col++ {
					for row := 0; row < outCh; row++ {
						srcOff := (col*4 + row) * 2
						dstOff := (col*outCh + row) * 2
						matBytes[dstOff] = enc.mapping[srcOff]
						matBytes[dstOff+1] = enc.mapping[srcOff+1]
					}
				}
				d, err := opus.NewProjectionDecoder(rate, outCh, enc.streams, enc.coupled, matBytes)
				if err != nil {
					t.Fatal(err)
				}
				cfg := decCfg{kind: 2, rate: rate, ch: outCh, streams: enc.streams, coupl: enc.coupled, mapping: matBytes}
				maxFS := 5760 * rate / 48000
				var ops []op
				ops = append(ops, op{code: 3, val: 2048}) // +8dB to provoke soft-clip + wrapping
				for i, p := range enc.packets {
					f := i % 3
					switch i % 7 {
					case 2:
						ops = append(ops, op{code: 1, fmt: f, frameSize: fs, data: nil})
					case 4:
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs, data: p})
					case 5:
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs / 2, data: p})
					default:
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: p})
					}
				}
				st := strictCompare(t, cfg, ops, projDec{d}, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() {
					t.Errorf("DIFF")
				}
			})
		}
	})
}

// TestChaosPureRandomBitstreams feeds thousands of completely random &
// TOC-sweeping packets (covering all 32 configs, stereo 0/1, count codes 0..3,
// lengths 0..160) into stateful decoders across all 5 sample rates, both
// channel counts, all 3 formats, mixing PLC, FEC, gain, phase inversion, reset.
func TestChaosPureRandomBitstreams(t *testing.T) {
	gains := []int{0, -2048, 1024, 3072, -32768}
	plcMs := []float64{2.5, 5, 7.5, 10, 12.5, 15, 20, 30, 40, 60, 120}

	for _, o := range allOutputs {
		t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(int64(o.rate*10 + o.ch*777)))
			cfg, g := newSingle(t, o.rate, o.ch)
			maxFS := 5760 * o.rate / 48000
			var ops []op

			// 6,000 random ops per (rate, ch) = 60,000 ops total across all 10 configs.
			for step := 0; step < 6000; step++ {
				f := rng.Intn(3)
				roll := rng.Intn(100)
				switch {
				case roll < 2:
					ops = append(ops, op{code: 3, val: gains[rng.Intn(len(gains))]})
				case roll < 4:
					ops = append(ops, op{code: 4, val: rng.Intn(2)})
				case roll < 5:
					ops = append(ops, op{code: 2})
				case roll < 15:
					ms := plcMs[rng.Intn(len(plcMs))]
					ops = append(ops, op{code: 1, fmt: f, frameSize: int(ms * float64(o.rate) / 1000.0), data: nil})
				case roll < 30:
					// FEC with random packet covering every TOC config
					ms := plcMs[rng.Intn(len(plcMs))]
					n := 1 + rng.Intn(80)
					p := make([]byte, n)
					rng.Read(p)
					if rng.Intn(2) == 0 {
						// Force code 0 so more random packets pass framing and reach SILK/CELT
						p[0] &^= 3
					}
					ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: int(ms * float64(o.rate) / 1000.0), data: p})
				default:
					// Random packet, heavily biased toward valid framing (code 0/1/2/3)
					// so we deeply exercise SILK, Hybrid, CELT, and redundancy decoders!
					var p []byte
					switch rng.Intn(5) {
					case 0: // Pure arbitrary bytes (tests framing parser too)
						n := rng.Intn(100)
						p = make([]byte, n)
						rng.Read(p)
					case 1, 2: // Code 0 (single frame, guaranteed valid framing for len 1..160)
						n := 1 + rng.Intn(120)
						p = make([]byte, n)
						rng.Read(p)
						p[0] &^= 3
					case 3: // Code 1 (2 equal CBR frames)
						frameLen := rng.Intn(60)
						p = make([]byte, 1+2*frameLen)
						rng.Read(p)
						p[0] = (p[0] &^ 3) | 1
					default: // Code 2 (2 VBR frames, often mixing 0/1-byte with random)
						l0 := rng.Intn(40)
						if rng.Intn(3) == 0 {
							l0 = rng.Intn(2) // 0 or 1 byte!
						}
						l1 := rng.Intn(40)
						if rng.Intn(3) == 0 {
							l1 = rng.Intn(2)
						}
						p = make([]byte, 2+l0+l1)
						rng.Read(p)
						p[0] = (p[0] &^ 3) | 2
						p[1] = byte(l0)
					}
					ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: p})
				}
			}

			st := strictCompare(t, cfg, ops, g, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
				t.Errorf("DIFF")
			}
		})
	}
}

// TestChaosErrorArgMatrix tests invalid/edge frameSize arguments on single,
// multistream, and projection decoders for decode, PLC, and FEC.
func TestChaosErrorArgMatrix(t *testing.T) {
	pk20 := loadBit(t, 5)[10].data // 20ms hybrid
	badPkt := []byte{0xff, 0x00}   // invalid code-3 count=0
	sizes := []int{1, 10, 100, 119, 120, 121, 240, 480, 960, 1920, 5760, 5761, 6000, 11520}

	t.Run("single-fec-and-plc", func(t *testing.T) {
		for _, fs := range sizes {
			for _, tc := range []struct {
				name string
				fec  bool
				data []byte
			}{
				{"plc", false, nil},
				{"fec-valid", true, pk20},
				{"fec-bad", true, badPkt},
			} {
				cfg, g := newSingle(t, 48000, 2)
				ops := []op{
					{code: 1, fmt: fmtI16, frameSize: 5760, data: pk20},
					{code: 1, fmt: fmtI16, fec: tc.fec, frameSize: fs, data: tc.data},
					{code: 1, fmt: fmtI16, frameSize: 5760, data: pk20},
				}
				st := strictCompare(t, cfg, ops, g, true)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("%s fs=%d: %s %v", tc.name, fs, st, st.notes)
				}
			}
		}
	})

	t.Run("multistream-fec-and-plc", func(t *testing.T) {
		msPkt := append(buildSelfDelimited(pk20, 0), pk20...)
		for _, fs := range sizes {
			for _, tc := range []struct {
				name string
				fec  bool
				data []byte
			}{
				{"plc", false, nil},
				{"fec-valid", true, msPkt},
				{"fec-bad", true, badPkt},
			} {
				d, err := opus.NewMultistreamDecoder(48000, 2, 2, 0, []byte{0, 1})
				if err != nil {
					t.Fatal(err)
				}
				cfg := decCfg{kind: 1, rate: 48000, ch: 2, streams: 2, coupl: 0, mapping: []byte{0, 1}}
				ops := []op{
					{code: 1, fmt: fmtI16, frameSize: 5760, data: msPkt},
					{code: 1, fmt: fmtI16, fec: tc.fec, frameSize: fs, data: tc.data},
					{code: 1, fmt: fmtI16, frameSize: 5760, data: msPkt},
				}
				st := strictCompare(t, cfg, ops, msDec{d}, true)
				if !st.exact() || st.durMis+st.bwMis > 0 {
					t.Errorf("%s fs=%d: %s %v", tc.name, fs, st, st.notes)
				}
			}
		}
	})

	t.Run("projection-fec-and-plc", func(t *testing.T) {
		pcm := multichannel(t, 48000, 4, 0.2)
		enc := oracleEncode(t, encCfg{kind: 2, rate: 48000, ch: 4, app: appAudio, family: 3, bitrate: 128000, complexity: 9, fec: 1, loss: 20, vbr: 1, frameSize: 960}, pcm)
		projPkt := enc.packets[0]
		for _, fs := range sizes {
			for _, tc := range []struct {
				name string
				fec  bool
				data []byte
			}{
				{"plc", false, nil},
				{"fec-valid", true, projPkt},
				{"fec-bad", true, badPkt},
			} {
				d, err := opus.NewProjectionDecoder(48000, 4, enc.streams, enc.coupled, enc.mapping)
				if err != nil {
					t.Fatal(err)
				}
				cfg := decCfg{kind: 2, rate: 48000, ch: 4, streams: enc.streams, coupl: enc.coupled, mapping: enc.mapping}
				ops := []op{
					{code: 1, fmt: fmtI16, frameSize: 5760, data: projPkt},
					{code: 1, fmt: fmtI16, fec: tc.fec, frameSize: fs, data: tc.data},
					{code: 1, fmt: fmtI16, frameSize: 5760, data: projPkt},
				}
				st := strictCompare(t, cfg, ops, projDec{d}, true)
				if !st.exact() {
					t.Errorf("%s fs=%d: %s %v", tc.name, fs, st, st.notes)
				}
			}
		}
	})
}

func TestChaosHeavyHunt(t *testing.T) {
	// 1. Heavy SILK/Hybrid/Redundancy/FEC/PLC random hunt (all 5 rates x 2 ch).
	// Specifically biases TOC configs 0..15 (SILK NB/MB/WB 10/20/40/60ms +
	// Hybrid SWB/FB 10/20ms) and lengths 2..140 so redundancy, LBRR, 40/60ms
	// multi-subframe stereo, rate switches, and PLC/FEC bursts trigger constantly.
	t.Run("silk-hybrid-heavy", func(t *testing.T) {
		plcMs := []float64{2.5, 5, 7.5, 10, 12.5, 15, 17.5, 20, 25, 30, 40, 60, 80, 120}
		gains := []int{0, 0, 0, 512, -1024, 3072, -8192, 16384, -32768}
		for _, o := range allOutputs {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(int64(o.rate*131 + o.ch*997 + 42)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op
				for step := 0; step < 12000; step++ {
					f := rng.Intn(3)
					roll := rng.Intn(100)
					switch {
					case roll < 2:
						ops = append(ops, op{code: 3, val: gains[rng.Intn(len(gains))]})
					case roll < 3:
						ops = append(ops, op{code: 4, val: rng.Intn(2)})
					case roll < 4:
						ops = append(ops, op{code: 2})
					case roll < 18:
						ms := plcMs[rng.Intn(len(plcMs))]
						ops = append(ops, op{code: 1, fmt: f, frameSize: int(ms * float64(o.rate) / 1000.0), data: nil})
					case roll < 38:
						// FEC with SILK/Hybrid TOC (0..15) + random payload (triggers LBRR decoding!)
						ms := plcMs[rng.Intn(len(plcMs))]
						n := 2 + rng.Intn(90)
						p := make([]byte, n)
						rng.Read(p)
						cfgByte := byte(rng.Intn(16))<<3 | byte(rng.Intn(2))<<2
						if n > 3 && rng.Intn(4) == 0 {
							cfgByte |= 2 // code 2
							p[1] = byte(rng.Intn(min(n-2, 40)))
						}
						p[0] = cfgByte
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: int(ms * float64(o.rate) / 1000.0), data: p})
					default:
						// SILK (0..11), Hybrid (12..15), or occasional CELT (16..31) for mode switches
						var toc byte
						if rng.Intn(5) == 0 {
							toc = byte(16+rng.Intn(16))<<3 | byte(rng.Intn(2))<<2
						} else {
							toc = byte(rng.Intn(16))<<3 | byte(rng.Intn(2))<<2
						}
						n := 1 + rng.Intn(110)
						if rng.Intn(6) == 0 {
							n = 1 + rng.Intn(6) // very short / 1-byte / overrun-prone
						}
						p := make([]byte, n)
						rng.Read(p)
						p[0] = toc
						// Occasionally make code 2 mixing 0/1-byte with real
						if n >= 5 && rng.Intn(6) == 0 {
							p[0] |= 2
							if rng.Intn(2) == 0 {
								p[1] = byte(rng.Intn(2))
							} else {
								p[1] = byte(n - 2 - rng.Intn(2))
							}
						}
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: p})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	// 2. Heavy CELT-focused random hunt (configs 16..31, all lengths 1..300,
	// multi-frame code 0/1/2/3, PLC bursts, phase inversion, extreme gain).
	t.Run("celt-heavy", func(t *testing.T) {
		plcMs := []float64{2.5, 5, 7.5, 10, 12.5, 15, 20, 40, 60}
		gains := []int{0, 0, 1024, -2048, 6144, -16384}
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {48000, 1}, {24000, 2}, {16000, 2}, {12000, 1}, {8000, 2}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(int64(o.rate*251 + o.ch*577 + 99)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op
				for step := 0; step < 10000; step++ {
					f := rng.Intn(3)
					roll := rng.Intn(100)
					switch {
					case roll < 2:
						ops = append(ops, op{code: 3, val: gains[rng.Intn(len(gains))]})
					case roll < 5:
						ops = append(ops, op{code: 4, val: rng.Intn(2)})
					case roll < 6:
						ops = append(ops, op{code: 2})
					case roll < 22:
						ms := plcMs[rng.Intn(len(plcMs))]
						ops = append(ops, op{code: 1, fmt: f, frameSize: int(ms * float64(o.rate) / 1000.0), data: nil})
					default:
						toc := byte(16+rng.Intn(16))<<3 | byte(rng.Intn(2))<<2
						n := 2 + rng.Intn(260)
						if rng.Intn(5) == 0 {
							n = 1 + rng.Intn(12) // very short / silence / overrun
						}
						p := make([]byte, n)
						rng.Read(p)
						p[0] = toc
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: p})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	// 3. Loud signal with extreme gain (+32767) across all formats (int16/float32/int24).
	t.Run("loud-extreme-gain-int24", func(t *testing.T) {
		musicS := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 0.5, 4.0)
		pkts := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appAudio, bitrate: 128000, complexity: 9, vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960}, musicS).packets
		for _, gain := range []int{4096, 8192, 12000, 16384, 24000, 32767, -32768} {
			for _, f := range []int{fmtI16, fmtF32, fmtI24} {
				t.Run(fmt.Sprintf("g%d/f%d", gain, f), func(t *testing.T) {
					cfg, g := newSingle(t, 48000, 2)
					ops := []op{{code: 3, val: gain}}
					for _, p := range pkts[:6] {
						ops = append(ops, op{code: 1, fmt: f, frameSize: 5760, data: p})
					}
					st := strictCompare(t, cfg, ops, g, true)
					if !st.exact() {
						t.Errorf("DIFF %s %v", st, st.notes)
					}
				})
			}
		}
	})
}

// buildCode3Packet builds an RFC 6716 code-3 packet (CBR or VBR) with optional
// padding bytes (arbitrary contents, including >254 multi-byte length coding).
func buildCode3Packet(toc byte, frames [][]byte, vbr bool, padBytes []byte) []byte {
	out := make([]byte, 0, 2+len(padBytes)+len(frames)*4)
	out = append(out, (toc&0xFC)|3)
	ch := byte(len(frames) & 0x3F)
	if vbr {
		ch |= 0x80
	}
	if len(padBytes) > 0 {
		ch |= 0x40
	}
	out = append(out, ch)
	if len(padBytes) > 0 {
		rem := len(padBytes)
		for rem >= 255 {
			out = append(out, 255)
			rem -= 254
		}
		out = append(out, byte(rem))
	}
	if vbr {
		for i := 0; i < len(frames)-1; i++ {
			n := len(frames[i])
			if n < 252 {
				out = append(out, byte(n))
			} else {
				b0 := byte(252 + (n & 3))
				b1 := byte((n - int(b0)) >> 2)
				out = append(out, b0, b1)
			}
		}
	}
	for _, f := range frames {
		out = append(out, f...)
	}
	out = append(out, padBytes...)
	return out
}

// TestChaosDeepCorners probes dark corners not covered by random code-0/2 tests:
// - Code-3 1..48 frames (CBR/VBR, >120ms rejection, huge padding, mixed 0/1-byte/overrun/valid)
// - Frame length boundaries 251, 252, 253, 1274, 1275, 1276 bytes
// - Extreme byte patterns (0x00, 0xFF, 0x55, 0xAA, 0x7F, 0x80) + 30-frame PLC bursts + >120ms PLC/FEC
// - Single-bit flips across every mode/bandwidth/duration/channel
// - Pure-random self-delimited multistream & projection chaos (including extreme gain & overruns)
func TestChaosDeepCorners(t *testing.T) {
	t.Run("code3-and-length-boundaries", func(t *testing.T) {
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {48000, 1}, {24000, 1}, {16000, 2}, {12000, 2}, {8000, 1}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(int64(o.rate + o.ch*99)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op
				ops = append(ops, op{code: 3, val: 1024})

				// Frame size boundary lengths: 251, 252, 253, 1274, 1275, 1276 (1276 must reject!)
				for _, toc := range []byte{0x08, 0x4c, 0x78, 0xf8, 0xfc} {
					for _, flen := range []int{0, 1, 2, 251, 252, 253, 1274, 1275, 1276} {
						p := make([]byte, 1+flen)
						p[0] = toc
						rng.Read(p[1:])
						ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: maxFS, data: p})
						// Also code-1 two equal frames
						p1 := make([]byte, 1+2*flen)
						p1[0] = (toc &^ 3) | 1
						rng.Read(p1[1:])
						ops = append(ops, op{code: 1, fmt: fmtF32, frameSize: maxFS, data: p1})
					}
				}

				// Code-3 48x 2.5ms = 120ms (valid) and 49x 2.5ms = 122.5ms (invalid!),
				// 6x 20ms (valid) and 7x 20ms (invalid!), 2x 60ms (valid) and 3x 60ms (invalid!).
				c3Cases := []struct {
					toc   byte
					count int
					vbr   bool
					pad   int
				}{
					{0x80, 48, false, 0},   // 48 x 2.5ms CELT NB mono CBR
					{0x84, 48, true, 300},  // 48 x 2.5ms CELT NB stereo VBR + >254 padding
					{0x80, 49, false, 0},   // 49 x 2.5ms > 120ms -> invalid
					{0xfc, 6, true, 255},   // 6 x 20ms CELT FB stereo VBR + 255 padding
					{0xfc, 7, false, 0},    // 7 x 20ms > 120ms -> invalid
					{0x4c, 6, true, 510},   // 6 x 20ms SILK WB stereo VBR + 510 padding
					{0x3c, 2, true, 17},    // 2 x 60ms SILK MB stereo VBR + 17 padding
					{0x3c, 3, false, 0},    // 3 x 60ms > 120ms -> invalid
					{0x7c, 6, true, 1},     // 6 x 20ms Hybrid FB stereo VBR + 1 padding
					{0x7c, 0, false, 0},    // count=0 -> invalid
					{0xf8, 1, false, 1024}, // count=1 CBR + 1024 padding
				}
				for idx, c := range c3Cases {
					frames := make([][]byte, c.count)
					for j := range frames {
						var flen int
						if !c.vbr {
							flen = 12
						} else {
							switch j % 4 {
							case 0:
								flen = 0 // 0-byte concealed frame
							case 1:
								flen = 1 // 1-byte concealed frame
							case 2:
								flen = 2 + rng.Intn(4) // short / overrun-prone
							default:
								flen = 10 + rng.Intn(40)
							}
						}
						f := make([]byte, flen)
						rng.Read(f)
						frames[j] = f
					}
					pad := make([]byte, c.pad)
					rng.Read(pad)
					pkt := buildCode3Packet(c.toc, frames, c.vbr, pad)
					ops = append(ops, op{code: 1, fmt: idx % 3, frameSize: maxFS, data: pkt})
					// Also test FEC on code-3 packets!
					ops = append(ops, op{code: 1, fmt: (idx + 1) % 3, fec: true, frameSize: o.rate / 25, data: pkt})
				}

				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("extreme-patterns-and-long-plc-bursts", func(t *testing.T) {
		patterns := []byte{0x00, 0xff, 0x55, 0xaa, 0x7f, 0x80, 0x01, 0xfe}
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {48000, 1}, {16000, 2}, {12000, 1}, {8000, 2}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				fs20 := o.rate / 50
				var ops []op
				// Sweep all 32 TOC configs x stereo(0/1) with extreme byte fills,
				// followed by long PLC bursts and >120ms single-stream PLC/FEC.
				for cfgIdx := 0; cfgIdx < 32; cfgIdx++ {
					pat := patterns[cfgIdx%len(patterns)]
					for stCh := 0; stCh < 2; stCh++ {
						toc := byte(cfgIdx<<3 | stCh<<2)
						p := make([]byte, 24)
						p[0] = toc
						for k := 1; k < len(p); k++ {
							p[k] = pat
						}
						ops = append(ops, op{code: 1, fmt: (cfgIdx + stCh) % 3, frameSize: maxFS, data: p})
						// 10 consecutive PLC calls (mix of odd sizes), plus a 30-frame burst every 8 configs
						burst := 3
						if cfgIdx%8 == 0 && stCh == 1 {
							burst = 30
						}
						for b := 0; b < burst; b++ {
							plcFS := []int{o.rate / 400, o.rate / 200, o.rate * 3 / 400, o.rate / 100, o.rate * 5 / 400, fs20, fs20 * 2}[b%7]
							ops = append(ops, op{code: 1, fmt: b % 3, frameSize: plcFS, data: nil})
						}
						// >120ms single-stream PLC and FEC (140ms = 7 * 20ms)
						if cfgIdx%10 == 0 {
							ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: fs20 * 7, data: nil})
							ops = append(ops, op{code: 1, fmt: fmtF32, fec: true, frameSize: fs20 * 7, data: p})
						}
					}
					if cfgIdx%6 == 0 {
						ops = append(ops, op{code: 3, val: []int{0, 3072, -4096, 16384, -32768}[(cfgIdx/6)%5]})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("single-bit-flip-avalanche", func(t *testing.T) {
		valid, fecPackets := buildRichPacketPool(t)
		// Pick one packet per distinct TOC config (0..31)
		byCfg := make([][]byte, 32)
		for _, p := range append(append([][]byte(nil), fecPackets...), valid...) {
			c := int(p[0] >> 3)
			if byCfg[c] == nil && len(p) >= 6 && len(p) <= 120 {
				byCfg[c] = p
			}
		}
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {16000, 1}, {12000, 2}, {8000, 2}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				fs20 := o.rate / 50
				var ops []op
				ops = append(ops, op{code: 3, val: 768})
				for c, base := range byCfg {
					if base == nil {
						continue
					}
					ops = append(ops, op{code: 1, fmt: c % 3, frameSize: maxFS, data: base})
					limit := min(len(base), 10)
					for byteIdx := 0; byteIdx < limit; byteIdx++ {
						for bit := 0; bit < 8; bit++ {
							mut := append([]byte(nil), base...)
							mut[byteIdx] ^= 1 << uint(bit)
							ops = append(ops, op{code: 1, fmt: (byteIdx + bit) % 3, frameSize: maxFS, data: mut})
							if bit == 0 {
								ops = append(ops, op{code: 1, fmt: fmtI16, fec: true, frameSize: fs20, data: mut})
							}
						}
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("multistream-and-projection-random-selfdelim", func(t *testing.T) {
		// Pure random self-delimited multistream packets + Projection with extreme gains & overruns.
		t.Run("ms-4stream-random", func(t *testing.T) {
			t.Parallel()
			rate, ch, streams, coupled := 48000, 6, 4, 2
			mapping := []byte{0, 4, 1, 2, 3, 5}
			d, err := opus.NewMultistreamDecoder(rate, ch, streams, coupled, mapping)
			if err != nil {
				t.Fatal(err)
			}
			cfg := decCfg{kind: 1, rate: rate, ch: ch, streams: streams, coupl: coupled, mapping: mapping}
			rng := rand.New(rand.NewSource(424242))
			var ops []op
			// 20ms TOC configs across SILK/Hybrid/CELT
			tocs20 := []byte{0x08, 0x0c, 0x28, 0x2c, 0x48, 0x4c, 0x68, 0x6c, 0x78, 0x7c, 0x98, 0x9c, 0xb8, 0xbc, 0xd8, 0xdc, 0xf8, 0xfc}
			for step := 0; step < 1500; step++ {
				f := rng.Intn(3)
				switch rng.Intn(10) {
				case 0:
					ops = append(ops, op{code: 3, val: []int{0, 1536, -3072, 12000, -32768}[rng.Intn(5)]})
				case 1:
					// PLC including >120ms clamp check (6000 -> clamped to 5760!)
					fs := []int{120, 240, 480, 960, 1920, 5760, 6000, 11520}[rng.Intn(8)]
					ops = append(ops, op{code: 1, fmt: f, frameSize: fs, data: nil})
				case 2:
					// Pure random bytes (framing rejection stress)
					p := make([]byte, rng.Intn(40))
					rng.Read(p)
					ops = append(ops, op{code: 1, fmt: f, frameSize: 5760, data: p})
				default:
					// Build a 4-stream packet where each stream has random payload (20ms or mismatched!)
					var pkt []byte
					for s := 0; s < streams; s++ {
						toc := tocs20[rng.Intn(len(tocs20))]
						if rng.Intn(15) == 0 {
							toc = byte(rng.Intn(256)) &^ 3 // occasional mismatched duration
						}
						slen := 1 + rng.Intn(45)
						if rng.Intn(6) == 0 {
							slen = 1 + rng.Intn(4) // 0/1-byte or overrun!
						}
						sp := make([]byte, slen)
						rng.Read(sp)
						sp[0] = toc
						if s < streams-1 {
							pad := 0
							if rng.Intn(5) == 0 {
								pad = rng.Intn(20)
							}
							pkt = append(pkt, buildSelfDelimited(sp, pad)...)
						} else {
							pkt = append(pkt, sp...)
						}
					}
					if rng.Intn(4) == 0 {
						fs := []int{480, 960, 1920, 5760, 6000}[rng.Intn(5)]
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs, data: pkt})
					} else {
						ops = append(ops, op{code: 1, fmt: f, frameSize: 5760, data: pkt})
					}
				}
			}
			st := strictCompare(t, cfg, ops, msDec{d}, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() || st.durMis+st.bwMis > 0 {
				t.Errorf("DIFF")
			}
		})

		t.Run("proj-4ch-extreme-gain-and-random", func(t *testing.T) {
			t.Parallel()
			rate, ch := 48000, 4
			pcm := multichannel(t, rate, ch, 1)
			enc := oracleEncode(t, encCfg{kind: 2, rate: rate, ch: ch, app: appAudio, family: 3, bitrate: 128000, complexity: 9, fec: 1, loss: 20, vbr: 1, frameSize: 960}, pcm)
			d, err := opus.NewProjectionDecoder(rate, ch, enc.streams, enc.coupled, enc.mapping)
			if err != nil {
				t.Fatal(err)
			}
			cfg := decCfg{kind: 2, rate: rate, ch: ch, streams: enc.streams, coupl: enc.coupled, mapping: enc.mapping}
			rng := rand.New(rand.NewSource(737373))
			var ops []op
			for _, gain := range []int{0, 2048, -4096, 16384, 32767, -32768} {
				ops = append(ops, op{code: 3, val: gain})
				for i, p := range enc.packets[:10] {
					f := i % 3
					ops = append(ops, op{code: 1, fmt: f, frameSize: 5760, data: p})
					if i%3 == 0 {
						ops = append(ops, op{code: 1, fmt: f, frameSize: 960, data: nil})
					}
					if i%4 == 0 {
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: 960, data: p})
					}
					if i%5 == 0 {
						ops = append(ops, op{code: 1, fmt: f, frameSize: 5760, data: mutate(rng, p)})
					}
				}
			}
			st := strictCompare(t, cfg, ops, projDec{d}, true)
			t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
			if !st.exact() {
				t.Errorf("DIFF")
			}
		})
	})
}

// TestChaosMaxBitrateAndStereoFEC stresses:
//  1. High-byte-count (300..1275 byte) CELT, Hybrid, and SILK frames across
//     all durations (2.5/5/10/20/40/60ms), bandwidths, and mono/stereo to hit
//     maximum CWRS/PVQ pulse counts, fine quantizers, and bit allocation paths.
//  2. Forced-LBRR 40ms/60ms stereo SILK FEC packets with varied LBRR masks,
//     rate switches, mono<->stereo switches, and gains.
//  3. Loud soft-clipping format-interleaving (int16 <-> float32 <-> int24 <-> PLC <-> FEC).
func TestChaosMaxBitrateAndStereoFEC(t *testing.T) {
	t.Run("max-byte-celt-hybrid-silk", func(t *testing.T) {
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {48000, 1}, {24000, 2}, {16000, 1}, {12000, 2}, {8000, 2}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(int64(o.rate*71 + o.ch*13)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op
				// 1,200 high-byte frames (300..1275 bytes) across all 32 configs x mono/stereo
				for step := 0; step < 1200; step++ {
					toc := byte((step%32)<<3 | ((step / 32) % 2 << 2))
					flen := 300 + rng.Intn(976) // 300..1275
					if step%17 == 0 {
						flen = 1275 // exact RFC 6716 max frame bytes
					}
					p := make([]byte, 1+flen)
					rng.Read(p[1:])
					p[0] = toc
					ops = append(ops, op{code: 1, fmt: step % 3, frameSize: maxFS, data: p})
					if step%11 == 0 {
						ops = append(ops, op{code: 1, fmt: (step + 1) % 3, frameSize: o.rate / 50, data: nil})
					}
					if step%19 == 0 {
						ops = append(ops, op{code: 3, val: []int{0, 1536, -2048, 8192}[(step/19)%4]})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("forced-lbrr-40ms-60ms-stereo-fec", func(t *testing.T) {
		// Configs: 2,3 (NB 40/60), 6,7 (MB 40/60), 10,11 (WB 40/60), plus 0,1,4,5,8,9,12..15.
		// In SILK 40ms/60ms stereo, the first header bits are mid VAD (2 or 3 bits),
		// mid LBRR (1 bit), side VAD (2 or 3 bits), side LBRR (1 bit). Setting byte 1
		// high bits frequently forces LBRR=1 on mid, side, or both!
		silkCfgs := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
		fecMs := []float64{10, 20, 40, 60, 80, 100, 120}
		for _, o := range []struct{ rate, ch int }{{48000, 2}, {24000, 1}, {16000, 2}, {12000, 2}, {8000, 1}} {
			t.Run(fmt.Sprintf("%d/%dch", o.rate, o.ch), func(t *testing.T) {
				t.Parallel()
				rng := rand.New(rand.NewSource(int64(o.rate*53 + o.ch*29)))
				cfg, g := newSingle(t, o.rate, o.ch)
				maxFS := 5760 * o.rate / 48000
				var ops []op
				for step := 0; step < 4000; step++ {
					c := silkCfgs[rng.Intn(len(silkCfgs))]
					stBit := byte(rng.Intn(2))
					// Bias heavily toward 40ms/60ms stereo
					if rng.Intn(2) == 0 {
						c = []byte{2, 3, 6, 7, 10, 11}[rng.Intn(6)]
						stBit = 1
					}
					n := 20 + rng.Intn(120)
					p := make([]byte, n)
					rng.Read(p[1:])
					p[0] = (c << 3) | (stBit << 2)
					// Force LBRR bits on ~75% of packets by setting MSB patterns
					if rng.Intn(4) != 0 {
						p[1] |= []byte{0x11, 0x33, 0x55, 0x77, 0xff, 0x24, 0x92}[rng.Intn(7)]
					}
					f := step % 3
					switch step % 5 {
					case 0, 1:
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: p})
					case 2, 3:
						ms := fecMs[rng.Intn(len(fecMs))]
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: int(ms * float64(o.rate) / 1000.0), data: p})
					default:
						ms := fecMs[rng.Intn(len(fecMs))]
						ops = append(ops, op{code: 1, fmt: f, frameSize: int(ms * float64(o.rate) / 1000.0), data: nil})
					}
					if step%50 == 0 {
						ops = append(ops, op{code: 3, val: []int{0, 1024, -1024, 4096}[(step/50)%4]})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("loud-softclip-format-interleaving", func(t *testing.T) {
		musicS := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 2, 4.0)
		pkts := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appAudio, bitrate: 128000, complexity: 9, vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960}, musicS).packets
		speechS := audio(t, speechSrc, 48000, 2, 2, 3.0)
		silkPkts := oracleEncode(t, encCfg{rate: 48000, ch: 2, app: appVOIP, bitrate: 24000, complexity: 9, fec: 1, loss: 30, vbr: 1, bandwidth: bwWB, signal: sigVoice, frameSize: 960}, speechS).packets

		for _, rate := range []int{48000, 24000, 16000, 12000, 8000} {
			t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
				t.Parallel()
				cfg, g := newSingle(t, rate, 2)
				maxFS := 5760 * rate / 48000
				fs20 := rate / 50
				var ops []op
				ops = append(ops, op{code: 3, val: 2048}) // +8dB so softclipMem is always active on int16!
				for i := 0; i < 60; i++ {
					p := pkts[i%len(pkts)]
					if i%4 == 0 {
						p = silkPkts[i%len(silkPkts)]
					}
					switch i % 8 {
					case 0, 1:
						ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: maxFS, data: p})
					case 2: // PLC (int16) must leave softclipMem intact
						ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: fs20, data: nil})
					case 3: // int16 right after PLC
						ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: maxFS, data: p})
					case 4: // float32 clears softclipMem
						ops = append(ops, op{code: 1, fmt: fmtF32, frameSize: maxFS, data: p})
					case 5: // int16 after float32
						ops = append(ops, op{code: 1, fmt: fmtI16, frameSize: maxFS, data: p})
					case 6: // FEC (int16) must leave softclipMem intact
						ops = append(ops, op{code: 1, fmt: fmtI16, fec: true, frameSize: fs20, data: silkPkts[(i+1)%len(silkPkts)]})
					case 7: // int24 clears softclipMem
						ops = append(ops, op{code: 1, fmt: fmtI24, frameSize: maxFS, data: p})
					}
				}
				st := strictCompare(t, cfg, ops, g, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})
}

// TestChaosParityFixReproducers exercises deterministic reproducers for each
// verified libopus 1.6.1 decoder parity fix.
func TestChaosParityFixReproducers(t *testing.T) {
	encOne := func(ch, app, br, bw, fec, sig int) []byte {
		pcm := audio(t, speechSrc, 48000, ch, 0.2, 1.0)
		pkts := oracleEncode(t, encCfg{
			rate: 48000, ch: ch, app: app, bitrate: br, complexity: 9,
			fec: fec, loss: 30 * fec, vbr: 1, bandwidth: bw, signal: sig, frameSize: 960,
		}, pcm).packets
		return pkts[len(pkts)-2]
	}
	silkNBStereo := encOne(2, appVOIP, 16000, bwNB, 1, sigVoice)
	silkWBMono := encOne(1, appVOIP, 20000, bwWB, 1, sigVoice)
	silkWBStereo := encOne(2, appVOIP, 24000, bwWB, 1, sigVoice)
	hybFBStereo := encOne(2, appVOIP, 48000, bwFB, 1, sigVoice)
	celtFBStereo := encOne(2, appAudio, 96000, bwFB, 0, sigMusic)

	// 1. transitionPLC applies decode gain on SILK <-> CELT mode transitions.
	t.Run("transition-plc-gain", func(t *testing.T) {
		for _, rate := range []int{8000, 12000, 16000, 24000, 48000} {
			cfg, g := newSingle(t, rate, 2)
			maxFS := 5760 * rate / 48000
			ops := []op{
				{code: 3, val: 1536}, // +6 dB
				{code: 1, fmt: fmtF32, frameSize: maxFS, data: silkWBStereo},
				{code: 1, fmt: fmtF32, frameSize: maxFS, data: celtFBStereo},
				{code: 1, fmt: fmtI16, frameSize: maxFS, data: silkWBStereo},
				{code: 1, fmt: fmtI24, frameSize: maxFS, data: celtFBStereo},
			}
			st := strictCompare(t, cfg, ops, g, true)
			if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
				t.Errorf("rate=%d: %s %v", rate, st, st.notes)
			}
		}
	})

	// 2. Redundancy 5 ms CELT decoder uses the pooled decoder so cloneState
	// preserves lastCeltDec for subsequent DecodeFEC calls.
	t.Run("redundancy-pool-fec", func(t *testing.T) {
		enc, err := opus.NewEncoder(48000, 1, opus.ApplicationVOIP)
		if err != nil {
			t.Fatal(err)
		}
		_ = enc.SetBitrate(16000)
		_ = enc.SetBandwidth(opus.BandwidthWideband)
		enc.SetSignalType(opus.SignalVoice)
		tone := make([]float32, 960)
		for i := range tone {
			tone[i] = float32(0.3 * float64((i*17)%100-50) / 50.0)
		}
		cfg, g := newSingle(t, 48000, 1)
		var ops []op
		for i := 0; i < 6; i++ {
			if i == 3 {
				enc.SetSignalType(opus.SignalMusic)
				_ = enc.SetBitrate(96000)
			}
			p, err := enc.EncodeFloat32(tone, 960)
			if err != nil {
				t.Fatal(err)
			}
			ops = append(ops, op{code: 1, fmt: fmtF32, frameSize: 5760, data: p})
			if i == 3 {
				// frameSize < packet_frame_size forces CELT PLC via cloneState
				// right after the SILK packet carrying trailing 5 ms redundancy.
				ops = append(ops, op{code: 1, fmt: fmtF32, fec: true, frameSize: 480, data: hybFBStereo})
			}
		}
		st := strictCompare(t, cfg, ops, g, true)
		if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
			t.Errorf("%s %v", st, st.notes)
		}
	})

	// 3. Per-frame SILK and Hybrid setup when a multi-frame packet mixes
	// 0/1-byte concealed frames with real frames.
	t.Run("per-frame-silk-hybrid-setup", func(t *testing.T) {
		silkLeadShort := append([]byte{(silkWBMono[0] &^ 3) | 2, 1, 0x00}, silkWBMono[1:]...)
		silkTrailShort := append([]byte{(silkWBStereo[0] &^ 3) | 2, byte(len(silkWBStereo) - 1)}, silkWBStereo[1:]...)
		silkTrailShort = append(silkTrailShort, 0x00)
		hybLeadShort := append([]byte{(hybFBStereo[0] &^ 3) | 2, 1, 0x00}, hybFBStereo[1:]...)
		cfg, g := newSingle(t, 48000, 2)
		ops := []op{
			{code: 1, fmt: fmtF32, frameSize: 5760, data: silkNBStereo},
			{code: 1, fmt: fmtF32, frameSize: 5760, data: silkLeadShort},
			{code: 1, fmt: fmtF32, frameSize: 5760, data: silkTrailShort},
			{code: 1, fmt: fmtF32, frameSize: 5760, data: celtFBStereo},
			{code: 1, fmt: fmtF32, frameSize: 5760, data: hybLeadShort},
		}
		st := strictCompare(t, cfg, ops, g, true)
		if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
			t.Errorf("%s %v", st, st.notes)
		}
	})

	// 4. SILK stereo MS-to-LR silk_SMULBB / silk_SMLAWB int16 truncation.
	t.Run("silk-stereo-ms-to-lr-wrap", func(t *testing.T) {
		pkt, _ := hex.DecodeString("3c42dd8eaa64307de785d153c4b35f2c8b3b397cb6e8a242547baa79ce8653343ca8d69880ed4f9f53c5e6422461f3182c053c2cbe9486bec80334b2966d20fb")
		for _, rate := range []int{8000, 12000, 16000, 24000, 48000} {
			cfg, g := newSingle(t, rate, 2)
			ops := []op{{code: 1, fmt: fmtI16, frameSize: 5760 * rate / 48000, data: pkt}}
			st := strictCompare(t, cfg, ops, g, true)
			if !st.exact() || st.durMis+st.bwMis+st.pitchMis > 0 {
				t.Errorf("rate=%d: %s %v", rate, st, st.notes)
			}
		}
	})

	// 5. Multistream and Projection FEC duration > frameSize and arg order.
	t.Run("multistream-fec-validation", func(t *testing.T) {
		msPkt := append(buildSelfDelimited(silkWBStereo, 0), silkWBMono...)
		d, err := opus.NewMultistreamDecoder(48000, 3, 2, 1, []byte{0, 1, 2})
		if err != nil {
			t.Fatal(err)
		}
		cfg := decCfg{kind: 1, rate: 48000, ch: 3, streams: 2, coupl: 1, mapping: []byte{0, 1, 2}}
		ops := []op{
			{code: 1, fmt: fmtI16, frameSize: 5760, data: msPkt},
			{code: 1, fmt: fmtF32, fec: true, frameSize: 480, data: msPkt},
			{code: 1, fmt: fmtI16, fec: true, frameSize: 100, data: msPkt},
			{code: 1, fmt: fmtI16, fec: true, frameSize: 100, data: []byte{0xff}},
			{code: 1, fmt: fmtI16, fec: true, frameSize: 1000, data: msPkt},
			{code: 1, fmt: fmtI16, fec: true, frameSize: 960, data: msPkt},
		}
		st := strictCompare(t, cfg, ops, msDec{d}, true)
		if !st.exact() || st.durMis+st.bwMis > 0 {
			t.Errorf("%s %v", st, st.notes)
		}
	})
}

// TestChaosMultistreamAndProjectionAllRates exercises MultistreamDecoder and
// ProjectionDecoder across all 5 sample rates (8/12/16/24/48 kHz), all 3
// output formats (int16, float32, int24), gain changes, mode switches, PLC,
// FEC, muted/duplicate mappings, and partial projection demixing.
func TestChaosMultistreamAndProjectionAllRates(t *testing.T) {
	speech48m := audio(t, speechSrc, 48000, 1, 1.0, 1.0)
	speech48s := audio(t, speechSrc, 48000, 2, 1.0, 1.0)
	music48s := audio(t, "music/synthetic_chords_48k_stereo.wav", 48000, 2, 1.0, 2.0)

	silkS := oracleEncode(t, encCfg{
		rate: 48000, ch: 2, app: appVOIP, bitrate: 24000, complexity: 9,
		fec: 1, loss: 30, vbr: 1, bandwidth: bwWB, signal: sigVoice, frameSize: 960,
	}, speech48s).packets
	silkM := oracleEncode(t, encCfg{
		rate: 48000, ch: 1, app: appVOIP, bitrate: 20000, complexity: 9,
		fec: 1, loss: 30, vbr: 1, bandwidth: bwWB, signal: sigVoice, frameSize: 960,
	}, speech48m).packets
	hybS := oracleEncode(t, encCfg{
		rate: 48000, ch: 2, app: appVOIP, bitrate: 48000, complexity: 9,
		fec: 1, loss: 30, vbr: 1, bandwidth: bwFB, signal: sigVoice, frameSize: 960,
	}, speech48s).packets
	celtS := oracleEncode(t, encCfg{
		rate: 48000, ch: 2, app: appAudio, bitrate: 96000, complexity: 9,
		vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960,
	}, music48s).packets
	celtM := oracleEncode(t, encCfg{
		rate: 48000, ch: 1, app: appAudio, bitrate: 64000, complexity: 9,
		vbr: 1, bandwidth: bwFB, signal: sigMusic, frameSize: 960,
	}, speech48m).packets

	// Build a stateful sequence of 2-stream (1 coupled + 1 mono) packets mixing
	// SILK, Hybrid, CELT, mixed-mode, and 1-byte concealed frames.
	build2Stream := func(i int) []byte {
		var s0, s1 []byte
		switch i % 5 {
		case 0:
			s0, s1 = silkS[i%len(silkS)], silkM[i%len(silkM)]
		case 1:
			s0, s1 = celtS[i%len(celtS)], celtM[i%len(celtM)]
		case 2:
			s0, s1 = hybS[i%len(hybS)], silkM[i%len(silkM)]
		case 3:
			// Mixed 1-byte concealed stream 0 + real CELT stream 1
			s0, s1 = []byte{celtS[0][0] &^ 3}, celtM[i%len(celtM)]
		default:
			s0, s1 = silkS[i%len(silkS)], celtM[i%len(celtM)]
		}
		return append(buildSelfDelimited(s0, 0), s1...)
	}

	rates := []int{8000, 12000, 16000, 24000, 48000}
	gains := []int{0, 1536, -3072, 6144}

	t.Run("multistream-all-rates", func(t *testing.T) {
		mapping := []byte{0, 1, 2, 255, 0} // 5 ch: coupled(0,1), mono(2), muted(255), duplicate(0)
		for _, rate := range rates {
			rate := rate
			t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
				t.Parallel()
				d, err := opus.NewMultistreamDecoder(rate, len(mapping), 2, 1, mapping)
				if err != nil {
					t.Fatal(err)
				}
				cfg := decCfg{kind: 1, rate: rate, ch: len(mapping), streams: 2, coupl: 1, mapping: mapping}
				maxFS := 5760 * rate / 48000
				fs20 := 960 * rate / 48000
				fs10 := 480 * rate / 48000
				var ops []op
				for i := 0; i < 120; i++ {
					if i%25 == 0 {
						ops = append(ops, op{code: 3, val: gains[(i/25)%len(gains)]})
					}
					if i%37 == 0 {
						ops = append(ops, op{code: 4, val: (i / 37) % 2})
					}
					if i == 80 {
						ops = append(ops, op{code: 2}) // Reset
					}
					f := i % 3
					switch i % 9 {
					case 3:
						ops = append(ops, op{code: 1, fmt: f, frameSize: fs10, data: nil})
					case 6:
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs20, data: build2Stream(i)})
					case 7:
						// FEC with duration > frameSize -> ErrBufferTooSmall
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs10, data: build2Stream(i)})
					default:
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: build2Stream(i)})
					}
				}
				st := strictCompare(t, cfg, ops, msDec{d}, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() || st.durMis+st.bwMis > 0 {
					t.Errorf("DIFF")
				}
			})
		}
	})

	t.Run("projection-all-rates", func(t *testing.T) {
		pcm4 := multichannel(t, 48000, 4, 0.1)
		enc := oracleEncode(t, encCfg{kind: 2, rate: 48000, ch: 4, app: appAudio, family: 3, bitrate: 128000, complexity: 9, vbr: 1, frameSize: 960}, pcm4)
		mat := enc.mapping
		streams, coupled := enc.streams, enc.coupled

		buildProjPkt := func(i int) []byte {
			var s0, s1 []byte
			switch i % 4 {
			case 0:
				s0, s1 = silkS[i%len(silkS)], silkS[(i+1)%len(silkS)]
			case 1:
				s0, s1 = celtS[i%len(celtS)], celtS[(i+1)%len(celtS)]
			case 2:
				s0, s1 = hybS[i%len(hybS)], celtS[(i+1)%len(celtS)]
			default:
				s0, s1 = celtS[i%len(celtS)], silkS[(i+1)%len(silkS)]
			}
			return append(buildSelfDelimited(s0, 0), s1...)
		}

		for _, rate := range rates {
			rate := rate
			t.Run(fmt.Sprintf("%dHz", rate), func(t *testing.T) {
				t.Parallel()
				pd, err := opus.NewProjectionDecoder(rate, 4, streams, coupled, mat)
				if err != nil {
					t.Fatal(err)
				}
				cfg := decCfg{kind: 2, rate: rate, ch: 4, streams: streams, coupl: coupled, mapping: mat}
				maxFS := 5760 * rate / 48000
				fs20 := 960 * rate / 48000
				fs10 := 480 * rate / 48000
				var ops []op
				for i := 0; i < 100; i++ {
					if i%20 == 0 {
						ops = append(ops, op{code: 3, val: gains[(i/20)%len(gains)]})
					}
					if i == 60 {
						ops = append(ops, op{code: 2})
					}
					f := i % 3
					switch i % 8 {
					case 3:
						ops = append(ops, op{code: 1, fmt: f, frameSize: fs10, data: nil})
					case 5:
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs20, data: buildProjPkt(i)})
					case 6:
						ops = append(ops, op{code: 1, fmt: f, fec: true, frameSize: fs10, data: buildProjPkt(i)})
					default:
						ops = append(ops, op{code: 1, fmt: f, frameSize: maxFS, data: buildProjPkt(i)})
					}
				}
				st := strictCompare(t, cfg, ops, projDec{pd}, true)
				t.Logf("RESULT %s %s %v", t.Name(), st, st.notes)
				if !st.exact() {
					t.Errorf("DIFF")
				}
			})
		}
	})
}
