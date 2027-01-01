package entcode

import "math/bits"

// Counter follows the size of a range coded stream without producing it:
// ec_tell depends on the range and the number of bits shifted out only. It
// measures a candidate coding that may be thrown away.
type Counter struct {
	rng   uint32
	nbits int32
}

// Counter returns the counter of what enc has written so far.
func (enc *Encoder) Counter() Counter { return Counter{rng: enc.rng, nbits: int32(enc.nbits)} }

// ECTell is Encoder.ECTell.
func (c *Counter) ECTell() int { return int(c.nbits) - ILog(c.rng) }

// TellFrac is Encoder.TellFrac.
func (c *Counter) TellFrac() int {
	enc := Encoder{rng: c.rng, nbits: int(c.nbits)}
	return enc.TellFrac()
}

// BitLogp counts EncodeBitLogp.
func (c *Counter) BitLogp(bit bool, logp uint) {
	rng := c.rng >> logp
	if !bit {
		rng = c.rng - rng
	}
	c.set(rng)
}

// Laplace counts EncodeLaplaceTable with the size that LaplaceSizes has for
// the value's magnitude; zero tells whether that is zero.
func (c *Counter) Laplace(size uint16, zero bool) {
	r := c.rng >> 15
	rng := r * uint32(size)
	if zero {
		// The first symbol also gets what the division by 2^15 leaves.
		rng += c.rng & (1<<15 - 1)
	}
	c.set(rng)
}

// set makes rng > 0 the range and normalizes it: it must be above
// 2^23 = CodeBot, so rng-1 has at most eight leading zeros.
func (c *Counter) set(rng uint32) {
	shift := (bits.LeadingZeros32(rng-1) - 1) &^ 7
	c.rng = rng << (uint(shift) & 31)
	c.nbits += int32(shift)
}

// LaplaceSizes has the frequency of each of the values +-k of a LaplaceTable
// by k, and zero for those that EncodeLaplaceTable leaves to EncodeLaplace.
type LaplaceSizes [32]uint16

// Sizes returns the frequencies of t.
func (t *LaplaceTable) Sizes() (s LaplaceSizes) {
	s[0] = uint16(1<<15 - uint32(t.rev[1]))
	last := int(t.last)
	for k := 1; k < last; k++ {
		s[k] = (t.rev[k] - t.rev[k+1]) >> 1
	}
	if t.lastFs > laplaceMinp {
		s[last] = t.lastFs
	}
	return s
}
