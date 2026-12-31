//go:build opusref

package opus

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Expanded chaos harness covering CTLs, applications, frame durations,
// packet-size caps, input signals, Lookahead, InDTX, and multistream /
// surround / projection layouts not exercised by the original chaos tests.

type expChaosOp struct {
	kind byte // 'c' ctl, 'r' reset, 'm' maxbytes, 'q' lookahead, 'e' float, 'i' int16
	name string
	val  int
	n    int
	pcm  []float32
}

var expSingleApps = []chaosApp{
	{"voip", ApplicationVOIP},
	{"audio", ApplicationAudio},
	{"lowdelay", ApplicationRestrictedLowDelay},
	{"rsilk", ApplicationRestrictedSILK},
	{"rcelt", ApplicationRestrictedCELT},
}

var expSingleCTLs = []chaosCTL{
	{"bitrate", []int{-1000, -1, 1, 499, 500, 1000, 2000, 2400, 3000, 5000, 6000, 7000, 8000, 9000, 10000, 12000, 14000, 16000, 18000, 20000, 24000, 32000, 44000, 48000, 64000, 96000, 128000, 256000, 510000, 750000, 1500000, 2000000},
		func(e *Encoder, v int) error { return e.SetBitrate(v) }},
	{"complexity", []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10},
		func(e *Encoder, v int) error { return e.SetComplexity(v) }},
	{"maxbw", []int{1101, 1102, 1103, 1104, 1105},
		func(e *Encoder, v int) error { return e.SetMaxBandwidth(v) }},
	{"bw", []int{-1000, 1101, 1102, 1103, 1104, 1105},
		func(e *Encoder, v int) error { return e.SetBandwidth(v) }},
	{"fc", []int{-1000, 1, 2},
		func(e *Encoder, v int) error { return e.SetForceChannels(v) }},
	{"lsb", []int{8, 10, 12, 14, 16, 18, 20, 24},
		func(e *Encoder, v int) error { return e.SetLSBDepth(v) }},
	{"loss", []int{0, 1, 2, 5, 10, 15, 20, 30, 50, 75, 100},
		func(e *Encoder, v int) error { e.SetPacketLossPerc(v); return nil }},
	{"signal", []int{-1000, 3001, 3002},
		func(e *Encoder, v int) error {
			m := map[int]SignalType{-1000: SignalAuto, 3001: SignalVoice, 3002: SignalMusic}
			e.SetSignalType(m[v])
			return nil
		}},
	{"vbr", []int{0, 1}, func(e *Encoder, v int) error { e.SetVBR(v == 1); return nil }},
	{"vbrc", []int{0, 1}, func(e *Encoder, v int) error { e.SetVBRConstraint(v == 1); return nil }},
	{"dtx", []int{0, 1}, func(e *Encoder, v int) error { e.SetDTX(v == 1); return nil }},
	{"fec", []int{0, 1, 2}, func(e *Encoder, v int) error { return e.SetInbandFECMode(v) }},
	{"pred", []int{0, 1}, func(e *Encoder, v int) error { e.SetPredictionDisabled(v == 1); return nil }},
	{"phaseinv", []int{0, 1}, func(e *Encoder, v int) error { e.SetPhaseInversionDisabled(v == 1); return nil }},
	{"expert", []int{5000, 5001, 5002, 5003, 5004, 5005, 5006, 5007, 5008, 5009},
		func(e *Encoder, v int) error { return e.SetExpertFrameDuration(ExpertFrameDuration(v)) }},
}

var expAppVals = []int{ApplicationVOIP, ApplicationAudio, ApplicationRestrictedLowDelay, ApplicationRestrictedSILK, ApplicationRestrictedCELT}

func expSingleCTLByName(name string) *chaosCTL {
	for i := range expSingleCTLs {
		if expSingleCTLs[i].name == name {
			return &expSingleCTLs[i]
		}
	}
	return nil
}

func expGenPCM(r *rand.Rand, fs, ch, n, phase, frame, kind int) []float32 {
	pcm := make([]float32, n*ch)
	if kind == 2 {
		return pcm // digital silence
	}
	impPos := -1
	if kind == 4 {
		impPos = r.Intn(n)
	}
	quietScale := 1.0
	if kind == 3 {
		quietScale = []float64{1e-6, 1e-5, 3e-5, 1e-4, 5e-4, 2e-3}[r.Intn(6)]
	}
	stereoMode := 0
	if ch == 2 {
		stereoMode = r.Intn(5) // 0=correlated+noise, 1=identical, 2=antiphase, 3=L-only, 4=R-only
	}
	for i := 0; i < n; i++ {
		tm := float64(phase+i) / float64(fs)
		var v float64
		switch kind {
		case 0: // speech-like harmonic with pitch + AM envelope
			f0 := 130.0 + 35.0*math.Sin(2*math.Pi*1.9*tm)
			env := 0.45 + 0.35*math.Sin(2*math.Pi*3.1*tm+float64(frame)*0.2)
			v = env * (0.40*math.Sin(2*math.Pi*f0*tm) + 0.18*math.Sin(2*math.Pi*2*f0*tm+0.4) + 0.08*math.Sin(2*math.Pi*3*f0*tm+0.9))
		case 1: // broadband noise
			v = (r.Float64()*2 - 1) * 0.25
		case 3: // very quiet near-LSB noise
			v = (r.Float64()*2 - 1) * quietScale
		case 4: // sharp impulse in silence
			if i == impPos {
				v = 0.9
			} else if i == impPos+1 {
				v = -0.7
			}
		case 5: // high-frequency chirp / tone
			freq := 1500.0 + float64((frame*733)%max(1, fs/2-1800))
			v = 0.35 * math.Sin(2*math.Pi*freq*tm)
		case 6: // hot / clipped / square-like
			v = 1.6 * math.Sin(2*math.Pi*113*tm)
			if v > 1.2 {
				v = 1.4
			} else if v < -1.2 {
				v = -1.4
			}
		case 7: // DC offset + tiny ripple
			v = 0.25 + 1e-3*math.Sin(2*math.Pi*50*tm)
		case 8: // tonal chord (music-like)
			v = 0.16*math.Sin(2*math.Pi*261.63*tm) + 0.14*math.Sin(2*math.Pi*329.63*tm+0.5) +
				0.12*math.Sin(2*math.Pi*392.0*tm+1.1) + 0.08*math.Sin(2*math.Pi*523.25*tm+1.7)
		case 9: // sub-bass / very low freq
			v = 0.45 * math.Sin(2*math.Pi*35.0*tm)
		case 10: // huge amplitude (triggers !(sum < 1e9f) guard)
			v = 1e5 * math.Sin(2*math.Pi*190.0*tm)
		case 11: // subnormal / ultra-tiny float
			v = (r.Float64()*2 - 1) * 1e-35
		}
		for c := 0; c < ch; c++ {
			x := v
			if ch == 2 {
				switch stereoMode {
				case 0:
					if c == 1 {
						x = 0.7*v + 0.05*(r.Float64()*2-1)
					}
				case 1: // identical
				case 2:
					if c == 1 {
						x = -v
					}
				case 3:
					if c == 1 {
						x = 0
					}
				case 4:
					if c == 0 {
						x = 0
					}
				}
			}
			pcm[i*ch+c] = float32(x)
		}
	}
	return pcm
}

