//go:build opusref

package opus

import (
	"math"
	"testing"

	"github.com/darui3018823/opus/internal/cgoref"
)

// TestCGODecodeFECAfterRedundantFrame is TestDecodeFECAfterRedundantFrame
// against libopus, which recovers this loss too.
func TestCGODecodeFECAfterRedundantFrame(t *testing.T) {
	const rate = 16000
	packets, first := redundancySwitchPackets(t, rate)
	dec, err := NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := cgoref.NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer ref.Close()
	compare := func(p int, got, want []float32) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("packet %d: %d samples, want %d", p, len(got), len(want))
		}
		for i := range got {
			if diff := math.Abs(float64(got[i] - want[i])); diff > 1e-4 {
				t.Fatalf("packet %d sample %d = %g, libopus %g", p, i, got[i], want[i])
			}
		}
		if r, err := ref.FinalRange(); err != nil || dec.FinalRange() != r {
			t.Fatalf("packet %d final range %08x, libopus (%08x, %v)", p, dec.FinalRange(), r, err)
		}
	}
	for p := range packets {
		var got, want []float32
		var err, refErr error
		if p == first { // lost
			got, err = dec.DecodeFECFloat32(packets[p+1], rate/50)
			want, refErr = ref.DecodeFloatFEC(packets[p+1], rate/50)
		} else {
			got, err = dec.DecodeFloat32(packets[p])
			want, refErr = ref.DecodeFloat(packets[p], rate/50)
		}
		if err != nil || refErr != nil {
			t.Fatalf("packet %d: err=%v, libopus err=%v", p, err, refErr)
		}
		compare(p, got, want)
	}
}
