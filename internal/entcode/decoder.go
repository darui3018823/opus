package entcode

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

// Decoder is a range decoder bit-exact with libopus ec_dec (celt/entdec.c).
//
// libopus keeps dif, the difference between the top of the range and the
// coded value, and appends one complemented byte of the packet to it for
// every byte the renormalisation shifts out. Here dif is the upper half of a
// 64-bit window whose lower half holds the next bits already, so
// renormalising is one shift, and the packet is read four bytes at a time.
type Decoder struct {
	buf []byte
	// win holds dif in its upper 32 bits and the next ahead bits of the
	// packet, complemented, below; the bits under those are zero. dif takes
	// 7+8k bits of the packet, so ahead is 1 modulo 8.
	win   uint64
	ahead int
	pos   int    // bytes of the packet in win so far (counts past the end)
	rng   uint32 // current range
	// tellBase is libopus's nbits_total without the bits in dif.
	tellBase int

	endWindow uint64 // raw-bit window, least-significant bits first
	nendBits  uint   // number of valid bits in endWindow
	endOffs   int    // bytes read from the end of buf (counts past the start)

	// ext caches rng/ft from the last Decode, like libopus ec_dec.ext, so the
	// following DecodeUpdate skips the second division. extRng and extFt tie
	// the cache to the state it was computed from.
	ext    uint32
	extRng uint32
	extFt  uint32
}

// tellFracCorrection is the ec_tell_frac correction table (celt/entcode.c).
var tellFracCorrection = [8]uint32{35733, 38967, 42495, 46340, 50535, 55109, 60097, 65535}

// NewDecoder creates a new range decoder from encoded data.
// Matches ec_dec_init in libopus.
func NewDecoder(data []byte) *Decoder {
	dec := new(Decoder)
	dec.Init(data)
	return dec
}

// Init resets dec to decode data, like ec_dec_init, so a caller can keep a
// Decoder value and reuse it across packets.
func (dec *Decoder) Init(data []byte) {
	// ec_dec_init takes 7 bits and renormalises until dif has 31 of the
	// first four bytes' 32 bits; nbits_total is 33 then.
	var first uint32
	if len(data) >= 4 {
		first = binary.BigEndian.Uint32(data)
	} else {
		for i, b := range data {
			first |= uint32(b) << uint(24-8*i)
		}
	}
	*dec = Decoder{
		buf:      data,
		win:      uint64(^first) << 31,
		ahead:    1,
		pos:      4,
		rng:      CodeTop,
		tellBase: 2,
	}
}

// nbitsTotal is libopus's nbits_total, which counts past the packet's end.
func (dec *Decoder) nbitsTotal() int {
	return dec.tellBase + 8*dec.pos - dec.ahead
}

// Tell returns the number of bits consumed so far.
// Matches ec_tell: bits from start (range coder) + bits consumed from end (raw).
func (dec *Decoder) Tell() int {
	// libopus ec_tell == nbits_total - ILOG(rng). Our historical convention is
	// (ec_tell - 1); ECTell() restores the libopus value.
	return dec.nbitsTotal() - ILog(dec.rng) - 1
}

// ECTell returns bits consumed using the libopus ec_tell convention
// (== 1 immediately after init). Our internal Tell() reports ec_tell-1,
// so this is simply Tell()+1. Use this where porting libopus guards verbatim.
func (dec *Decoder) ECTell() int { return dec.Tell() + 1 }

// SetTell moves the libopus ec_tell position to bits without changing the
// range (nbits_total += bits - ec_tell). CELT uses this for frames carrying
// the silence flag.
func (dec *Decoder) SetTell(bits int) {
	dec.tellBase += bits - dec.ECTell()
}

// TellFrac returns bits consumed in 1/8-bit (Q3) resolution.
// Bit-exact with ec_tell_frac in libopus (celt/entcode.c).
func (dec *Decoder) TellFrac() int {
	nbits := dec.nbitsTotal() << 3
	l := ILog(dec.rng)
	r := dec.rng >> (uint(l-16) & 31)
	// r is in [2^15, 2^16), so b is in [0, 7].
	b := (r >> 12) - 8
	if r > tellFracCorrection[b&7] {
		b++
	}
	l = (l << 3) + int(b)
	return nbits - l
}