func expChaosSingleGen(seed int64, frames int) (int, int, chaosApp, []expChaosOp) {
	r := rand.New(rand.NewSource(seed))
	rates := []int{8000, 12000, 16000, 24000, 48000}
	fs := rates[r.Intn(len(rates))]
	ch := 1 + r.Intn(2)
	ap := expSingleApps[r.Intn(len(expSingleApps))]

	durs := []int{25, 50, 100, 200, 400, 600, 800, 1000, 1200} // tenths of ms
	maxBytesVals := []int{1, 2, 3, 4, 5, 6, 8, 10, 12, 15, 19, 20, 25, 40, 80, 150, 252, 253, 254, 255, 256, 300, 1275, 1276, 1277, 1500, 4000, 7656}

	var ops []expChaosOp
	// Occasionally change application before first encode (valid in libopus while first==1).
	if r.Intn(3) == 0 {
		ops = append(ops, expChaosOp{kind: 'c', name: "app", val: expAppVals[r.Intn(len(expAppVals))]})
		ops = append(ops, expChaosOp{kind: 'q'})
	}
	phase := 0
	kind := r.Intn(12)
	hold := 0
	expertCur := 5000
	for f := 0; f < frames; f++ {
		if f == 0 || r.Intn(5) == 0 {
			for k := 0; k < 1+r.Intn(2); k++ {
				c := &expSingleCTLs[r.Intn(len(expSingleCTLs))]
				v := c.vals[r.Intn(len(c.vals))]
				if c.name == "expert" {
					expertCur = v
				}
				ops = append(ops, expChaosOp{kind: 'c', name: c.name, val: v})
			}
		}
		if r.Intn(10) == 0 {
			ops = append(ops, expChaosOp{kind: 'm', val: maxBytesVals[r.Intn(len(maxBytesVals))]})
		}
		if f > 0 && r.Intn(25) == 0 {
			ops = append(ops, expChaosOp{kind: 'r'})
			if r.Intn(2) == 0 {
				// After reset, first==1 again so libopus allows SetApplication (except restricted).
				ops = append(ops, expChaosOp{kind: 'c', name: "app", val: expAppVals[r.Intn(len(expAppVals))]})
			}
			ops = append(ops, expChaosOp{kind: 'q'})
		}
		if hold <= 0 {
			if r.Intn(7) == 0 {
				kind = r.Intn(12)
				if kind == 2 || kind == 3 {
					// Hold silence / near-silence long enough to cross DTX 200ms hangover.
					hold = 15 + r.Intn(15)
				}
			}
		} else {
			hold--
		}
		n := fs * durs[r.Intn(len(durs))] / 10000
		if expertCur != 5000 && r.Intn(3) == 0 {
			// Exercise arbitrary / non-standard analysis_frame_size with fixed expert duration.
			extra := []int{0, 1, 7, fs * 30 / 1000, fs * 50 / 1000, fs * 70 / 1000, fs * 90 / 1000, fs * 110 / 1000}[r.Intn(8)]
			if extra > 0 && extra <= fs*120/1000 {
				n = extra
			} else if extra > 0 && n+extra <= fs*120/1000 {
				n += extra
			}
		}
		pcm := expGenPCM(r, fs, ch, n, phase, f, kind)
		phase += n
		op := expChaosOp{kind: 'e', n: n, pcm: pcm}
		if kind < 10 && r.Intn(3) == 0 {
			op.kind = 'i'
		}
		ops = append(ops, op)
	}
	return fs, ch, ap, ops
}

