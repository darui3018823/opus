package silk

import (
	"math/rand"
	"testing"

	"github.com/darui3018823/opus/internal/entcode"
)

// TestParseOnlyReadsTheSameSymbols decodes random bytes with a full and with
// a parse-only decoder: both must leave the range decoder in the same state
// after every frame.
func TestParseOnlyReadsTheSameSymbols(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	parent := map[int]*Decoder{}
	voiced := 0
	for trial := 0; trial < 3000; trial++ {
		rate, frameMs := []int{8000, 12000, 16000}[r.Intn(3)], 10*(1+r.Intn(2))
		full, err := NewDecoderWithFrameMs(rate, 1, frameMs)
		if err != nil {
			t.Fatal(err)
		}
		if parent[rate] == nil {
			if parent[rate], err = NewDecoder(rate, 1); err != nil {
				t.Fatal(err)
			}
		}
		// Reused by the later packets at this rate, as in a stream.
		parse, err := parent[rate].freshLBRRDecoder(&parent[rate].lbrrMid, frameMs)
		if err != nil {
			t.Fatal(err)
		}
		packet := make([]byte, 20+r.Intn(400))
		r.Read(packet)
		a, b := entcode.NewDecoder(packet), entcode.NewDecoder(packet)
		for frame := 0; frame < 3; frame++ {
			conditional := frame > 0 && r.Intn(3) > 0
			vad := uint32(r.Intn(4)+2) / 3
			if _, err := full.decodeFrame(a, vad, conditional); err != nil {
				t.Fatal(err)
			}
			if _, err := parse.decodeFrame(b, vad, conditional); err != nil {
				t.Fatal(err)
			}
			if a.GetRng() != b.GetRng() || a.ECTell() != b.ECTell() {
				t.Fatalf("trial %d frame %d (%d Hz, %d ms): range %08x tell %d, want %08x and %d",
					trial, frame, rate, frameMs, b.GetRng(), b.ECTell(), a.GetRng(), a.ECTell())
			}
			if full.prevGainIndex != parse.prevGainIndex || full.prevSignalType != parse.prevSignalType || full.prevLagIndex != parse.prevLagIndex {
				t.Fatalf("trial %d frame %d: the states that later frames depend on differ", trial, frame)
			}
			if full.prevSignalType == SignalTypeVoiced {
				voiced++
			}
		}
	}
	if voiced < 1000 {
		t.Errorf("only %d voiced frames", voiced)
	}
}
