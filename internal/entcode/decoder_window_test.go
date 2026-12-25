package entcode

import (
	"math/rand"
	"testing"
)

// refDecoder is libopus's ec_dec as it is written there: it renormalises
// and reads raw bits one byte at a time. Decoder has to stay in step with it.
type refDecoder struct {
	buf        []byte
	pos        int
	endOffs    int
	endWindow  uint32
	nendBits   uint
	rng, dif   uint32
	rem        int
	nbitsTotal int
}

func newRefDecoder(data []byte) *refDecoder {
	d := &refDecoder{buf: data, rng: 1 << CodeExtra, nbitsTotal: 9}
	d.rem = d.readByte()
	d.dif = d.rng - 1 - uint32(d.rem)>>(SymBits-CodeExtra)
	d.normalize()
	return d
}

func (d *refDecoder) readByte() int {
	if d.pos < len(d.buf) {
		d.pos++
		return int(d.buf[d.pos-1])
	}
	return 0
}

func (d *refDecoder) normalize() {
	for d.rng <= CodeBot {
		d.nbitsTotal += SymBits
		d.rng <<= SymBits
		sym := d.rem << SymBits
		d.rem = d.readByte()
		sym = (sym | d.rem) >> (SymBits - CodeExtra)
		d.dif = ((d.dif << SymBits) + uint32(SymMax&^sym)) & (CodeTop - 1)
	}
}

func (d *refDecoder) icdf(icdf []uint8, ftb uint) int {
	r, s, t, ret := d.rng>>ftb, d.rng, uint32(0), -1
	for {
		t = s
		ret++
		s = r * uint32(icdf[ret])
		if d.dif >= s {
			break
		}
	}
	d.dif -= s
	d.rng = t - s
	d.normalize()
	return ret
}

func (d *refDecoder) bitLogp(logp uint) bool {
	s := d.rng >> logp
	ret := d.dif < s
	if ret {
		d.rng = s
	} else {
		d.dif -= s
		d.rng -= s
	}
	d.normalize()
	return ret
}

func (d *refDecoder) decode(ft uint32) uint32 {
	s := d.dif / (d.rng / ft)
	return ft - min(s+1, ft)
}

func (d *refDecoder) update(fl, fh, ft uint32) {
	r := d.rng / ft
	s := r * (ft - fh)
	d.dif -= s
	if fl > 0 {
		d.rng = r * (fh - fl)
	} else {
		d.rng -= s
	}
	d.normalize()
}

func (d *refDecoder) bits(nbits uint) uint32 {
	window := uint64(d.endWindow)
	for d.nendBits < nbits {
		if d.endOffs < len(d.buf) {
			d.endOffs++
			window |= uint64(d.buf[len(d.buf)-d.endOffs]) << d.nendBits
		}
		d.nendBits += SymBits
	}
	ret := window & (1<<nbits - 1)
	d.endWindow = uint32(window >> nbits)
	d.nendBits -= nbits
	d.nbitsTotal += int(nbits)
	return uint32(ret)
}

func (d *refDecoder) uint(ft uint32) uint32 {
	ftb := ILog(ft - 1)
	if ftb <= UintBits {
		s := d.decode(ft)
		d.update(s, s+1, ft)
		return s
	}
	ftb -= UintBits
	top := (ft-1)>>uint(ftb) + 1
	s := d.decode(top)
	d.update(s, s+1, top)
	return min(s<<uint(ftb)|d.bits(uint(ftb)), ft-1)
}

func (d *refDecoder) laplace(fs uint32, decay int) int {
	val, fl := 0, uint32(0)
	fm := d.decode(1 << 15)
	if fm >= fs {
		val++
		fl = fs
		fs = laplaceGetFreq1(fs, decay) + laplaceMinp
		for fs > laplaceMinp && fm >= fl+2*fs {
			fs *= 2
			fl += fs
			fs = (fs-2*laplaceMinp)*uint32(decay)>>15 + laplaceMinp
			val++
		}
		if fs <= laplaceMinp {
			di := int(fm-fl) >> (laplaceLogMinp + 1)
			val += di
			fl += uint32(2*di) * laplaceMinp
		}
		if fm < fl+fs {
			val = -val
		} else {
			fl += fs
		}
	}
	d.update(fl, min(fl+fs, 1<<15), 1<<15)
	return val
}