func expChaosSingleEval(t *testing.T, fs, ch int, ap chaosApp, ops []expChaosOp) string {
	cfg := fmt.Sprintf("fs=%d ch=%d app=%s", fs, ch, ap.name)
	dir := t.TempDir()
	var pf, sf bytes.Buffer
	for _, op := range ops {
		switch op.kind {
		case 'c':
			fmt.Fprintf(&sf, "c %s %d\n", op.name, op.val)
		case 'r':
			sf.WriteString("r\n")
		case 'q':
			sf.WriteString("q\n")
		case 'm':
			fmt.Fprintf(&sf, "m %d\n", op.val)
		default:
			fmt.Fprintf(&sf, "%c %d\n", op.kind, op.n)
			for _, v := range op.pcm {
				binary.Write(&pf, binary.LittleEndian, v)
			}
		}
	}
	pcmPath, scriptPath := filepath.Join(dir, "in.f32"), filepath.Join(dir, "s.txt")
	os.WriteFile(pcmPath, pf.Bytes(), 0o644)
	os.WriteFile(scriptPath, sf.Bytes(), 0o644)
	cmd := exec.Command(encOraclePath(), "--script-enc", strconv.Itoa(fs), strconv.Itoa(ch), ap.name, pcmPath, scriptPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Sprintf("%s oracle: %v %s", cfg, err, stderr.String())
	}
	var lines [][]string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<25)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) > 0 {
			lines = append(lines, f)
		}
	}
	li := 0
	next := func() []string {
		if li < len(lines) {
			li++
			return lines[li-1]
		}
		return nil
	}

	ge, err := NewEncoderWithProfile(fs, ch, Application(ap.app), EncoderProfileLibopus)
	if err != nil {
		return fmt.Sprintf("%s go create: %v", cfg, err)
	}
	ge.SetMaxPacketSize(7656)
	var hist []string
	frame := 0
	for _, op := range ops {
		switch op.kind {
		case 'c':
			var got error
			if op.name == "app" {
				got = ge.SetApplication(Application(op.val))
			} else {
				got = expSingleCTLByName(op.name).set(ge, op.val)
			}
			f := next()
			hist = append(hist, fmt.Sprintf("f%d:%s=%d", frame, op.name, op.val))
			if len(f) != 3 || f[0] != "K" {
				return fmt.Sprintf("%s oracle desync at ctl: %v", cfg, f)
			}
			lr, _ := strconv.Atoi(f[2])
			if (lr == 0) != (got == nil) {
				return fmt.Sprintf("%s ctl %s=%d lib=%d go=%v hist=%v", cfg, op.name, op.val, lr, got, hist)
			}
		case 'r':
			ge.Reset()
			hist = append(hist, fmt.Sprintf("f%d:reset", frame))
		case 'm':
			if err := ge.SetMaxPacketSize(op.val); err != nil {
				return fmt.Sprintf("%s SetMaxPacketSize(%d): %v", cfg, op.val, err)
			}
			hist = append(hist, fmt.Sprintf("f%d:m=%d", frame, op.val))
		case 'q':
			f := next()
			if len(f) != 2 || f[0] != "L" {
				return fmt.Sprintf("%s oracle desync at lookahead: %v", cfg, f)
			}
			lv, _ := strconv.Atoi(f[1])
			if gv := ge.Lookahead(); lv != gv {
				return fmt.Sprintf("%s f%d lookahead lib=%d go=%d hist=%v", cfg, frame, lv, gv, hist)
			}
		default:
			var gp []byte
			var gerr error
			if op.kind == 'i' {
				p16 := make([]int16, len(op.pcm))
				for i, v := range op.pcm {
					x := math.Floor(float64(v)*32768 + 0.5)
					p16[i] = int16(max(-32768, min(32767, x)))
				}
				gp, gerr = ge.Encode(p16, op.n)
			} else {
				gp, gerr = ge.EncodeFloat32(op.pcm, op.n)
			}
			f := next()
			if f == nil {
				return fmt.Sprintf("%s oracle output ended at frame %d", cfg, frame)
			}
			if f[0] == "E" {
				if gerr == nil {
					return fmt.Sprintf("%s frame %d n=%d %c: lib error %s, go ok (len=%d) hist=%v", cfg, frame, op.n, op.kind, f[1], len(gp), hist)
				}
				frame++
				continue
			}
			if gerr != nil {
				return fmt.Sprintf("%s frame %d n=%d %c: go %v, lib ok hist=%v", cfg, frame, op.n, op.kind, gerr, hist)
			}
			lp, _ := hex.DecodeString(f[2])
			rf := next()
			xf := next()
			if !bytes.Equal(lp, gp) {
				return fmt.Sprintf("%s frame %d n=%d %c: packets differ (lib %d bytes toc %02x, go %d bytes toc %02x) hist=%v", cfg, frame, op.n, op.kind, len(lp), lp[0], len(gp), firstByte(gp), hist)
			}
			if len(rf) == 2 && rf[1] != fmt.Sprintf("%08x", ge.FinalRange()) {
				return fmt.Sprintf("%s frame %d: final range lib=%s go=%08x hist=%v", cfg, frame, rf[1], ge.FinalRange(), hist)
			}
			if len(xf) == 2 && xf[0] == "X" {
				ldtx, _ := strconv.Atoi(xf[1])
				gdtx := 0
				if ge.InDTX() {
					gdtx = 1
				}
				if ldtx != gdtx {
					return fmt.Sprintf("%s frame %d: InDTX lib=%d go=%d hist=%v", cfg, frame, ldtx, gdtx, hist)
				}
			}
			frame++
		}
	}
	return ""
}

