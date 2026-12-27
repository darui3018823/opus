package kernels

import (
	"math/rand"
	"testing"
)

// nsqPlainReference is silk_noise_shape_quantizer (silk/NSQ.c) with the
// buffers of NSQPlain.
func nsqPlainReference(s *NSQPlain, n int, c *NSQPlainCall, offset, lambda int32) {
	mul := func(a, b int32) int32 { return int32((int64(a) * int64(b)) >> 16) }
	mulbb := func(a, b int32) int32 { return int32(int16(a)) * int32(int16(b)) }
	round := func(v int32, n uint) int32 { return int32((int64(v) + 1<<(n-1)) >> n) }
	for i, x := range s.X[:n] {
		s.Seed = s.Seed*196314165 + 907633515
		newest := i + nsqPlainPast - 1
		lpcPred := int32(len(c.AQ12) >> 1)
		for j, a := range c.AQ12 {
			lpcPred += mul(s.SLPC[newest-j], int32(a))
		}
		nAR := int32(len(c.ARQ13) >> 1)
		for j, a := range c.ARQ13 {
			nAR += mul(s.Diff[newest-j], int32(a))
		}
		nAR = nAR<<1 + mul(s.LFAR, int32(int16(c.TiltQ14)))
		nLF := mul(c.ShpQ14[c.ShpPos+i-1], int32(int16(c.LFQ14))) + mul(s.LFAR, c.LFQ14>>16)
		var ltp int32
		if c.Voiced {
			ltp = 2
			for j, b := range c.BQ14 {
				ltp += mul(c.PredQ15[c.PredPos+i-c.Lag+2-j], int32(b))
			}
		}
		t := lpcPred<<2 - nAR - nLF
		if c.Lag > 0 {
			p := c.ShpPos + i - c.Lag + 1
			nLTP := mul(addSat32(c.ShpQ14[p], c.ShpQ14[p-2]), int32(int16(c.HarmQ14))) + mul(c.ShpQ14[p-1], c.HarmQ14>>16)
			t = round(ltp-nLTP<<1+t<<1, 3)
		} else {
			t = round(t, 2)
		}
		r := x - t
		if s.Seed < 0 {
			r = -r
		}
		r = min(max(r, -31<<10), 30<<10)

		q1 := r - offset
		v := q1 >> 10
		if lambda > 2048 {
			rdo := lambda/2 - 512
			switch {
			case q1 > rdo:
				v = (q1 - rdo) >> 10
			case q1 < -rdo:
				v = (q1 + rdo) >> 10
			case q1 < 0:
				v = -1
			default:
				v = 0
			}
		}
		var q2, rd1, rd2 int32
		switch {
		case v > 0:
			q1 = v<<10 - 80 + offset
			q2 = q1 + 1024
			rd1, rd2 = mulbb(q1, lambda), mulbb(q2, lambda)
		case v == 0:
			q1 = offset
			q2 = q1 + 1024 - 80
			rd1, rd2 = mulbb(q1, lambda), mulbb(q2, lambda)
		case v == -1:
			q2 = offset
			q1 = q2 - (1024 - 80)
			rd1, rd2 = mulbb(-q1, lambda), mulbb(q2, lambda)
		default:
			q1 = v<<10 + 80 + offset
			q2 = q1 + 1024
			rd1, rd2 = mulbb(-q1, lambda), mulbb(-q2, lambda)
		}
		rd1 += mulbb(r-q1, r-q1)
		rd2 += mulbb(r-q2, r-q2)
		if rd2 < rd1 {
			q1 = q2
		}
		c.Pulses[i] = int16(round(q1, 10))

		exc := q1 << 4
		if s.Seed < 0 {
			exc = -exc
		}
		exc += ltp << 1
		xq := exc + lpcPred<<4
		c.XQ[i] = int16(min(max(round(mul(xq, c.GainQ10), 8), -32768), 32767))
		s.SLPC[newest+1] = xq
		s.Diff[newest+1] = xq - x<<4
		s.LFAR = s.Diff[newest+1] - nAR<<2
		c.ShpQ14[c.ShpPos+i] = s.LFAR - nLF<<2
		c.PredQ15[c.PredPos+i] = exc << 1
		s.Seed += int32(c.Pulses[i])
	}
}

