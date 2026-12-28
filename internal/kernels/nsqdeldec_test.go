package kernels

import (
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"testing"
)

// nsqReference is NSQDelDec.Run in plain Go: sample by sample and state by
// state, on the 32-bit arithmetic of the C code.
func nsqReference(d *NSQDelDec, s *NSQSubframe) {
	round := func(v int32, n uint) int32 { return int32((int64(v) + 1<<(n-1)) >> n) }
	mul := func(a int32, b int32) int32 { return int32((int64(a) * int64(b)) >> 16) }
	order := len(s.ARQ13)
	var war WarpedAR4
	war.SetCoefficients(s.ARQ13, order, s.WarpQ16, int16(s.TiltQ14), s.States)
	war.S = d.SAR2Q14
	var cand NSQCand4
	cand.SetSubframe(s.LFQ14, s.OffsetQ10, s.LambdaQ10)
	for i, x := range s.X {
		var ltp, nLTP int32
		if s.Voiced {
			ltp = 2
			for k, b := range s.BQ14[:5] {
				ltp += mul(s.PredQ15[s.PredLag+i-k], int32(b))
			}
			ltp *= 2
		}
		if s.Lag > 0 {
			w := s.ShpQ14[s.ShpLag+i-2:]
			n := mul(addSat32(w[2], w[0]), int32(int16(s.HarmQ14)))
			n += mul(w[1], s.HarmQ14>>16)
			nLTP = ltp - n<<2
		}
		war.StepGeneric(&d.DiffQ14, &d.LFARQ14, &cand.NAR)
		for k := range cand.LPCPred {
			n := int32(len(s.AQ12) >> 1)
			for t, a := range s.AQ12 {
				n += mul(d.SLPCQ14[i+15-t][k], int32(a))
			}
			cand.LPCPred[k] = n << 4
		}
		cand.Seed, cand.LFAR, cand.RD = d.Seed, d.LFARQ14, d.RDQ10
		cand.Shape = d.ShapeQ14[s.Index]
		cand.SetSample(x, nLTP, ltp)
		cand.StepGeneric()
		d.Seed = cand.Seed

		s.Index = (s.Index + NSQDelay - 1) % NSQDelay
		last := (s.Index + s.Delay) % NSQDelay
		winner := 0
		for k := 1; k < s.States; k++ {
			if cand.RDc[0][k] < cand.RDc[0][winner] {
				winner = k
			}
		}
		want := d.RandState[last][d.Lane(s.Delay-1, winner)]
		for k := 0; k < s.States; k++ {
			if d.RandState[last][d.Lane(s.Delay-1, k)] != want {
				cand.RDc[0][k] += (1<<31 - 1) >> 4
				cand.RDc[1][k] += (1<<31 - 1) >> 4
			}
		}
		dst, src := 0, 0
		for k := 1; k < s.States; k++ {
			if cand.RDc[0][k] > cand.RDc[0][dst] {
				dst = k
			}
			if cand.RDc[1][k] < cand.RDc[1][src] {
				src = k
			}
		}
		if cand.RDc[1][src] < cand.RDc[0][dst] {
			d.CopyState(dst, src)
			war.CopyLane(dst, src)
			for r := i; r < i+16; r++ {
				d.SLPCQ14[r][dst] = d.SLPCQ14[r][src]
			}
			cand.CopyRank(dst, src)
		}
		if i >= s.OutFrom {
			l := d.Lane(s.Delay-1, winner)
			gain := s.GainQ10
			if i < s.Delay {
				gain = s.PrevGainQ10
			}
			s.Pulses[s.PulsesBase+i] = int16(d.Pulse[last][l])
			v := round(int32((int64(d.XQQ14[last][l])*int64(gain))>>16), 8)
			s.XQ[s.XQBase+i] = int16(min(max(v, -32768), 32767))
			s.ShpQ14[s.ShpBase+i] = d.ShapeQ14[last][l]
			s.PredQ15[s.PredBase+i] = d.PredQ15[last][l]
		}
		d.LFARQ14, d.DiffQ14, d.RDQ10 = cand.LFOut[0], cand.Diff[0], cand.RDc[0]
		d.XQQ14[s.Index], d.ShapeQ14[s.Index] = cand.XQ[0], cand.LTPShp[0]
		d.SLPCQ14[16+i] = cand.XQ[0]
		for k := range d.Seed {
			d.PredQ15[s.Index][k] = cand.LPCExc[0][k] * 2
			d.Pulse[s.Index][k] = round(cand.Q[0][k], 10)
			d.Seed[k] += d.Pulse[s.Index][k]
		}
		d.RandState[s.Index] = d.Seed
		d.PushLane()
	}
	d.SAR2Q14 = war.S
}