func TestChaosExpandedSingleOracle(t *testing.T) {
	if _, err := os.Stat(encOraclePath()); err != nil {
		t.Skip("encoder oracle not built")
	}
	seeds := 60
	if v, err := strconv.Atoi(os.Getenv("EXP_SEEDS")); err == nil {
		seeds = v
	}
	base := int64(1)
	if v, err := strconv.ParseInt(os.Getenv("EXP_BASE"), 10, 64); err == nil {
		base = v
	}
	frames := 70
	if v, err := strconv.Atoi(os.Getenv("EXP_FRAMES")); err == nil {
		frames = v
	}
	maxFails := 20
	if v, err := strconv.Atoi(os.Getenv("EXP_MAXFAILS")); err == nil {
		maxFails = v
	}
	fails := 0
	// Regression seeds: SILK xBuf tail preservation across 10/20 ms frame
	// duration switches and mid-stream rate switches (3251, 3926).
	for _, s := range []int64{3251, 3926} {
		fs, ch, ap, ops := expChaosSingleGen(s, 70)
		if msg := expChaosSingleEval(t, fs, ch, ap, ops); msg != "" {
			fails++
			t.Errorf("seed %d: %s", s, msg)
		}
	}
	for s := base; s < base+int64(seeds) && fails < maxFails; s++ {
		fs, ch, ap, ops := expChaosSingleGen(s, frames)
		if msg := expChaosSingleEval(t, fs, ch, ap, ops); msg != "" {
			fails++
			t.Errorf("seed %d: %s", s, msg)
		}
	}
}

// --- Multistream / Surround / Projection expanded chaos ---

type expMSChaosEncoder interface {
	chaosMSEncoder
	SetApplication(Application) error
	SetExpertFrameDuration(ExpertFrameDuration) error
	Lookahead() int
	Streams() int
}

type expMSCTL struct {
	name string
	vals []int
	set  func(e expMSChaosEncoder, v int) error
}

var expMSCTLs = []expMSCTL{
	{"bitrate", []int{-1000, -1, 1000, 6000, 12000, 24000, 32000, 48000, 64000, 96000, 128000, 192000, 256000, 384000, 512000, 1000000, 2000000},
		func(e expMSChaosEncoder, v int) error { return e.SetBitrate(v) }},
	{"complexity", []int{0, 1, 2, 3, 5, 7, 8, 9, 10}, func(e expMSChaosEncoder, v int) error { return e.SetComplexity(v) }},
	{"maxbw", []int{1101, 1102, 1103, 1104, 1105}, func(e expMSChaosEncoder, v int) error { return e.SetMaxBandwidth(v) }},
	{"bw", []int{-1000, 1101, 1102, 1103, 1104, 1105}, func(e expMSChaosEncoder, v int) error { return e.SetBandwidth(v) }},
	{"lsb", []int{8, 12, 16, 20, 24}, func(e expMSChaosEncoder, v int) error { return e.SetLSBDepth(v) }},
	{"loss", []int{0, 1, 5, 10, 20, 50, 100}, func(e expMSChaosEncoder, v int) error { e.SetPacketLossPerc(v); return nil }},
	{"signal", []int{-1000, 3001, 3002}, func(e expMSChaosEncoder, v int) error {
		e.SetSignalType(map[int]SignalType{-1000: SignalAuto, 3001: SignalVoice, 3002: SignalMusic}[v])
		return nil
	}},
	{"vbr", []int{0, 1}, func(e expMSChaosEncoder, v int) error { e.SetVBR(v == 1); return nil }},
	{"vbrc", []int{0, 1}, func(e expMSChaosEncoder, v int) error { e.SetVBRConstraint(v == 1); return nil }},
	{"dtx", []int{0, 1}, func(e expMSChaosEncoder, v int) error { e.SetDTX(v == 1); return nil }},
	{"fec", []int{0, 1, 2}, func(e expMSChaosEncoder, v int) error { return e.SetInbandFECMode(v) }},
	{"pred", []int{0, 1}, func(e expMSChaosEncoder, v int) error { e.SetPredictionDisabled(v == 1); return nil }},
	{"phaseinv", []int{0, 1}, func(e expMSChaosEncoder, v int) error { e.SetPhaseInversionDisabled(v == 1); return nil }},
	{"expert", []int{5000, 5001, 5002, 5003, 5004, 5005, 5006, 5007, 5008, 5009},
		func(e expMSChaosEncoder, v int) error { return e.SetExpertFrameDuration(ExpertFrameDuration(v)) }},
}

func expMSCTLByName(name string) *expMSCTL {
	for i := range expMSCTLs {
		if expMSCTLs[i].name == name {
			return &expMSCTLs[i]
		}
	}
	return nil
}

type expMSCase struct {
	family, ch, fs int
	ap             chaosApp
	ops            []expChaosOp
}