func checkNSQPlain(t *testing.T, r *rand.Rand) {
	const mem = 320
	i32 := func(bits uint) int32 { return int32(r.Uint32()) >> (32 - bits) }
	i16s := func(n int, bits uint) []int16 {
		s := make([]int16, n)
		for i := range s {
			s[i] = int16(i32(bits))
		}
		return s
	}
	n := []int{40, 60, 80, 1 + r.Intn(NSQPlainMax)}[r.Intn(4)]
	loud := uint(r.Intn(25))
	bits := 8 + loud
	offset, lambda := []int32{32, 100, 240, r.Int31n(401)}[r.Intn(4)], r.Int31n([]int32{2500, 1 << 15}[r.Intn(2)])

	var a NSQPlain
	a.Seed, a.LFAR = int32(r.Uint32()), i32(bits)
	for i := range nsqPlainPast {
		a.SLPC[i], a.Diff[i] = i32(bits), i32(bits)
	}
	c := NSQPlainCall{
		Pulses: make([]int16, n), XQ: make([]int16, n), ShpQ14: make([]int32, mem+n), PredQ15: make([]int32, mem+n),
		ShpPos: mem, PredPos: mem, Voiced: r.Intn(2) == 0, Lag: 16 + r.Intn(mem-20), BQ14: (*[5]int16)(i16s(5, 14)),
		AQ12: i16s([]int{10, 16}[r.Intn(2)], 13), ARQ13: i16s(12+2*r.Intn(3), 14),
		HarmQ14: i32(28), TiltQ14: i32(15), LFQ14: i32(30), GainQ10: 1 + r.Int31n(1<<22),
	}
	for i := range mem {
		c.ShpQ14[i], c.PredQ15[i] = i32(bits), i32(bits)
	}
	if !c.Voiced && r.Intn(2) == 0 {
		c.Lag = 0
	}
	for i := range a.X[:n] {
		a.X[i] = i32(bits)
	}
	b, c2 := a, c
	c2.Pulses, c2.XQ = make([]int16, n), make([]int16, n)
	c2.ShpQ14, c2.PredQ15 = append([]int32(nil), c.ShpQ14...), append([]int32(nil), c.PredQ15...)

	a.SetQuantizer(offset, lambda)
	a.Run(n, &c)
	nsqPlainReference(&b, n, &c2, offset, lambda)
	if i := diffInt16(c.Pulses, c2.Pulses); i >= 0 {
		t.Fatalf("n %d offset %d lambda %d: pulse %d is %d, want %d", n, offset, lambda, i, c.Pulses[i], c2.Pulses[i])
	}
	if diffInt16(c.XQ, c2.XQ) >= 0 || diffInt32(c.ShpQ14, c2.ShpQ14) >= 0 || diffInt32(c.PredQ15, c2.PredQ15) >= 0 {
		t.Fatalf("n %d offset %d lambda %d: output differs", n, offset, lambda)
	}
	a.Next(n)
	b.Next(n)
	if a.SLPC != b.SLPC || a.Diff != b.Diff || a.LFAR != b.LFAR || a.Seed != b.Seed {
		t.Fatalf("n %d offset %d lambda %d: state differs", n, offset, lambda)
	}
}

func TestNSQPlainMatchesReference(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		r := rand.New(rand.NewSource(73))
		for range 5000 {
			checkNSQPlain(t, r)
		}
	})
}

