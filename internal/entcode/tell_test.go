package entcode

import (
	"math/rand"
	"testing"
)

// TestEncoderBitCount checks the running bit count of the encoder against
// the bytes that it holds, also across copies of the state.
func TestEncoderBitCount(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	var enc, saved Encoder
	for trial := range 200 {
		enc.Reset(200)
		raw := 0
		check := func(when string) {
			t.Helper()
			bytes := len(enc.buf) + int(enc.ext)
			if enc.rem >= 0 {
				bytes++
			}
			want := 8*bytes + raw + CodeBits + 1 - ILog(enc.rng)
			if got := enc.ECTell(); got != want {
				t.Fatalf("trial %d, %s: ECTell %d, want %d", trial, when, got, want)
			}
		}
		check("reset")
		for range r.Intn(200) {
			switch r.Intn(5) {
			case 0:
				enc.EncodeBitLogp(r.Intn(8) == 0, 3)
			case 1:
				// The top of the range makes chains of 0xFF bytes.
				ft := uint32(2 + r.Intn(1000))
				enc.Encode(ft-1, ft, ft)
			case 2:
				ft := uint32(2 + r.Intn(1<<20))
				before := len(enc.endBytes)*8 + int(enc.nendBits)
				enc.EncodeUint(uint32(r.Intn(int(ft))), ft)
				raw += len(enc.endBytes)*8 + int(enc.nendBits) - before
			case 3:
				n := uint(1 + r.Intn(8))
				enc.EncodeBits(uint32(r.Intn(1<<n)), n)
				raw += int(n)
			case 4:
				enc.CloneInto(&saved)
				enc.EncodeBits(1, 1)
				enc.EncodeBitLogp(true, 7)
				enc.Restore(&saved)
			}
			check("symbol")
		}
		enc.Flush()
	}
}
