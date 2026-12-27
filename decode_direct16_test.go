package opus

import (
	"math"
	"math/rand"
	"testing"

	framing "github.com/darui3018823/opus/internal"
	"github.com/darui3018823/opus/internal/kernels"
)

// TestDecodeInt16MatchesFloat compares Decode, which writes plain SILK frames
// to the caller's buffer without going through float, with the converted
// output of DecodeFloat32 over packets of all modes and frame counts, losses
// and decoder gains.
func TestDecodeInt16MatchesFloat(t *testing.T) {
	for _, rate := range []int{8000, 16000, 48000} {
		for _, channels := range []int{1, 2} {
			r := rand.New(rand.NewSource(int64(rate + channels)))
			var decs [2]*Decoder
			for i := range decs {
				var err error
				if decs[i], err = NewDecoder(rate, channels); err != nil {
					t.Fatal(err)
				}
			}
			// toInt16 is the int16 API's output stage, soft clip included.
			clipMem := make([]float32, channels)
			toInt16 := func(pcm []float32) []int16 {
				if err := SoftClipFloat32(pcm, channels, clipMem); err != nil {
					t.Fatal(err)
				}
				out := make([]int16, len(pcm))
				kernels.Float32ToInt16(out, pcm)
				return out
			}
			direct, modes := 0, map[int]int{}
			for seg := 0; seg < 24; seg++ {
				encChannels := 1 + r.Intn(2)
				enc, err := NewEncoder(48000, encChannels, ApplicationVOIP)
				if err != nil {
					t.Fatal(err)
				}
				if err := enc.SetBitrate([]int{9000, 14000, 24000, 40000, 96000}[seg%5] * encChannels); err != nil {
					t.Fatal(err)
				}
				gain := 0
				if seg%6 == 5 {
					gain = -700
				}
				for _, d := range decs {
					if err := d.SetGain(gain); err != nil {
						t.Fatal(err)
					}
				}
				frame := []int{480, 960, 1920, 2880, 5760}[r.Intn(5)]
				x := make([]float32, frame*encChannels)
				for f := 0; f < 12; f++ {
					for i := range x {
						x[i] = 0.3*float32(math.Sin(float64((f*frame+i/encChannels))*0.02*float64(1+i%encChannels))) + 0.02*float32(r.NormFloat64())
					}
					pkt, err := enc.EncodeFloat32(x, frame)
					if err != nil {
						t.Fatal(err)
					}
					if r.Intn(10) == 0 {
						if _, err := decs[0].DecodePLC(make([]int16, rate/50*channels), rate/50); err != nil {
							t.Fatal(err)
						}
						pcm, err := decs[1].DecodePLCFloat32(rate / 50)
						if err != nil {
							t.Fatal(err)
						}
						toInt16(pcm)
					}
					got := make([]int16, 5760*channels+1)
					n, err := decs[0].Decode(pkt, got)
					if err != nil {
						t.Fatal(err)
					}
					if decs[0].direct16Len > 0 {
						direct++
					}
					mode, _, _ := framing.ParseTOCConfig(int(pkt[0] >> 3))
					modes[mode]++
					pcm, err := decs[1].DecodeFloat32(pkt)
					if err != nil {
						t.Fatal(err)
					}
					want := toInt16(pcm)
					if n*channels != len(want) {
						t.Fatalf("%d samples, want %d", n*channels, len(want))
					}
					for i, w := range want {
						if got[i] != w {
							t.Fatalf("rate %d channels %d segment %d frame %d: sample %d is %d, want %d", rate, channels, seg, f, i, got[i], w)
						}
					}
					if decs[0].FinalRange() != decs[1].FinalRange() {
						t.Fatal("final ranges differ")
					}
				}
			}
			if direct < 5 || direct == modes[framing.ModeSILKOnly] || len(modes) < 2 {
				t.Errorf("rate %d channels %d: %d direct frames in packets per mode %v", rate, channels, direct, modes)
			}
		}
	}
}