func TestDecoderMatchesBytewiseReference(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for trial := 0; trial < 3000; trial++ {
		data := make([]byte, r.Intn(80))
		switch r.Intn(4) {
		case 0: // extreme bytes keep dif at the ends of the range
			for i := range data {
				data[i] = byte(-r.Intn(2))
			}
		default:
			r.Read(data)
		}
		got, want := NewDecoder(data), newRefDecoder(data)
		for n := 0; n < 250; n++ {
			op := r.Intn(11)
			var g, w int
			switch op {
			case 0:
				ftb := 1 + r.Intn(8)
				icdf := []uint8{0}
				for p := 0; ; {
					p += 1 + r.Intn(1<<ftb)
					if p >= 1<<ftb {
						break
					}
					icdf = append([]uint8{uint8(p)}, icdf...)
				}
				g, w = got.DecodeIcdf(icdf, ftb), want.icdf(icdf, uint(ftb))
			case 1:
				logp := uint(1 + r.Intn(15))
				g, w = b2i(got.DecodeBitLogp(logp)), b2i(want.bitLogp(logp))
			case 2, 3:
				ft := 2 + uint32(r.Int63())>>uint(r.Intn(31))
				if ft < 2 {
					ft = ^uint32(0)
				}
				g, w = int(got.DecodeUint(ft)), int(want.uint(ft))
			case 4:
				nbits := uint(r.Intn(33))
				g, w = int(got.DecodeBits(nbits)), int(want.bits(nbits))
			case 5, 6: // Decode and DecodeUpdate with a wider symbol
				ft := uint32(2 + r.Intn(1<<uint(1+r.Intn(15))))
				a, b := got.Decode(ft), want.decode(ft)
				g, w = int(a), int(b)
				if a == b {
					fl, fh := b-min(b, uint32(r.Intn(4))), min(ft, b+1+uint32(r.Intn(4)))
					got.DecodeUpdate(fl, fh, ft)
					want.update(fl, fh, ft)
				}
			case 7:
				fs, decay := uint32(1+r.Intn(255))<<7, r.Intn(1<<uint(1+r.Intn(8)))<<6
				g, w = got.DecodeLaplace(fs, decay), want.laplace(fs, decay)
			case 8:
				if r.Intn(20) == 0 { // the redundant frame of a hybrid packet
					n := r.Intn(len(want.buf) + 1)
					got.ShrinkStorage(n)
					want.buf = want.buf[:len(want.buf)-n]
				}
			case 9:
				var gp, wp [16]int16
				var mask uint16
				for k := range gp {
					if r.Intn(3) == 0 {
						v := int16(1 + r.Intn(20))
						gp[k], wp[k] = v, v
						mask |= 1 << uint(k)
					}
				}
				p0 := uint8(1 + r.Intn(254))
				got.DecodeSigns16(&gp, mask, p0)
				icdf := []uint8{p0, 0}
				for k := range wp {
					if wp[k] != 0 && want.icdf(icdf, 8) == 0 {
						wp[k] = -wp[k]
					}
				}
				if gp != wp {
					t.Fatalf("trial %d step %d DecodeSigns16: got %v want %v", trial, n, gp, wp)
				}
			case 10:
				k := 1 + r.Intn(4)
				var probs [4]uint8
				for j := 0; j < k; j++ {
					probs[j] = uint8(1 + r.Intn(254))
				}
				g = got.DecodeIcdf2Seq(probs[:k])
				w = 0
				for j := 0; j < k; j++ {
					w = 2*w + 1 - want.icdf([]uint8{probs[j], 0}, 8)
				}
			}
			if g != w || got.GetRng() != want.rng || got.GetDif() != want.dif ||
				got.nbitsTotal() != want.nbitsTotal || got.GetNendBits() != want.nendBits ||
				got.ECTell() != want.nbitsTotal-ILog(want.rng) {
				t.Fatalf("trial %d step %d op %d: got %d (rng %#x dif %#x bits %d) want %d (rng %#x dif %#x bits %d)",
					trial, n, op, g, got.GetRng(), got.GetDif(), got.nbitsTotal(), w, want.rng, want.dif, want.nbitsTotal)
			}
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestDivSmall(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for d := uint32(1); d < 600; d++ {
		check := func(n uint32) {
			if got := divSmall(n, d); got != n/d {
				t.Fatalf("divSmall(%d, %d) = %d, want %d", n, d, got, n/d)
			}
		}
		for i := 0; i < 2000; i++ {
			check(r.Uint32())
			m := r.Uint32() / d * d // around a multiple, where the quotient steps
			check(m)
			check(m - 1)
		}
		check(0)
		check(^uint32(0))
	}
}

func TestLaplaceTableMatchesReference(t *testing.T) {
	r := rand.New(rand.NewSource(77))
	for trial := 0; trial < 500; trial++ {
		fs := uint32(1+r.Intn(254)) << 7
		decay := r.Intn(256) << 6
		tb := NewLaplaceTable(fs, decay)

		data := make([]byte, 64)
		r.Read(data)
		gotDec, wantDec := NewDecoder(data), NewDecoder(data)
		for step := 0; step < 30; step++ {
			g := gotDec.DecodeLaplaceTable(&tb)
			w := wantDec.DecodeLaplace(fs, decay)
			if g != w || gotDec.GetRng() != wantDec.GetRng() || gotDec.GetDif() != wantDec.GetDif() ||
				gotDec.ECTell() != wantDec.ECTell() {
				t.Fatalf("decode trial %d step %d (fs=%d decay=%d): got %d want %d", trial, step, fs, decay, g, w)
			}
		}

		// Test EncodeLaplaceTable across small, boundary, large, and negative values.
		gotEnc, wantEnc := NewEncoder(128), NewEncoder(128)
		for _, v := range []int{0, 1, -1, 2, -2, 5, -5, 15, -15, 25, -25, 40, -40, 200, -200} {
			gv, wv := v, v
			gotEnc.EncodeLaplaceTable(&gv, &tb)
			wantEnc.EncodeLaplace(&wv, fs, decay)
			if gv != wv || gotEnc.GetRng() != wantEnc.GetRng() || gotEnc.GetVal() != wantEnc.GetVal() ||
				gotEnc.ECTell() != wantEnc.ECTell() {
				t.Fatalf("encode trial %d v=%d (fs=%d decay=%d): got %d want %d", trial, v, fs, decay, gv, wv)
			}
		}
	}
}