// view resolves the lanes of the live states, whose dead ones and stale
// entries differ between implementations.
func (d *NSQDelDec) view(states, order, rows, index, delay int) (v [4][]int32) {
	for k := 0; k < states; k++ {
		for a := range delay {
			r, l := (index+a)%NSQDelay, d.Lane(a, k)
			v[k] = append(v[k], d.RandState[r][l], d.Pulse[r][l], d.XQQ14[r][l], d.PredQ15[r][l], d.ShapeQ14[r][l])
		}
		for j := 0; j < order; j++ {
			v[k] = append(v[k], d.SAR2Q14[j][k])
		}
		for j := rows; j < rows+16; j++ {
			v[k] = append(v[k], d.SLPCQ14[j][k])
		}
		v[k] = append(v[k], d.LFARQ14[k], d.DiffQ14[k], d.Seed[k], d.SeedInit[k], d.RDQ10[k])
	}
	return v
}

func checkNSQDelDec(t *testing.T, r *rand.Rand) (all, done int) {
	const mem, frame = 320, 320
	states := 2 + r.Intn(3)
	order, lpcOrder := 4+2*r.Intn(11), []int{10, 16}[r.Intn(2)]
	length := []int{40, 60, 80, 1 + r.Intn(100)}[r.Intn(4)]
	delay := 1 + r.Intn(NSQDelay)
	loud := uint(r.Intn(12)) // large signals leave the kernel's range
	i32 := func(bits uint) int32 { return int32(r.Uint32()) >> (32 - bits) }
	i16s := func(n int, bits uint) []int16 {
		s := make([]int16, n)
		for i := range s {
			s[i] = int16(i32(bits))
		}
		return s
	}

	var a NSQDelDec
	a.Reset()
	lfAR, diff, shape := i32(8+loud), i32(8+loud), i32(8+loud)
	if r.Intn(10) == 0 {
		lfAR, shape = i32(31), i32(31)
	}
	highCost := r.Intn(10) == 0
	for k := 0; k < 4; k++ {
		a.Seed[k], a.SeedInit[k] = int32(k), int32(k)
		a.LFARQ14[k], a.DiffQ14[k], a.ShapeQ14[0][k] = lfAR, diff, shape
		if highCost {
			a.RDQ10[k] = 1<<29 - 1 - r.Int31n(1<<20)
		}
	}
	for j := range a.SAR2Q14 {
		v := i32(8 + loud)
		a.SAR2Q14[j] = [4]int32{v, v, v, v}
	}
	pulses, xq := make([]int16, frame), make([]int16, mem+frame)
	shp, pred := make([]int32, mem+frame), make([]int32, mem+frame)
	for i := range shp[:mem] {
		shp[i], pred[i] = i32(10+loud), i32(10+loud)
	}
	if r.Intn(10) == 0 { // sums of these overflow
		for i := range shp[:mem] {
			shp[i] = i32(32)
		}
	}
	b := a
	clone16 := func(s []int16) []int16 { return append([]int16(nil), s...) }
	clone32 := func(s []int32) []int32 { return append([]int32(nil), s...) }
	pulses2, xq2, shp2, pred2 := clone16(pulses), clone16(xq), clone32(shp), clone32(pred)

	index := 0
	for sf := 0; sf < 4 && (sf+1)*length <= frame; sf++ {
		base := sf * length
		lag := delay + 3 + r.Intn(200)
		s := NSQSubframe{
			X: make([]int32, length), States: states, Index: index, Delay: delay,
			Pulses: pulses, PulsesBase: base - delay, XQ: xq, XQBase: mem + base - delay,
			ShpQ14: shp, ShpBase: mem + base - delay, PredQ15: pred, PredBase: mem + base - delay,
			Voiced: r.Intn(2) == 0, Lag: lag, ShpLag: mem + base - lag + 1, PredLag: mem + base - lag + 2,
			BQ14: i16s(5, 13), AQ12: i16s(lpcOrder, 11), ARQ13: i16s(order, 12), WarpQ16: int16(r.Intn(2*warpedWarpMax+1) - warpedWarpMax),
			HarmQ14: i32(28), TiltQ14: i32(14), LFQ14: i32(30), GainQ10: 1 + r.Int31n(1<<22), PrevGainQ10: 1 + r.Int31n(1<<22),
			OffsetQ10: []int32{32, 100, 240}[r.Intn(3)], LambdaQ10: r.Int31n(5000),
		}
		if sf == 0 {
			s.OutFrom = delay
		}
		if !s.Voiced && r.Intn(3) == 0 {
			s.Lag = 0
		}
		for i := range s.X {
			s.X[i] = i32(8 + loud)
		}
		if r.Intn(5) == 0 {
			s.X[r.Intn(length)] = i32(21 + uint(r.Intn(12)))
		}
		ref := s
		ref.Pulses, ref.XQ, ref.ShpQ14, ref.PredQ15 = pulses2, xq2, shp2, pred2

		n := a.Run(&s)
		all, done = all+length, done+n
		// The reference in two parts, so that it can be compared where the
		// kernel stopped.
		part := ref
		part.X = ref.X[:n]
		nsqReference(&b, &part)
		if part.Index != s.Index {
			t.Fatalf("index %d, want %d", s.Index, part.Index)
		}
		va, vb := a.view(states, order, n, s.Index, delay), b.view(states, order, n, s.Index, delay)
		for k := range va {
			if i := diffInt32(va[k], vb[k]); i >= 0 {
				t.Fatalf("states %d order %d subframe %d done %d/%d: state %d differs at %d: %d, want %d", states, order, sf, n, length, k, i, va[k][i], vb[k][i])
			}
		}
		if diffInt16(pulses, pulses2) >= 0 || diffInt16(xq, xq2) >= 0 || diffInt32(shp, shp2) >= 0 || diffInt32(pred, pred2) >= 0 {
			t.Fatalf("states %d order %d subframe %d done %d/%d: output differs", states, order, sf, n, length)
		}
		if n < length {
			return all, done
		}
		copy(a.SLPCQ14[:16], a.SLPCQ14[n:n+16])
		copy(b.SLPCQ14[:16], b.SLPCQ14[n:n+16])
		a.SLPCQ14, a.SAR2Q14 = b.SLPCQ14, b.SAR2Q14 // equal but for dead lanes
		index = s.Index
	}
	return all, done
}

