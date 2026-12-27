package kernels

import (
	"math"
	"math/rand"
	"testing"
)

func TestScaleQ16MatchesDefinition(t *testing.T) { runTrials(t, 84, 500, checkScaleQ16) }

func checkScaleQ16(t *testing.T, r *rand.Rand, _ int) {
	gain := int32(r.Uint32()) >> r.Intn(32)
	if r.Intn(8) == 0 {
		gain = math.MinInt32
	}
	want := func(v int32) int32 { return int32((int64(v) * int64(gain)) >> 16) }
	value := func() int32 {
		if r.Intn(8) == 0 {
			return math.MinInt32
		}
		return int32(r.Uint32())
	}
	n := r.Intn(50)
	x, w := make([]int32, n+1), make([]int16, n)
	for i := range x {
		x[i] = value()
	}
	for i := range w {
		w[i] = int16(value() >> 16)
	}
	y, dst := append([]int32(nil), x...), make([]int32, n+1)
	ScaleQ16(y[:n], gain)
	ScaleInt16Q16(dst, w, gain)
	for i := range n {
		if y[i] != want(x[i]) || dst[i] != want(int32(w[i])) {
			t.Fatalf("n %d gain %d: sample %d: %d and %d, want %d and %d", n, gain, i, y[i], dst[i], want(x[i]), want(int32(w[i])))
		}
	}
	if y[n] != x[n] || dst[n] != 0 {
		t.Fatalf("n %d: wrote past the end", n)
	}

	var d NSQDelDec
	arrays := [][][4]int32{d.SLPCQ14[:16], d.SAR2Q14[:], d.PredQ15[:], d.ShapeQ14[:]}
	for _, rows := range arrays {
		for i := range rows {
			rows[i] = [4]int32{value(), value(), value(), value()}
		}
	}
	d.LFARQ14, d.DiffQ14 = [4]int32{value(), value()}, [4]int32{value(), value()}
	old := d
	d.Scale(gain)
	for a, rows := range arrays {
		before := [][][4]int32{old.SLPCQ14[:16], old.SAR2Q14[:], old.PredQ15[:], old.ShapeQ14[:]}[a]
		for i := range rows {
			for k := range rows[i] {
				if rows[i][k] != want(before[i][k]) {
					t.Fatalf("array %d row %d lane %d: %d, want %d", a, i, k, rows[i][k], want(before[i][k]))
				}
			}
		}
	}
	for k := range d.LFARQ14 {
		if d.LFARQ14[k] != want(old.LFARQ14[k]) || d.DiffQ14[k] != want(old.DiffQ14[k]) {
			t.Fatalf("lane %d of the scalars differs", k)
		}
	}
}