func expChaosMSGen(seed int64, frames int) expMSCase {
	r := rand.New(rand.NewSource(seed))
	type layout struct{ family, channels int }
	layouts := []layout{
		{-1, 1}, {-1, 2}, {-1, 3}, {-1, 4}, {-1, 6}, {-1, 8}, {-1, 9},
		{0, 1}, {0, 2},
		{1, 1}, {1, 2}, {1, 3}, {1, 4}, {1, 5}, {1, 6}, {1, 7}, {1, 8},
		{2, 4}, {2, 6}, {2, 9}, {2, 11}, {2, 16}, {2, 18},
		{3, 4}, {3, 6}, {3, 9}, {3, 11}, {3, 16}, {3, 18},
		{255, 1}, {255, 3}, {255, 5}, {255, 8}, {255, 11},
	}
	ly := layouts[r.Intn(len(layouts))]
	rates := []int{8000, 12000, 16000, 24000, 48000}
	fs := rates[r.Intn(len(rates))]
	ap := expSingleApps[r.Intn(len(expSingleApps))]
	ch := ly.channels

	durs := []int{25, 50, 100, 200, 400, 600, 800, 1000, 1200}
	var ops []expChaosOp
	if r.Intn(3) == 0 {
		ops = append(ops, expChaosOp{kind: 'c', name: "app", val: expAppVals[r.Intn(len(expAppVals))]})
		ops = append(ops, expChaosOp{kind: 'q'})
	}
	phase := 0
	kind := r.Intn(10)
	hold := 0
	expertCur := 5000
	for f := 0; f < frames; f++ {
		if f == 0 || r.Intn(4) == 0 {
			for k := 0; k < 1+r.Intn(2); k++ {
				c := &expMSCTLs[r.Intn(len(expMSCTLs))]
				v := c.vals[r.Intn(len(c.vals))]
				if c.name == "bitrate" && r.Intn(3) == 0 {
					// Boundary rates relative to channel count (surround bw thresholds & clamps).
					chRates := []int{1, 500 * ch, 5000*ch - 1, 5000 * ch, 5000*ch + 1, 7000 * ch, 7000*ch + 1, 10000 * ch, 10000*ch + 1, 750000 * ch, 750000*ch + 1000}
					v = chRates[r.Intn(len(chRates))]
				}
				if c.name == "expert" {
					expertCur = v
				}
				ops = append(ops, expChaosOp{kind: 'c', name: c.name, val: v})
			}
		}
		if r.Intn(9) == 0 {
			// Include tight budgets around smallest_packet, 253..256 self-delimited boundary, and generous sizes.
			mbChoices := []int{1, ch, ch*2 - 2, ch*2 - 1, ch * 2, ch*2 + 1, ch * 3, ch * 5, ch * 20, ch * 100, 252, 253, 254, 255, 256, 500, 1500, 7656}
			mb := max(1, mbChoices[r.Intn(len(mbChoices))])
			ops = append(ops, expChaosOp{kind: 'm', val: mb})
		}
		if f > 0 && r.Intn(20) == 0 {
			ops = append(ops, expChaosOp{kind: 'r'})
			if r.Intn(2) == 0 {
				ops = append(ops, expChaosOp{kind: 'c', name: "app", val: expAppVals[r.Intn(len(expAppVals))]})
			}
			ops = append(ops, expChaosOp{kind: 'q'})
		}
		if hold <= 0 {
			if r.Intn(6) == 0 {
				kind = r.Intn(10)
				if kind == 2 || kind == 3 {
					hold = 15 + r.Intn(12)
				}
			}
		} else {
			hold--
		}
		n := fs * durs[r.Intn(len(durs))] / 10000
		if expertCur != 5000 && r.Intn(3) == 0 {
			extra := []int{0, 1, 7, fs * 30 / 1000, fs * 50 / 1000, fs * 70 / 1000}[r.Intn(6)]
			if extra > 0 && extra <= fs*120/1000 {
				n = extra
			} else if extra > 0 && n+extra <= fs*120/1000 {
				n += extra
			}
		}
		pcm := make([]float32, n*ch)
		activeCh := r.Intn(ch)
		impPos := r.Intn(n)
		for i := 0; i < n; i++ {
			tm := float64(phase+i) / float64(fs)
			for c := 0; c < ch; c++ {
				var v float64
				switch kind {
				case 0: // per-channel harmonics
					v = 0.25 * math.Sin(2*math.Pi*(140+65*float64(c)+float64(f)*13)*tm)
				case 1: // noise
					v = (r.Float64()*2 - 1) * 0.2
				case 2: // silence
					v = 0
				case 3: // very quiet near-LSB noise
					v = (r.Float64()*2 - 1) * 5e-5
				case 4: // single-channel active (e.g. LFE or center only)
					if c == activeCh {
						v = 0.4 * math.Sin(2*math.Pi*(90+200*float64(c))*tm)
					}
				case 5: // impulse on random channel
					if i == impPos && c == activeCh {
						v = 0.9
					}
				case 6: // clipped + correlated across all channels
					v = 1.4 * math.Sin(2*math.Pi*120*tm)
				case 7: // DC + quiet
					v = 0.15 + 0.02*float64(c%3)
				case 8: // huge float amplitude
					v = 1e5 * math.Sin(2*math.Pi*(100+40*float64(c))*tm)
				case 9: // subnormal float
					v = (r.Float64()*2 - 1) * 1e-35
				}
				pcm[i*ch+c] = float32(v)
			}
		}
		phase += n
		k := byte('e')
		if kind < 8 && r.Intn(3) == 0 {
			k = 'i'
		}
		ops = append(ops, expChaosOp{kind: k, n: n, pcm: pcm})
	}
	return expMSCase{family: ly.family, ch: ch, fs: fs, ap: ap, ops: ops}
}