// Error returns any decoding error. The decoder, like libopus, keeps decoding
// past corrupt data, so it never records one; Error always returns nil.
func (dec *Decoder) Error() error {
	return nil
}

// Debug accessors for testing. They report the state libopus would have,
// without what the windows hold in advance.
func (dec *Decoder) GetDif() uint32 { return uint32(dec.win >> 32) }
func (dec *Decoder) GetRng() uint32 { return dec.rng }
func (dec *Decoder) GetRem() int {
	if i := dec.pos - dec.ahead>>3 - 1; i < len(dec.buf) {
		return int(dec.buf[i])
	}
	return 0
}
func (dec *Decoder) GetPos() int { return min(dec.pos-dec.ahead>>3, len(dec.buf)) }
func (dec *Decoder) GetEndOffs() int {
	return min(dec.endOffs-int(dec.nendBits>>3), len(dec.buf))
}
func (dec *Decoder) GetNendBits() uint { return dec.nendBits & 7 }

// ShrinkStorage reduces the decoder's effective buffer length by n bytes,
// matching libopus `dec->storage -= n`. Raw bits (DecodeBits) are read from the
// end of the buffer, so shrinking storage keeps the main range decoder from
// reading into trailing bytes reserved for a redundant frame. Forward range
// reads (pos) are unaffected as long as they have not yet reached the new end.
func (dec *Decoder) ShrinkStorage(n int) {
	if n <= 0 {
		return
	}
	if n > len(dec.buf) {
		n = len(dec.buf)
	}
	dec.buf = dec.buf[:len(dec.buf)-n]
	// Return the bytes that were only read in advance: they may lie beyond
	// the new end, where zeros follow.
	dec.pos -= dec.ahead >> 3
	dec.ahead &= 7
	dec.win = dec.win >> (32 - 1) << (32 - 1)
	dec.endOffs -= int(dec.nendBits >> 3)
	dec.nendBits &= 7
	dec.endWindow &= 1<<dec.nendBits - 1
}

// Storage returns the decoder's buffer length in bytes (ec_dec storage).
func (dec *Decoder) Storage() int { return len(dec.buf) }

// normalize stores the state after a symbol, renormalised as by libopus's
// ec_dec_normalize: the range moves up by whole bytes until it exceeds
// CodeBot.
// The caller has to refill the window if that leaves ahead negative; the two
// are separate because only this part is small enough to be inlined.
func (dec *Decoder) normalize(win uint64, rng uint32) {
	// One byte while rng <= 2^23, i.e. while rng-1 has at most 23 bits.
	sh := uint(31-bits.Len32(rng-1)) & 24
	dec.rng = rng << sh
	dec.win = win << sh
	dec.ahead -= int(sh)
}

// refill appends the next four bytes of the packet to win. ahead is
// negative, -k: the lowest k bits of dif are missing as well.
func (dec *Decoder) refill() {
	var next uint32
	if b := dec.buf; dec.pos+4 <= len(b) {
		next = binary.BigEndian.Uint32(b[dec.pos:])
	} else {
		for i := 0; i < 4 && dec.pos+i < len(b); i++ {
			next |= uint32(b[dec.pos+i]) << uint(24-8*i)
		}
	}
	dec.win |= uint64(^next) << uint(-dec.ahead)
	dec.pos += 4
	dec.ahead += 32
}