func diffInt32(a, b []int32) int {
	for i := range a {
		if a[i] != b[i] {
			return i
		}
	}
	return -1
}

func diffInt16(a, b []int16) int {
	for i := range a {
		if a[i] != b[i] {
			return i
		}
	}
	return -1
}

func TestNSQDelDecMatchesReference(t *testing.T) {
	withPaths(t, func(t *testing.T) {
		if !hasNSQDelDec() {
			t.Skip("no kernel")
		}
		r := rand.New(rand.NewSource(71))
		var all, done, partial int
		for trial := 0; trial < 3000; trial++ {
			a, n := checkNSQDelDec(t, r)
			all += a
			done += n
			if n != 0 && n < a {
				partial++
			}
		}
		if done < all/4 || partial == 0 {
			t.Errorf("kernel did %d of %d samples, %d subframes in part", done, all, partial)
		}
	})
}

func TestNSQDelDecRejects(t *testing.T) {
	var d NSQDelDec
	good := NSQSubframe{
		X: make([]int32, 40), States: 4, Delay: 32, OutFrom: 40, AQ12: make([]int16, 16), ARQ13: make([]int16, 24),
		GainQ10: 1, PrevGainQ10: 1, OffsetQ10: 100, LambdaQ10: 1000,
	}
	if s := good; hasNSQDelDec() && d.Run(&s) != 40 {
		t.Fatal("valid subframe not done")
	}
	for name, change := range map[string]func(*NSQSubframe){
		"offset below 0":     func(s *NSQSubframe) { s.OffsetQ10 = -1 },
		"offset too large":   func(s *NSQSubframe) { s.OffsetQ10 = 401 },
		"warping":            func(s *NSQSubframe) { s.WarpQ16 = warpedWarpMax + 1 },
		"index":              func(s *NSQSubframe) { s.Index = NSQDelay },
		"delay":              func(s *NSQSubframe) { s.Delay = NSQDelay + 1 },
		"no room for output": func(s *NSQSubframe) { s.OutFrom = 39 },
		"too many samples":   func(s *NSQSubframe) { s.X = make([]int32, LPCRows-15) },
	} {
		s := good
		change(&s)
		if n := d.Run(&s); n != 0 {
			t.Errorf("%s: did %d samples", name, n)
		}
	}
	if runtime.GOARCH == "amd64" {
		bad := d
		bad.RDQ10[1] = 1 << 29
		if s := good; bad.Run(&s) != 0 {
			t.Error("cost out of range accepted")
		}
	}
	for name, v := range map[string]*int32{"Diff_Q14": &d.DiffQ14[1], "SAR2_Q14": &d.SAR2Q14[23][3]} {
		for _, out := range []int32{1 << 26, -1<<26 - 1} {
			*v = out
			if s := good; d.Run(&s) != 0 {
				t.Errorf("%s of %d accepted", name, out)
			}
		}
		*v = 0
	}
}

