package celt

import (
	"math"
	"testing"
)

func TestCELTExp2RoundedFloat32(t *testing.T) {
	tests := []struct {
		x    uint32
		want uint32
	}{
		{x: 0x4055e45e, want: 0x41223fad},
		{x: 0x405567da, want: 0x41216573},
		{x: 0x4047a8f4, want: 0x410b1268},
		{x: 0xc061cf80, want: 0x3db1811a},
	}
	for _, test := range tests {
		x := math.Float32frombits(test.x)
		got := math.Float32bits(celtExp2RoundedFloat32(x))
		if got != test.want {
			t.Errorf("2**(%08x)=%08x, want %08x", test.x, got, test.want)
		}
	}
}

// TestCELTExp2MatchesSlowPath compares the table and polynomial with
// math.Exp2 plus its tie-breaking over a stride of all arguments the common
// path takes, and at its edges. (A stride of 1 passes as well.)
func TestCELTExp2MatchesSlowPath(t *testing.T) {
	check := func(x float32) {
		got, want := celtExp2RoundedFloat32(x), celtExp2Slow(x)
		if math.Float32bits(got) != math.Float32bits(want) && !(got != got && want != want) {
			t.Fatalf("2**%v = %v, want %v", x, got, want)
		}
	}
	for _, x := range []float32{0, 119.99999, 120, 121, 128, 200, float32(math.Inf(1)), float32(math.NaN())} {
		check(x)
		check(-x)
	}
	stride := uint32(1009)
	if testing.Short() {
		stride = 20011
	}
	for b := uint32(0x30000000); b < 0x43100000; b += stride {
		check(math.Float32frombits(b))
		check(-math.Float32frombits(b))
	}
}