func expChaosMSEval(t *testing.T, c expMSCase) string {
	fs, ch, ap, ops := c.fs, c.ch, c.ap, c.ops
	cfg := fmt.Sprintf("family=%d ch=%d fs=%d app=%s", c.family, ch, fs, ap.name)
	var ge expMSChaosEncoder
	var err error
	switch {
	case c.family == 3:
		ge, err = NewProjectionEncoderWithProfile(fs, ch, 3, Application(ap.app), EncoderProfileLibopus)
	case c.family >= 0:
		ge, err = NewSurroundEncoderWithProfile(fs, ch, c.family, Application(ap.app), EncoderProfileLibopus)
	default:
		f := 1
		if ch > 8 {
			f = 255
		}
		ly, lerr := surroundLayoutFor(ch, f)
		if lerr != nil {
			return fmt.Sprintf("%s layout: %v", cfg, lerr)
		}
		ge, err = NewMultistreamEncoderWithProfile(fs, ch, ly.streams, ly.coupledStreams, ly.mapping, Application(ap.app), EncoderProfileLibopus)
	}
	if err != nil {
		return fmt.Sprintf("%s go create: %v", cfg, err)
	}
	ge.SetMaxPacketSize(7656)

	dir := t.TempDir()
	var pf, sf bytes.Buffer
	traceFrame := -1
	if v, err := strconv.Atoi(os.Getenv("EXP_TRACE_FRAME")); err == nil {
		traceFrame = v
	}
	fIdx := 0
	for _, o := range ops {
		switch o.kind {
		case 'c':
			fmt.Fprintf(&sf, "c %s %d\n", o.name, o.val)
		case 'r':
			sf.WriteString("r\n")
		case 'q':
			sf.WriteString("q\n")
		case 'm':
			fmt.Fprintf(&sf, "m %d\n", o.val)
		default:
			if fIdx == traceFrame {
				sf.WriteString("t 1\n")
			} else if fIdx == traceFrame+1 {
				sf.WriteString("t 0\n")
			}
			fIdx++
			fmt.Fprintf(&sf, "%c %d\n", o.kind, o.n)
			for _, v := range o.pcm {
				binary.Write(&pf, binary.LittleEndian, v)
			}
		}
	}
	pcmPath, scriptPath := filepath.Join(dir, "in.f32"), filepath.Join(dir, "s.txt")
	os.WriteFile(pcmPath, pf.Bytes(), 0o644)
	os.WriteFile(scriptPath, sf.Bytes(), 0o644)
	cmd := exec.Command(encOraclePath(), "--script-ms", strconv.Itoa(fs), strconv.Itoa(ch), strconv.Itoa(c.family), ap.name, pcmPath, scriptPath)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Sprintf("%s oracle: %v %s", cfg, err, stderr.String())
	}
	if traceFrame >= 0 {
		t.Logf("ORACLE STDERR:\n%s", stderr.String())
	}
	var lines [][]string
	sc := bufio.NewScanner(&stdout)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		if f := strings.Fields(sc.Text()); len(f) > 0 && f[0] != "X" {
			lines = append(lines, f)
		}
	}
	if len(lines) > 0 && lines[0][0] == "C" {
		return fmt.Sprintf("%s oracle create failed %v", cfg, lines[0])
	}
	li := 0
	next := func() []string {
		if li < len(lines) {
			li++
			return lines[li-1]
		}
		return nil
	}
	var hist []string
	frame := 0
	for _, o := range ops {
		switch o.kind {
		case 'c':
			var got error
			if o.name == "app" {
				got = ge.SetApplication(Application(o.val))
			} else {
				got = expMSCTLByName(o.name).set(ge, o.val)
			}
			hist = append(hist, fmt.Sprintf("f%d:%s=%d", frame, o.name, o.val))
			f := next()
			if len(f) != 3 || f[0] != "K" {
				return fmt.Sprintf("%s oracle desync at ctl: %v", cfg, f)
			}
			if lr, _ := strconv.Atoi(f[2]); (lr == 0) != (got == nil) {
				return fmt.Sprintf("%s ctl %s=%d lib=%d go=%v hist=%v", cfg, o.name, o.val, lr, got, hist)
			}
		case 'r':
			ge.Reset()
			hist = append(hist, fmt.Sprintf("f%d:reset", frame))
		case 'm':
			if err := ge.SetMaxPacketSize(o.val); err != nil {
				return fmt.Sprintf("%s SetMaxPacketSize(%d): %v", cfg, o.val, err)
			}
			hist = append(hist, fmt.Sprintf("f%d:m=%d", frame, o.val))
		case 'q':
			f := next()
			if len(f) != 2 || f[0] != "L" {
				return fmt.Sprintf("%s oracle desync at lookahead: %v", cfg, f)
			}
			lv, _ := strconv.Atoi(f[1])
			if gv := ge.Lookahead(); lv != gv {
				return fmt.Sprintf("%s f%d lookahead lib=%d go=%d hist=%v", cfg, frame, lv, gv, hist)
			}
		default:
			var gp []byte
			var gerr error
			if o.kind == 'i' {
				p16 := make([]int16, len(o.pcm))
				for i, v := range o.pcm {
					p16[i] = int16(max(-32768, min(32767, math.Floor(float64(v)*32768+0.5))))
				}
				gp, gerr = ge.Encode(p16, o.n)
			} else {
				gp, gerr = ge.EncodeFloat32(o.pcm, o.n)
			}
			f := next()
			if f == nil {
				return fmt.Sprintf("%s oracle output ended at frame %d", cfg, frame)
			}
			if f[0] == "E" {
				if gerr == nil {
					return fmt.Sprintf("%s frame %d n=%d: lib error %s, go ok (len=%d) hist=%v", cfg, frame, o.n, f[1], len(gp), hist)
				}
				frame++
				continue
			}
			if gerr != nil {
				return fmt.Sprintf("%s frame %d n=%d: go %v, lib ok hist=%v", cfg, frame, o.n, gerr, hist)
			}
			lp, _ := hex.DecodeString(f[2])
			rf := next()
			if !bytes.Equal(lp, gp) {
				streams := ge.Streams()
				ls, _, _ := splitMultistreamPackets(lp, streams, fs)
				gs, _, _ := splitMultistreamPackets(gp, streams, fs)
				var detail []string
				for i := range ls {
					if i < len(gs) {
						detail = append(detail, fmt.Sprintf("s%d lib=%d/%02x go=%d/%02x eq=%v", i, len(ls[i]), firstByte(ls[i]), len(gs[i]), firstByte(gs[i]), bytes.Equal(ls[i], gs[i])))
					}
				}
				return fmt.Sprintf("%s frame %d n=%d %c: packets differ (lib %d bytes, go %d bytes) streams=%v hist=%v", cfg, frame, o.n, o.kind, len(lp), len(gp), detail, hist)
			}
			if len(rf) == 2 && rf[1] != fmt.Sprintf("%08x", ge.FinalRange()) {
				return fmt.Sprintf("%s frame %d: final range lib=%s go=%08x hist=%v", cfg, frame, rf[1], ge.FinalRange(), hist)
			}
			frame++
		}
	}
	return ""
}

