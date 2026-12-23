package entcode

import (
	"math/rand"
	"testing"
)

func TestDecodeIcdf2MatchesDecodeIcdf(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for trial := 0; trial < 200; trial++ {
		data := make([]byte, 1+r.Intn(64))
		r.Read(data)
		a, b := NewDecoder(data), NewDecoder(data)
		for n := 0; n < 600; n++ {
			p0 := uint8(r.Intn(256))
			ftb := 8
			if r.Intn(4) == 0 {
				ftb = 1 + r.Intn(15)
				if p0 >= 1<<ftb {
					p0 = uint8(r.Intn(1 << min(ftb, 8)))
				}
			}
			got := a.DecodeIcdf2(p0, ftb)
			want := b.DecodeIcdf([]uint8{p0, 0}, ftb)
			if got != want || a.rng != b.rng || a.dif != b.dif || a.rem != b.rem || a.pos != b.pos || a.nbitsTotal != b.nbitsTotal {
				t.Fatalf("trial %d symbol %d (p0 %d ftb %d): got %d want %d", trial, n, p0, ftb, got, want)
			}
		}
	}
}
