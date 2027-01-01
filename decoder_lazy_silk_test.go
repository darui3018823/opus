package opus

import (
	"math/rand"
	"testing"
)

// TestLazySILKDecodersMatchEagerOnes decodes streams that switch SILK rate,
// channel count and codec mode with losses in between, once with the SILK
// decoders created on first use and once with all six created up front.
func TestLazySILKDecodersMatchEagerOnes(t *testing.T) {
	var streams [][][]byte
	for channels := 1; channels <= 2; channels++ {
		for i, bw := range []int{BandwidthNarrowband, BandwidthMediumband, BandwidthWideband, BandwidthFullband} {
			for _, app := range []Application{ApplicationVOIP, ApplicationRestrictedLowDelay} {
				enc, err := NewEncoder(48000, channels, app)
				if err != nil {
					t.Fatal(err)
				}
				if err := enc.SetBitrate(14000 + 8000*i*channels); err != nil {
					t.Fatal(err)
				}
				if err := enc.SetForceChannels(channels); err != nil {
					t.Fatal(err)
				}
				if err := enc.SetBandwidth(bw); err != nil {
					t.Fatal(err)
				}
				enc.SetSignalType(SignalVoice)
				var packets [][]byte
				for f := 0; f < 6; f++ {
					pcm := make([]int16, 960*channels)
					for s := range pcm {
						pcm[s] = int16((s*(97+i)+f*31)%9000 - 4500)
					}
					packet, err := enc.Encode(pcm, 960)
					if err != nil {
						t.Fatal(err)
					}
					packets = append(packets, append([]byte(nil), packet...))
				}
				streams = append(streams, packets)
			}
		}
	}

	rng := rand.New(rand.NewSource(1))
	for run := 0; run < 24; run++ {
		channels := 1 + run%2
		lazy, err := NewDecoder(48000, channels)
		if err != nil {
			t.Fatal(err)
		}
		eager, err := NewDecoder(48000, channels)
		if err != nil {
			t.Fatal(err)
		}
		for ri := range eager.silkDecoders {
			for ci := range eager.silkDecoders[ri] {
				if _, err := eager.silkDecoder(ri, ci); err != nil {
					t.Fatal(err)
				}
			}
		}
		got, want := make([]int16, 960*channels), make([]int16, 960*channels)
		for step := 0; step < 60; step++ {
			stream := streams[rng.Intn(len(streams))]
			packet := stream[rng.Intn(len(stream))]
			var n, m int
			var errLazy, errEager error
			switch op := rng.Intn(10); {
			case op < 7:
				n, errLazy = lazy.Decode(packet, got)
				m, errEager = eager.Decode(packet, want)
			case op < 9:
				n, errLazy = lazy.DecodePLC(got, 960)
				m, errEager = eager.DecodePLC(want, 960)
			default:
				n, errLazy = lazy.DecodeFEC(packet, got)
				m, errEager = eager.DecodeFEC(packet, want)
			}
			if n != m || (errLazy == nil) != (errEager == nil) || lazy.FinalRange() != eager.FinalRange() {
				t.Fatalf("run %d step %d: lazy %d, %v; eager %d, %v", run, step, n, errLazy, m, errEager)
			}
			for i := range got[:n*channels] {
				if got[i] != want[i] {
					t.Fatalf("run %d step %d: sample %d = %d, want %d", run, step, i, got[i], want[i])
				}
			}
		}
	}
}

func TestNewDecoderAllocations(t *testing.T) {
	allocs := testing.AllocsPerRun(20, func() {
		if _, err := NewDecoder(48000, 2); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 1 {
		t.Errorf("NewDecoder makes %v allocations, want at most 1", allocs)
	}
}