// TestNSQPlainQuantizer compares the decisions for every residual.
func TestNSQPlainQuantizer(t *testing.T) {
	for _, offset := range []int32{0, 32, 100, 240, 400} {
		for _, lambda := range []int32{0, 64, 700, 1229, 2048, 2049, 2051, 5000, 11000, 1<<15 - 1} {
			var a NSQPlain
			a.SetQuantizer(offset, lambda)
			c := NSQPlainCall{
				Pulses: make([]int16, NSQPlainMax), XQ: make([]int16, NSQPlainMax),
				ShpQ14: make([]int32, NSQPlainMax+1), ShpPos: 1, PredQ15: make([]int32, NSQPlainMax),
			}
			b, c2 := a, c
			c2.Pulses = make([]int16, NSQPlainMax)
			for r := int32(-32000); r < 32000; r += NSQPlainMax {
				for i := range a.X {
					a.X[i] = r + int32(i)
				}
				b.X = a.X
				a.Run(NSQPlainMax, &c)
				nsqPlainReference(&b, NSQPlainMax, &c2, offset, lambda)
				if i := diffInt16(c.Pulses, c2.Pulses); i >= 0 {
					t.Fatalf("offset %d lambda %d residual %d: %d, want %d", offset, lambda, a.X[i], c.Pulses[i], c2.Pulses[i])
				}
			}
		}
	}
}

func TestNSQPlainChecksArguments(t *testing.T) {
	call := func(change func(*NSQPlainCall)) func() {
		return func() {
			c := NSQPlainCall{
				Pulses: make([]int16, 40), XQ: make([]int16, 40), ShpQ14: make([]int32, 140), ShpPos: 100,
				PredQ15: make([]int32, 140), PredPos: 100, Voiced: true, Lag: 90, BQ14: new([5]int16),
				AQ12: make([]int16, 16), ARQ13: make([]int16, 16),
			}
			var s NSQPlain
			s.SetQuantizer(100, 1000)
			change(&c)
			s.Run(40, &c)
		}
	}
	call(func(*NSQPlainCall) {})()
	for name, change := range map[string]func(*NSQPlainCall){
		"short Pulses":  func(c *NSQPlainCall) { c.Pulses = c.Pulses[:39:39] },
		"short XQ":      func(c *NSQPlainCall) { c.XQ = c.XQ[:39:39] },
		"short ShpQ14":  func(c *NSQPlainCall) { c.ShpQ14 = c.ShpQ14[:139:139] },
		"short PredQ15": func(c *NSQPlainCall) { c.PredQ15 = c.PredQ15[:139:139] },
		"no last shape": func(c *NSQPlainCall) { c.ShpPos = 0 },
		"long lag":      func(c *NSQPlainCall) { c.Lag = 100 },
		"negative lag":  func(c *NSQPlainCall) { c.Lag = -1 },
		"order":         func(c *NSQPlainCall) { c.ARQ13 = make([]int16, 18) },
		"no BQ14":       func(c *NSQPlainCall) { c.BQ14 = nil },
	} {
		mustPanic(t, name, call(change))
	}
	var s NSQPlain
	mustPanic(t, "no quantizer", func() { s.Run(1, new(NSQPlainCall)) })
	mustPanic(t, "offset", func() { s.SetQuantizer(401, 0) })
	mustPanic(t, "lambda", func() { s.SetQuantizer(0, 1<<15) })
}

func BenchmarkNSQPlain(b *testing.B) {
	r := rand.New(rand.NewSource(74))
	var s NSQPlain
	for i := range s.X {
		s.X[i] = int32(r.Intn(4000) - 2000)
	}
	c := NSQPlainCall{
		Pulses: make([]int16, 80), XQ: make([]int16, 80), ShpQ14: make([]int32, 400), PredQ15: make([]int32, 400),
		ShpPos: 320, PredPos: 320, Voiced: true, Lag: 100, BQ14: &[5]int16{100, 1000, 8000, 1000, 100},
		AQ12: make([]int16, 16), ARQ13: make([]int16, 14), HarmQ14: 1 << 28 >> 2, TiltQ14: -4000, LFQ14: -1 << 28, GainQ10: 1 << 12,
	}
	c.AQ12[0], c.ARQ13[0] = 2000, 3000
	s.SetQuantizer(100, 1000)
	b.ReportMetric(80, "samples/op")
	for i := 0; i < b.N; i++ {
		s.Run(80, &c)
		s.Next(80)
	}
}