func TestChaosExpandedMSOracle(t *testing.T) {
	if _, err := os.Stat(encOraclePath()); err != nil {
		t.Skip("encoder oracle not built")
	}
	seeds := 40
	if v, err := strconv.Atoi(os.Getenv("EXP_MS_SEEDS")); err == nil {
		seeds = v
	}
	base := int64(1)
	if v, err := strconv.ParseInt(os.Getenv("EXP_MS_BASE"), 10, 64); err == nil {
		base = v
	}
	frames := 40
	if v, err := strconv.Atoi(os.Getenv("EXP_MS_FRAMES")); err == nil {
		frames = v
	}
	maxFails := 20
	if v, err := strconv.Atoi(os.Getenv("EXP_MAXFAILS")); err == nil {
		maxFails = v
	}
	fails := 0
	// Regression seed 1469: mono -> stereo coupled with a mid-stream rate
	// switch into equal-rate SILK (enterStereoStream delay-line length guard).
	if msg := expChaosMSEval(t, expChaosMSGen(1469, 40)); msg != "" {
		fails++
		t.Errorf("seed 1469: %s", msg)
	}
	for s := base; s < base+int64(seeds) && fails < maxFails; s++ {
		c := expChaosMSGen(s, frames)
		if msg := expChaosMSEval(t, c); msg != "" {
			fails++
			t.Errorf("seed %d: %s", s, msg)
		}
	}
}

