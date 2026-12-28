//go:build opusref

package opus

import (
	"fmt"
	"testing"
)

// auditSpeech is the synthetic speech fixture as an oracle input; it needs no
// audio corpus. Channels above the second repeat the first two at half level.
func auditSpeech(rate, ch, samples int) []float32 {
	st := silkRefSpeechFrameStereo(rate, 0, samples)
	out := make([]float32, samples*ch)
	for i := 0; i < samples; i++ {
		for c := 0; c < ch; c++ {
			v := float32(st[2*i+c%2])
			if c >= 2 {
				v *= 0.5
			}
			out[i*ch+c] = v
		}
	}
	return auditSnap16(out)
}

// TestAuditHybridRateSwitch forces the bandwidth from narrowband or mediumband
// to superwideband or fullband (and back) in mid-stream: the packet goes from
// SILK-only at 8 or 12 kHz to hybrid, whose 16 kHz minimum makes
// silk_control_encoder switch the internal rate inside that packet, carrying
// the channel state over.
func TestAuditHybridRateSwitch(t *testing.T) {
	auditSkip(t)
	bws := []int{1101, 1105, 1102, 1104, 1103, 1105, 1101, 1104, 1102, 1105, BandwidthAuto}
	for _, rate := range []int{24000, 48000} {
		for _, ch := range []int{1, 2} {
			for _, us := range []int{10000, 20000, 40000, 60000, 120000} {
				for _, br := range []int{18000, 28000, 40000} {
					for _, mode := range []string{"cvbr", "vbr", "cbr", "fec", "mono-stereo"} {
						if mode == "mono-stereo" && ch == 1 {
							continue
						}
						name := fmt.Sprintf("%dk/ch%d/%gms/br%d/%s", rate/1000, ch, float64(us)/1000, br, mode)
						t.Run(name, func(t *testing.T) {
							t.Parallel()
							fs := rate * us / 1000000
							frames := max(33, 1500000/us)
							c := aCfg{name: name, rate: rate, ch: ch, app: "voip"}
							c.pcm = auditSpeech(rate, ch, frames*fs)
							c.steps = []aStep{{op: 'q'}, cs("bitrate", br), cs("complexity", 5), cs("signal", 3001), cs("vbr", 1), cs("vbrc", 1)}
							switch mode {
							case "vbr":
								c.steps = append(c.steps, cs("vbrc", 0))
							case "cbr":
								c.steps = append(c.steps, cs("vbr", 0))
							case "fec":
								c.steps = append(c.steps, cs("fec", 1), cs("loss", 20))
							}
							at := map[int][]aStep{}
							for i, bw := range bws {
								f := i * frames / len(bws)
								at[f] = append(at[f], cs("bw", bw))
								if mode == "mono-stereo" {
									at[f] = append(at[f], cs("fc", 1+i%2))
								}
							}
							c.steps = append(c.steps, framesSteps(frames, fs, 'e', at)...)
							auditReport(t, c)
						})
					}
				}
			}
		}
	}
	// The surround encoder forces each stream's bandwidth from its share of
	// the bitrate, so a bitrate jump alone takes the same path.
	for _, br := range []int{160000, 256000, 512000} {
		name := fmt.Sprintf("surround/24k-%dk", br/1000)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const fs, frames = 960, 60
			c := aCfg{name: name, rate: 48000, ch: 6, app: "voip", ms: true, family: 1}
			c.pcm = auditSpeech(48000, 6, frames*fs)
			c.steps = append([]aStep{{op: 'q'}, cs("complexity", 9), cs("vbr", 1), cs("vbrc", 1)},
				framesSteps(frames, fs, 'e', map[int][]aStep{
					0: {cs("bitrate", 24000)}, 20: {cs("bitrate", br)},
					40: {cs("bitrate", 24000)}, 50: {cs("bitrate", br)},
				})...)
			auditReport(t, c)
		})
	}
}

// TestAuditCELTToHybridTightBudget alternates 5 ms packets, which are always
// CELT-only, with 10 and 20 ms hybrid packets, so every hybrid run starts with
// a leading redundant CELT frame. At these rates SILK often leaves less room
// than the redundancy asks for, and libopus clamps its size with the bits left
// after the two redundancy flags.
func TestAuditCELTToHybridTightBudget(t *testing.T) {
	auditSkip(t)
	for _, rate := range []int{24000, 48000} {
		for _, ch := range []int{1, 2} {
			for _, ms := range []int{10, 20} {
				for br := 20000; br <= 48000; br += 2000 {
					for _, mode := range []string{"vbr", "cbr", "cbr-fec"} {
						name := fmt.Sprintf("%dk/ch%d/%dms/br%d/%s", rate/1000, ch, ms, br, mode)
						t.Run(name, func(t *testing.T) {
							t.Parallel()
							c := aCfg{name: name, rate: rate, ch: ch, app: "voip"}
							c.steps = []aStep{{op: 'q'}, cs("bitrate", br), cs("complexity", 5), cs("signal", 3001), cs("bw", 1104), cs("vbr", 1)}
							if mode != "vbr" {
								c.steps = append(c.steps, cs("vbr", 0))
							}
							if mode == "cbr-fec" {
								c.steps = append(c.steps, cs("fec", 1), cs("loss", 50))
							}
							samples := 0
							add := func(n int) {
								c.steps = append(c.steps, aStep{op: 'e', val: n})
								samples += n
							}
							for i := 0; i < 40; i++ {
								add(rate / 200)
								for j := 0; j <= i%3; j++ {
									add(rate * ms / 1000)
								}
							}
							c.pcm = auditSpeech(rate, ch, samples)
							auditReport(t, c)
						})
					}
				}
			}
		}
	}
}
