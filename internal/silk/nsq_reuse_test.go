package silk

import (
	"math/rand"
	"reflect"
	"testing"
)

// TestNSQReuseMatchesFullRun quantizes frames repeatedly with other gains, as
// the rate loop does, with and without going on from earlier runs.
func TestNSQReuseMatchesFullRun(t *testing.T) {
	r := rand.New(rand.NewSource(91))
	reused := 0
	for trial := range 120 {
		rate, frameMs := []int{8000, 12000, 16000}[trial%3], []int{20, 20, 10}[r.Intn(3)]
		full, err := NewEncoderWithFrameMs(rate, 1, frameMs)
		if err != nil {
			t.Fatal(err)
		}
		if err := full.SetComplexity([]int{0, 1, 5, 7, 10}[trial%5]); err != nil {
			t.Fatal(err)
		}
		e, _ := NewEncoderWithFrameMs(rate, 1, frameMs)
		_ = e.SetComplexity(full.complexity)

		cfg := full.silkComplexityConfig()
		plain := cfg.nStatesDelayedDecision <= 1
		x16 := make([]int16, full.frameSize)
		coefs := func(n, bits int) []int16 {
			c := make([]int16, n)
			for i := range c {
				c[i] = int16(r.Intn(2<<bits) - 1<<bits)
			}
			return c
		}
		var shape silkNoiseShapeAnalysis
		shape.ShapingLPCOrder = cfg.shapingLPCOrder
		if !plain {
			shape.Warping_Q16 = int32(r.Intn(15000))
		}
		for sf := range full.nSubframes {
			copy(shape.AR_Q13[sf][:], coefs(shape.ShapingLPCOrder, 9))
			shape.LF_shp_Q14[sf] = int32(r.Intn(1<<28)) - 1<<27
			shape.Tilt_Q14[sf] = -int32(r.Intn(4000))
			shape.HarmShapeGain_Q14[sf] = int32(r.Intn(6000))
		}
		signalType, lpc, interp := SignalTypeUnvoiced, coefs(full.lpcOrder, 8), []int16(nil)
		if r.Intn(2) == 0 {
			signalType = SignalTypeVoiced
		}
		if full.nSubframes == 4 && r.Intn(2) == 0 {
			interp = coefs(full.lpcOrder, 8)
		}
		ltp := make([][5]int16, full.nSubframes)
		var pitchL [silkMaxNBSubframes]int
		for sf := range ltp {
			ltp[sf] = [5]int16(coefs(5, 11))
			if signalType == SignalTypeVoiced {
				pitchL[sf] = rate/1000*2 + r.Intn(rate/1000*16)
			}
		}
		run := func(e *Encoder, gains [silkMaxNBSubframes]int32, lambda int32, offsetType int) []int16 {
			nsq := e.silkNSQDelDec
			if plain {
				nsq = e.silkNSQPlain
			}
			return nsq(x16, lpc, interp, ltp, &shape, gains, pitchL, lambda, 14000, signalType, offsetType, 2)
		}
		newInput := func() {
			for i := range x16 {
				x16[i] = int16(r.Intn(8000) - 4000)
			}
		}

		// A frame before, for the history
		newInput()
		first := [silkMaxNBSubframes]int32{1 << 24, 1 << 23, 1 << 24, 1 << 24}
		run(full, first, 1000, 0)
		before := full.nsq.clone()
		before.sAR2Q14[silkMaxShapeLPCOrder-1] = 12345 // of a higher complexity
		newInput()
		e.startNSQReuse()
		for iter := range 10 {
			var gains [silkMaxNBSubframes]int32
			for sf := range gains {
				gains[sf] = (3 + int32(r.Intn(2))) << 22
			}
			lambda, offsetType := int32(1000+500*(iter/7)), iter/8
			full.nsq.copyFrom(before)
			want := run(full, gains, lambda, offsetType)

			e.nsq.copyFrom(before)
			if c, _ := e.resumeNSQ(&gains, lambda, int32(silkQuantizationOffsetsQ10[signalType>>1][offsetType]),
				make([]int16, e.frameSize), make([]int32, len(e.nsq.xq))); c != nil {
				reused++
			}
			e.nsq.copyFrom(before)
			got := run(e, gains, lambda, offsetType)
			if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(e.nsq, full.nsq) || e.nsqSeed != full.nsqSeed {
				t.Fatalf("trial %d (%d Hz, %d ms, complexity %d) iteration %d differs", trial, rate, frameMs, e.complexity, iter)
			}
		}
		e.stopNSQReuse()
	}
	if reused < 400 {
		t.Errorf("only %d of 1200 runs went on from an earlier one", reused)
	}
}