// TestChaosExpandedRegressionsOracle checks deterministic mid-stream CTL
// transition sequences that previously diverged from plain-C libopus 1.6.1.
func TestChaosExpandedRegressionsOracle(t *testing.T) {
	if _, err := os.Stat(encOraclePath()); err != nil {
		t.Skip("encoder oracle not built")
	}

	makeStereoSpeech := func(seed int64, fs, n, phase int) []float32 {
		r := rand.New(rand.NewSource(seed))
		pcm := make([]float32, n*2)
		for i := 0; i < n; i++ {
			tm := float64(phase+i) / float64(fs)
			env := 0.5 + 0.4*math.Sin(2*math.Pi*4.0*tm)
			l := env * (0.4*math.Sin(2*math.Pi*170*tm) + 0.25*(r.Float64()*2-1))
			rv := env * (0.35*math.Sin(2*math.Pi*290*tm+0.7) + 0.3*(r.Float64()*2-1))
			pcm[2*i] = float32(l)
			pcm[2*i+1] = float32(rv)
		}
		return pcm
	}

	// Prefill2 (SILK bandwidth switch) combined with mono -> stereo and FEC:
	// enterStereoStream must run before beginDTXPacket and side.setupLBRR so
	// side.Reset does not clear side.lbrrEnabledPrev.
	t.Run("prefill2_mono_to_stereo_fec", func(t *testing.T) {
		for _, fs := range []int{16000, 24000, 48000} {
			n20 := fs * 20 / 1000
			quiet := make([]float32, n20*2)
			ops := []expChaosOp{
				{kind: 'c', name: "bitrate", val: 24000},
				{kind: 'c', name: "fec", val: 1},
				{kind: 'c', name: "loss", val: 50},
				{kind: 'c', name: "fc", val: 1},
				{kind: 'c', name: "bw", val: 1101}, // NB (8 kHz)
				{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+1), fs, n20, 0)},
				{kind: 'e', n: n20, pcm: quiet}, // sets allow_bandwidth_switch=1
				{kind: 'c', name: "bw", val: 1103},
				{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+2), fs, n20, 2*n20)},
				// prefill2 fires here with mono -> stereo switch
				{kind: 'c', name: "fc", val: 2},
				{kind: 'c', name: "bitrate", val: 32000},
				{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+3), fs, n20, 3*n20)},
				{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+4), fs, n20, 4*n20)},
				{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+5), fs, n20, 5*n20)},
			}
			if msg := expChaosSingleEval(t, fs, 2, chaosApp{"voip", ApplicationVOIP}, ops); msg != "" {
				t.Errorf("fs=%d: %s", fs, msg)
			}
		}
	})

	// Equal-rate SILK stereo <-> mono rate switches and prefills (12 & 16 kHz).
	t.Run("equal_rate_stereo_mono_prefill2", func(t *testing.T) {
		for _, fs := range []int{12000, 16000} {
			for _, startFC := range []int{1, 2} {
				endFC := 3 - startFC
				n20 := fs * 20 / 1000
				quiet := make([]float32, n20*2)
				ops := []expChaosOp{
					{kind: 'c', name: "bitrate", val: 24000},
					{kind: 'c', name: "fec", val: 1},
					{kind: 'c', name: "loss", val: 40},
					{kind: 'c', name: "dtx", val: 1},
					{kind: 'c', name: "fc", val: startFC},
					{kind: 'c', name: "bw", val: 1101}, // 8 kHz
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+10+startFC), fs, n20, 0)},
					{kind: 'e', n: n20, pcm: quiet},
					{kind: 'c', name: "bw", val: 1103},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+20+startFC), fs, n20, 2*n20)},
					{kind: 'c', name: "fc", val: endFC},
					{kind: 'c', name: "bitrate", val: 32000},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+30+startFC), fs, n20, 3*n20)},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+40+startFC), fs, n20, 4*n20)},
					{kind: 'e', n: n20, pcm: quiet},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+50+startFC), fs, n20, 6*n20)},
					{kind: 'c', name: "fc", val: startFC},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+60+startFC), fs, n20, 7*n20)},
					{kind: 'e', n: n20, pcm: makeStereoSpeech(int64(fs+70+startFC), fs, n20, 8*n20)},
				}
				if msg := expChaosSingleEval(t, fs, 2, chaosApp{"voip", ApplicationVOIP}, ops); msg != "" {
					t.Errorf("fs=%d startFC=%d: %s", fs, startFC, msg)
				}
			}
		}
	})

	// OPUS_RESET_STATE across a SILK rate rebuild preserves encControl's
	// allowBandwidthSwitch and inWBmodeWithoutVariableLP until the next SILK encode.
	t.Run("reset_holds_silk_control_state", func(t *testing.T) {
		fs := 48000
		n20 := fs * 20 / 1000
		n5 := fs * 5 / 1000
		quiet := make([]float32, n20*2)
		ops := []expChaosOp{
			{kind: 'c', name: "bitrate", val: 12000},
			{kind: 'c', name: "bw", val: 1101}, // forces 8 kHz internal rate
			{kind: 'e', n: n20, pcm: makeStereoSpeech(101, fs, n20, 0)},
			{kind: 'e', n: n20, pcm: quiet}, // sets allowBandwidthSwitch=1, inWBWithoutLP=0
			{kind: 'r'},                     // rebuilds SILK to 16 kHz; must hold (true, false)
			{kind: 'c', name: "bw", val: -1000},
			{kind: 'c', name: "bitrate", val: 64000},
			{kind: 'e', n: n5, pcm: makeStereoSpeech(102, fs, n5, 2*n20)}, // CELT-only consumes first=1
			{kind: 'c', name: "bitrate", val: 24000},
			{kind: 'e', n: n20, pcm: makeStereoSpeech(103, fs, n20, 2*n20+n5)},
			{kind: 'e', n: n20, pcm: makeStereoSpeech(104, fs, n20, 3*n20+n5)},
		}
		if msg := expChaosSingleEval(t, fs, 2, chaosApp{"voip", ApplicationVOIP}, ops); msg != "" {
			t.Errorf("reset hold: %s", msg)
		}
	})

	// Stereo SILK DTX: mono -> stereo must not wipe side.inDTX, and mid-only
	// frames must skip the side channel in OPUS_GET_IN_DTX.
	t.Run("silk_dtx_mono_to_stereo_and_mid_only", func(t *testing.T) {
		fs := 16000
		n20 := fs * 20 / 1000
		quietNoise := func(seed int64) []float32 {
			r := rand.New(rand.NewSource(seed))
			p := make([]float32, n20*2)
			for i := 0; i < n20; i++ {
				v := float32((r.Float64()*2 - 1) * 1e-4)
				p[2*i] = v
				p[2*i+1] = v
			}
			return p
		}
		ops := []expChaosOp{
			{kind: 'c', name: "complexity", val: 5}, // disable tonality so SILK DTX runs
			{kind: 'c', name: "dtx", val: 1},
			{kind: 'c', name: "bitrate", val: 12000},
			{kind: 'c', name: "fc", val: 1},
		}
		for i := 0; i < 24; i++ {
			ops = append(ops, expChaosOp{kind: 'e', n: n20, pcm: quietNoise(int64(200 + i))})
		}
		// Switch mono -> stereo while in SILK DTX with identical L/R (mid-only).
		ops = append(ops, expChaosOp{kind: 'c', name: "fc", val: 2})
		for i := 0; i < 28; i++ {
			ops = append(ops, expChaosOp{kind: 'e', n: n20, pcm: quietNoise(int64(300 + i))})
		}
		if msg := expChaosSingleEval(t, fs, 2, chaosApp{"rsilk", ApplicationRestrictedSILK}, ops); msg != "" {
			t.Errorf("dtx mono->stereo: %s", msg)
		}
	})

	// Order-5 Ambisonics (36 and 38 channels) in mapping families 2 and 3.
	t.Run("ambisonics_order5", func(t *testing.T) {
		for _, fam := range []int{2, 3} {
			for _, ch := range []int{36, 38} {
				r := rand.New(rand.NewSource(int64(fam*100 + ch)))
				fs := 48000
				n20 := fs * 20 / 1000
				ops := []expChaosOp{
					{kind: 'c', name: "bitrate", val: 256000},
					{kind: 'c', name: "complexity", val: 9},
					{kind: 'e', n: n20, pcm: expGenPCM(r, fs, ch, n20, 0, 0, 0)},
					{kind: 'c', name: "vbr", val: 0},
					{kind: 'c', name: "bitrate", val: 512000},
					{kind: 'e', n: n20, pcm: expGenPCM(r, fs, ch, n20, n20, 1, 8)},
					{kind: 'c', name: "dtx", val: 1},
					{kind: 'e', n: n20, pcm: expGenPCM(r, fs, ch, n20, 2*n20, 2, 2)},
					{kind: 'r'},
					{kind: 'e', n: n20, pcm: expGenPCM(r, fs, ch, n20, 3*n20, 3, 1)},
				}
				c := expMSCase{
					family: fam,
					fs:     fs,
					ch:     ch,
					ap:     chaosApp{"audio", ApplicationAudio},
					ops:    ops,
				}
				if msg := expChaosMSEval(t, c); msg != "" {
					t.Errorf("fam=%d ch=%d: %s", fam, ch, msg)
				}
			}
		}
	})
}