// TestNSQDelDecAnyState runs states and inputs that use all 32 bits. A kernel
// may stop early, but what it did must be right.
func TestNSQDelDecAnyState(t *testing.T) {
	if !hasNSQDelDec() {
		t.Skip("no kernel")
	}
	r := rand.New(rand.NewSource(73))
	done := 0
	for trial := range 600 {
		word := func() int32 { return int32(r.Uint32()) >> r.Intn(12) }
		// The kernels need a small input and filter state for more than a
		// sample.
		small := word
		if trial%4 != 0 {
			small = func() int32 { return word() >> 8 }
		}
		states, order, lpcOrder, delay := 2+r.Intn(3), 4+2*r.Intn(11), []int{10, 16}[r.Intn(2)], 1+r.Intn(NSQDelay)
		n := 1 + r.Intn(LPCRows-16)
		var a NSQDelDec
		a.Reset()
		for k := range a.Seed {
			a.Seed[k], a.LFARQ14[k], a.DiffQ14[k], a.RDQ10[k] = word(), word(), small(), word()
			for j := range a.SAR2Q14 {
				a.SAR2Q14[j][k] = small()
			}
			for j := range 16 {
				a.SLPCQ14[j][k] = word()
			}
			for j := range a.RandState {
				a.RandState[j][k], a.Pulse[j][k], a.XQQ14[j][k] = r.Int31n(2), word(), word()
				a.PredQ15[j][k], a.ShapeQ14[j][k] = word(), word()
			}
			a.Path[0][k], a.Path[1][k] = r.Uint64()&(1<<NSQDelay-1), 0
			if states > 2 {
				a.Path[1][k] = r.Uint64() & (1<<NSQDelay - 1)
			}
		}
		words := func(n int) []int32 {
			s := make([]int32, n)
			for i := range s {
				s[i] = word()
			}
			return s
		}
		halves := func(n int) []int16 {
			s := make([]int16, n)
			for i := range s {
				s[i] = int16(word())
			}
			return s
		}
		x := make([]int32, n)
		for i := range x {
			x[i] = small()
		}
		s := NSQSubframe{
			X: x, States: states, Index: r.Intn(NSQDelay), Delay: delay,
			Pulses: make([]int16, n), XQ: make([]int16, n), ShpQ14: words(600), ShpBase: 300, PredQ15: words(600), PredBase: 300,
			Voiced: r.Intn(2) == 0, Lag: 100, ShpLag: 101, PredLag: 102,
			BQ14: halves(5), AQ12: halves(lpcOrder), ARQ13: halves(order), WarpQ16: int16(r.Intn(2*warpedWarpMax+1) - warpedWarpMax),
			HarmQ14: word(), TiltQ14: word(), LFQ14: word(), GainQ10: r.Int31(), PrevGainQ10: r.Int31(),
			OffsetQ10: r.Int31n(401), LambdaQ10: r.Int31n(5000),
		}
		b, ref := a, s
		ref.Pulses, ref.XQ = make([]int16, n), make([]int16, n)
		ref.ShpQ14, ref.PredQ15 = append([]int32(nil), s.ShpQ14...), append([]int32(nil), s.PredQ15...)
		m := a.Run(&s)
		done += m
		ref.X = ref.X[:m]
		nsqReference(&b, &ref)
		va, vb := a.view(states, order, m, s.Index, delay), b.view(states, order, m, ref.Index, delay)
		for k := range va {
			if i := diffInt32(va[k], vb[k]); i >= 0 {
				t.Fatalf("trial %d: state %d differs at %d: %d, want %d", trial, k, i, va[k][i], vb[k][i])
			}
		}
		if diffInt16(s.Pulses, ref.Pulses) >= 0 || diffInt16(s.XQ, ref.XQ) >= 0 ||
			diffInt32(s.ShpQ14, ref.ShpQ14) >= 0 || diffInt32(s.PredQ15, ref.PredQ15) >= 0 {
			t.Fatalf("trial %d: output differs", trial)
		}
	}
	t.Logf("%d samples", done)
}