// DecodeIcdf decodes a symbol from a descending ICDF table with ft = 1<<ftb.
// Bit-exact with ec_dec_icdf in libopus.
//
// The libopus algorithm iterates through icdf entries:
//
//	s = rng; d = dif; r = rng >> ftb; ret = -1;
//	do { t = s; s = r * icdf[++ret]; } while (d < s);
//	dif = d - s; rng = t - s; normalize();
func (dec *Decoder) DecodeIcdf(icdf []uint8, ftb int) int {
	s := dec.rng
	r := s >> (uint(ftb) & 31)
	d := uint32(dec.win >> 32)
	for i, p := range icdf {
		t := s
		s = r * uint32(p)
		if d >= s {
			dec.normalize(dec.win-uint64(s)<<32, t-s)
			if dec.ahead < 0 {
				dec.refill()
			}
			return i
		}
	}
	panic("entcode: icdf does not end with 0")
}

// DecodeIcdf2 is DecodeIcdf for the two-entry table {p0, 0}: it returns 0
// or 1 and leaves the decoder in the same state. The symbol is selected
// without data-dependent branches, as such symbols (signs) are close to random.
func (dec *Decoder) DecodeIcdf2(p0 uint8, ftb int) int {
	r := dec.rng >> (uint(ftb) & 31)
	s1 := r * uint32(p0)
	win0 := dec.win - uint64(s1)<<32
	rng0 := dec.rng - s1
	ret := 0
	if uint32(dec.win>>32) < s1 {
		win0 = dec.win
		rng0 = s1
		ret = 1
	}
	if rng0 <= CodeBot {
		dec.normalize(win0, rng0)
		if dec.ahead < 0 {
			dec.refill()
		}
		return ret
	}
	dec.win = win0
	dec.rng = rng0
	return ret
}

// DecodeSigns16 decodes SILK pulse signs for every position in p whose bit is
// set in mask, using the two-entry ICDF {p0, 0} with ftb = 8. Symbol 0 negates
// the pulse; symbol 1 leaves it positive. Keeping the decoder window in locals
// avoids reloading Decoder fields on every pulse.
func (dec *Decoder) DecodeSigns16(p *[16]int16, mask uint16, p0 uint8) {
	win, rng, ahead := dec.win, dec.rng, dec.ahead
	p0u := uint32(p0)
	for mask != 0 {
		k := bits.TrailingZeros16(mask)
		mask &= mask - 1
		s1 := (rng >> 8) * p0u
		win0 := win - uint64(s1)<<32
		rng0 := rng - s1
		neg := int16(-1)
		if uint32(win>>32) < s1 {
			win0 = win
			rng0 = s1
			neg = 0
		}
		win, rng = win0, rng0
		if rng <= CodeBot {
			sh := uint(31-bits.Len32(rng-1)) & 24
			rng <<= sh
			win <<= sh
			ahead -= int(sh)
			if ahead < 0 {
				dec.win, dec.rng, dec.ahead = win, rng, ahead
				dec.refill()
				win, rng, ahead = dec.win, dec.rng, dec.ahead
			}
		}
		v := p[k&15]
		p[k&15] = (v ^ neg) - neg
	}
	dec.win, dec.rng, dec.ahead = win, rng, ahead
}

// DecodeIcdf2Seq decodes len(probs) binary symbols with two-entry ICDFs
// {probs[j], 0} at ftb = 8 and packs them big-endian with symbol 0 -> bit 1
// and symbol 1 -> bit 0 (matching SILK shellDecodeOne).
func (dec *Decoder) DecodeIcdf2Seq(probs []uint8) int {
	win, rng, ahead := dec.win, dec.rng, dec.ahead
	pos := 0
	for _, p0 := range probs {
		s1 := (rng >> 8) * uint32(p0)
		win0 := win - uint64(s1)<<32
		rng0 := rng - s1
		bit := 1
		if uint32(win>>32) < s1 {
			win0 = win
			rng0 = s1
			bit = 0
		}
		win, rng = win0, rng0
		pos = pos<<1 | bit
		if rng <= CodeBot {
			sh := uint(31-bits.Len32(rng-1)) & 24
			rng <<= sh
			win <<= sh
			ahead -= int(sh)
			if ahead < 0 {
				dec.win, dec.rng, dec.ahead = win, rng, ahead
				dec.refill()
				win, rng, ahead = dec.win, dec.rng, dec.ahead
			}
		}
	}
	dec.win, dec.rng, dec.ahead = win, rng, ahead
	return pos
}

