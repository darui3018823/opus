package celt

import (
	"math"
	"math/rand"
	"testing"
)

// TestMonoStreamOnStereoOutput decodes mono frames between stereo frames,
// losses and resets with and without the shortcut that synthesises only one
// channel once both have the same state.
func TestMonoStreamOnStereoOutput(t *testing.T) {
	const sr = 48000
	for _, fs := range []int{120, 480, 960} {
		r := rand.New(rand.NewSource(int64(fs)))
		var enc [3]*Encoder
		for ch := 1; ch <= 2; ch++ {
			var err error
			if enc[ch], err = NewEncoder(fs, sr, ch, DefaultEncoderConfig()); err != nil {
				t.Fatal(err)
			}
		}
		newDec := func() *Decoder {
			d, err := NewDecoder(fs, sr, 2)
			if err != nil {
				t.Fatal(err)
			}
			return d
		}
		short, full := newDec(), newDec()
		// The hook sees both channels' synthesis, so it turns the shortcut off.
		full.synthesisStageHook = func(string, int, []float64) {}
		shortcuts := 0
		ch, left := 1, 0
		for f := 0; f < 400; f++ {
			if left--; left < 0 {
				ch, left = 1+r.Intn(4)/3, r.Intn(40)
			}
			x := make([]float64, fs*ch)
			for i := range x {
				x[i] = 0.3*math.Sin(float64(f*fs+i/ch)*(0.03+0.02*float64(i%ch))) + 0.05*r.NormFloat64()
				if f%7 == 3 && i > len(x)/2 {
					x[i] *= 3
				}
			}
			pkt, err := enc[ch].Encode(x)
			if err != nil {
				t.Fatal(err)
			}
			event := r.Intn(60)
			var out [2][]float32
			for k, d := range []*Decoder{short, full} {
				d.streamChannels = ch
				switch event {
				case 0:
					d.Reset()
				case 1:
					d.CopyStateFrom(newDec())
				}
				if event == 2 || event == 3 {
					out[k] = d.decodeLoss()
				} else if out[k], err = d.Decode(pkt); err != nil {
					t.Fatal(err)
				}
			}
			if short.twins {
				shortcuts++
			}
			if full.twins {
				t.Fatal("the reference decoder took the shortcut")
			}
			for i := range out[1] {
				if math.Float32bits(out[0][i]) != math.Float32bits(out[1][i]) {
					t.Fatalf("frame size %d frame %d channels %d: sample %d is %v, want %v", fs, f, ch, i, out[0][i], out[1][i])
				}
			}
			for c := range short.postFilter {
				if !short.postFilter[c].equal(full.postFilter[c]) {
					t.Fatalf("frame size %d frame %d channels %d: synthesis memories of channel %d differ", fs, f, ch, c)
				}
			}
		}
		if shortcuts < 20 {
			t.Errorf("frame size %d: only %d frames took the shortcut", fs, shortcuts)
		}
	}
}
