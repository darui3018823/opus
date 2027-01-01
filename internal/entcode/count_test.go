package entcode

import (
	"math/rand"
	"testing"
)

func TestCounterFollowsEncoder(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var enc Encoder
	covered := 0
	for trial := range 2000 {
		enc.Reset(400)
		table := NewLaplaceTable(uint32(1+r.Intn(250))<<7, r.Intn(180)<<6)
		sizes := table.Sizes()
		enc.Encode(1, 2, uint32(3+r.Intn(200)))
		c := enc.Counter()
		for step := range 60 {
			if r.Intn(8) == 0 {
				bit, logp := r.Intn(2) == 0, uint(1+r.Intn(15))
				enc.EncodeBitLogp(bit, logp)
				c.BitLogp(bit, logp)
			} else {
				value := int(r.ExpFloat64() * 4)
				size := sizes[min(value, len(sizes)-1)]
				if size == 0 {
					continue
				}
				covered++
				if r.Intn(2) == 0 {
					value = -value
				}
				coded := value
				enc.EncodeLaplaceTable(&coded, &table)
				if coded != value {
					t.Fatalf("trial %d: value %d coded as %d", trial, value, coded)
				}
				c.Laplace(size, value == 0)
			}
			if c != enc.Counter() || c.ECTell() != enc.ECTell() || c.TellFrac() != enc.TellFrac() {
				t.Fatalf("trial %d step %d: %+v, want %+v", trial, step, c, enc.Counter())
			}
		}
	}
	if covered < 50000 {
		t.Errorf("only %d symbols counted", covered)
	}
}