// DecodeBitLogp decodes a single bit with probability 1/(1<<logp) of being 1.
// Matches ec_dec_bit_logp in libopus.
//
// Encoder convention (ec_enc_bit_logp):
//
//	r = rng >> logp
//	if bit: val += rng - r; rng = r   (true at top, width r)
//	else:   rng -= r                    (false at bottom, width rng-r)
//
// Top-down decoder: dif < r => true, dif >= r => false.
func (dec *Decoder) DecodeBitLogp(logp uint) bool {
	r := dec.rng >> (logp & 31)
	win, rng := dec.win, r
	val := uint32(win>>32) < r
	if !val {
		win -= uint64(r) << 32
		rng = dec.rng - r
	}
	if rng <= CodeBot {
		dec.normalize(win, rng)
		if dec.ahead < 0 {
			dec.refill()
		}
		return val
	}
	dec.win = win
	dec.rng = rng
	return val
}

// Decode returns the CDF position for a symbol from [0, ft).
// Must be followed by DecodeUpdate. Matches ec_decode in libopus.
//
// In top-down convention, dif/r gives position from top.
func (dec *Decoder) Decode(ft uint32) uint32 {
	if ft == 0 {
		return 0
	}
	r := divSmall(dec.rng, ft)
	dec.ext, dec.extRng, dec.extFt = r, dec.rng, ft
	if r == 0 {
		// Range is smaller than the alphabet; return the last symbol as a
		// safe fallback (DecodeUpdate will correct the state).
		return ft - 1
	}
	s := dec.GetDif() / r
	if s >= ft {
		return 0
	}
	return ft - 1 - s
}

// DecodeUpdate updates decoder state after Decode.
// fl, fh are CDF bounds [fl, fh) out of [0, ft).
// Matches ec_dec_update in libopus.
func (dec *Decoder) DecodeUpdate(fl, fh, ft uint32) {
	r := dec.ext
	if dec.extRng != dec.rng || dec.extFt != ft {
		r = dec.rng / ft
	}
	s := r * (ft - fh)
	rng := dec.rng - s
	if fl > 0 {
		rng = r * (fh - fl)
	}
	dec.normalize(dec.win-uint64(s)<<32, rng)
	if dec.ahead < 0 {
		dec.refill()
	}
}

// DecodeUint decodes a value in [0, ft) using ec_dec_uint scheme from libopus.
func (dec *Decoder) DecodeUint(ft uint32) uint32 {
	if ft <= 1 {
		return 0
	}
	last := ft - 1
	low := uint(0)
	if ftb := ILog(last); ftb > UintBits {
		low = uint(ftb - UintBits)
	}
	// Decode and DecodeUpdate of one symbol out of top+1 <= 256. below
	// counts the symbols under it in dif, i.e. above it in the CDF.
	top := last >> (low & 31)
	r := divSmall(dec.rng, top+1)
	below := min(dec.GetDif()/r, top)
	s := top - below
	rng := r
	if s == 0 {
		rng = dec.rng - r*below
	}
	dec.normalize(dec.win-uint64(r*below)<<32, rng)
	if dec.ahead < 0 {
		dec.refill()
	}
	if low == 0 {
		return s
	}
	// ec_dec_uint clamps to the largest value (it also sets its error flag,
	// which this decoder does not track: libopus keeps decoding either way).
	return min(s<<(low&31)|dec.DecodeBits(low), last)
}

// DecodeBits decodes nbits <= 32 raw bits from the end of the packet,
// matching ec_dec_bits.
func (dec *Decoder) DecodeBits(nbits uint) uint32 {
	if dec.nendBits < nbits {
		dec.refillEnd()
	}
	nbits &= 63
	ret := dec.endWindow & (1<<nbits - 1)
	dec.endWindow >>= nbits
	dec.nendBits -= nbits
	dec.tellBase += int(nbits) // counts past the packet's start, like libopus
	return uint32(ret)
}