// TestWarpedGrowth computes the largest t that states and inputs of magnitude
// one lead to, from the absolute values of the filter's responses.
func TestWarpedGrowth(t *testing.T) {
	const rows, samples = MaxShapeOrder, LPCRows - 16
	step := func(s *[rows]float64, x, w float64) {
		last := s[0]
		s[0] = x + s[0]*w
		for j := 1; j < rows; j++ {
			last, s[j] = s[j], last+(s[j]-s[j-1])*w
		}
	}
	for i := -8; i <= 8; i++ {
		w := warpedWarpMax * float64(i) / 8 / 65536
		var sum, response [rows]float64 // of all inputs so far
		var fromState [rows][rows]float64
		for j := range fromState {
			fromState[j][j] = 1
		}
		worst := 0.0
		for n := range samples {
			x := 0.0
			if n == 0 {
				x = 1
			}
			step(&response, x, w)
			for j := range fromState {
				step(&fromState[j], 0, w)
			}
			for j := range sum {
				sum[j] += math.Abs(response[j])
				v := sum[j]
				for k := range fromState {
					v += math.Abs(fromState[k][j])
				}
				worst = max(worst, v)
			}
		}
		// 2^26 times this and the difference of two of them fit in 32 bits.
		if worst > 5.9 {
			t.Errorf("warping %v: growth %v", w, worst)
		}
	}
}

func BenchmarkNSQDelDec(b *testing.B) {
	// The settings of complexity 4 and 5, 6 and 7, and 8 to 10.
	for _, c := range []struct{ states, order int }{{2, 16}, {3, 20}, {4, 24}} {
		b.Run(fmt.Sprintf("%dstates", c.states), func(b *testing.B) { benchmarkNSQDelDec(b, c.states, c.order) })
	}
}

func benchmarkNSQDelDec(b *testing.B, states, order int) {
	if !hasNSQDelDec() {
		b.Skip("no kernel")
	}
	r := rand.New(rand.NewSource(72))
	var d NSQDelDec
	d.Reset()
	s := NSQSubframe{
		X: make([]int32, 80), States: states, Delay: 32, OutFrom: 80, AQ12: make([]int16, 16), ARQ13: make([]int16, order),
		WarpQ16: 9000, GainQ10: 1 << 10, OffsetQ10: 100, LambdaQ10: 1000,
	}
	for i := range s.X {
		s.X[i] = int32(r.Intn(20000) - 10000)
	}
	for i := range s.ARQ13 {
		s.ARQ13[i] = int16(r.Intn(1000) - 500)
	}
	b.ReportMetric(80, "samples/op")
	for i := 0; i < b.N; i++ {
		d.Run(&s)
		copy(d.SLPCQ14[:16], d.SLPCQ14[80:96])
		d.RDQ10 = [4]int32{}
	}
}