// refillEnd adds the next four bytes from the end of the packet to
// endWindow, which holds fewer than 32 bits.
func (dec *Decoder) refillEnd() {
	var next uint32
	if n := len(dec.buf) - dec.endOffs; n >= 4 {
		next = binary.BigEndian.Uint32(dec.buf[n-4:])
	} else {
		for i := 0; i < n; i++ {
			next |= uint32(dec.buf[n-1-i]) << uint(8*i)
		}
	}
	dec.endWindow |= uint64(next) << (dec.nendBits & 63)
	dec.nendBits += 32
	dec.endOffs += 4
}

// DecodeUintTrace is a debug version of DecodeUint that prints intermediate steps.
func (dec *Decoder) DecodeUintTrace(ft uint32) uint32 {
	if ft <= 1 {
		return 0
	}
	ft1 := ft - 1
	ftb := ILog(ft1)
	fmt.Printf("      [trace] DecodeUint ft=%d ft1=%d ftb=%d UintBits=%d\n", ft, ft1, ftb, UintBits)
	if ftb > UintBits {
		ftb -= UintBits
		ft1 >>= uint(ftb)
		fmt.Printf("      [trace] large: ftb=%d ft1>>ftb=%d Decode(%d)\n", ftb, ft1, ft1+1)
		fmt.Printf("      [trace] pre-Decode: rng=0x%08x dif=0x%08x pos=%d endOffs=%d nendBits=%d\n",
			dec.GetRng(), dec.GetDif(), dec.GetPos(), dec.GetEndOffs(), dec.GetNendBits())
		s := dec.Decode(ft1 + 1)
		fmt.Printf("      [trace] Decode returned s=%d\n", s)
		fmt.Printf("      [trace] pre-DecodeUpdate: rng=0x%08x\n", dec.rng)
		dec.DecodeUpdate(s, s+1, ft1+1)
		fmt.Printf("      [trace] post-DecodeUpdate: rng=0x%08x pos=%d\n", dec.GetRng(), dec.GetPos())
		low := dec.DecodeBits(uint(ftb))
		fmt.Printf("      [trace] DecodeBits(%d) returned low=%d, post-rng=0x%08x\n", ftb, low, dec.rng)
		return s<<uint(ftb) | low
	}
	s := dec.Decode(ft)
	dec.DecodeUpdate(s, s+1, ft)
	return s
}

// DecodeBit decodes a single bit. prob is probability of false on 0-32768 scale.
// Matches the custom EncodeBit in encoder.go (not a libopus API).
//
// Encoder: split = rng - (rng >> 15) * prob
//
//	true:  val += split, rng -= split  (true at top in val-space)
//	false: rng = split                  (false at bottom in val-space)
//
// Top-down: true => dif in [0, rng-split), false => dif in [rng-split, rng)
// rng - split = (rng >> 15) * prob
func (dec *Decoder) DecodeBit(prob uint16) bool {
	// rng - split = (rng >> 15) * prob = true-interval width in dif-space
	trueWidth := (dec.rng >> 15) * uint32(prob)

	win, rng := dec.win, trueWidth
	bit := dec.GetDif() < trueWidth
	if !bit {
		// false: shift into [0, rng-trueWidth), rng = split = rng - trueWidth
		win -= uint64(trueWidth) << 32
		rng = dec.rng - trueWidth
	}
	dec.normalize(win, rng)
	if dec.ahead < 0 {
		dec.refill()
	}
	return bit
}

// DecodeGetCumu returns the cumulative frequency position of the current symbol
// in [0, ft). This is equivalent to Decode but named for use with
// explicit-frequency protocols such as recursive PVQ splitting.
func (dec *Decoder) DecodeGetCumu(ft uint32) uint32 {
	return dec.Decode(ft)
}

// BytesLeft returns remaining unread bytes.
func (dec *Decoder) BytesLeft() int {
	return len(dec.buf) - dec.GetPos() - dec.GetEndOffs()
}
