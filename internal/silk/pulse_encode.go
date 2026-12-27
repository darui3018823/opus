package silk

import (
	"math/bits"

	"github.com/darui3018823/opus/internal/entcode"
)

// pulse_encode.go ports silk_encode_pulses (silk/encode_pulses.c) and
// silk_shell_encoder (silk/shell_coder.c).

// pulseBlock is a block of 16 pulses. p0 has their magnitudes, divided by two
// nLShifts times, and p1, p2, p3 and sum those added up in pairs, fours,
// eights and all.
type pulseBlock struct {
	pulses   [shellCodecFrameLength]int16
	nonzero  uint32 // a bit for every pulse
	p0       [shellCodecFrameLength]int32
	p1       [8]int32
	p2       [4]int32
	p3       [2]int32
	sum      int32
	nLShifts int
}

func (e *Encoder) encodePulses(enc *entcode.Encoder, pulses []int16, signalType, quantOffset int) {
	e.pulseBlocks = makePulseBlocks(e.pulseBlocks, pulses, e.frameSize)
	blocks := e.pulseBlocks

	row := min(signalType>>1, 1)
	rateLevelIdx := selectPulseRateLevel(row, blocks)
	enc.EncodeIcdf(rateLevelIdx, silkRateLevelsICDF[row][:], 8)

	for i := range blocks {
		encodePulseBlockSum(enc, rateLevelIdx, &blocks[i])
	}
	for i := range blocks {
		if blocks[i].sum > 0 {
			encodeShellBlock(enc, &blocks[i])
		}
	}
	for i := range blocks {
		if blocks[i].nLShifts > 0 {
			encodePulseLSBs(enc, &blocks[i])
		}
	}
	encodePulseSigns(enc, blocks, signalType, quantOffset)
}

// makePulseBlocks splits the pulses into blocks, reusing dst's capacity.
// Pulses past the end are zero.
func makePulseBlocks(dst []pulseBlock, pulses []int16, frameSize int) []pulseBlock {
	n := (frameSize + shellCodecFrameLength - 1) >> log2ShellCodecFrameLen
	if cap(dst) < n {
		dst = make([]pulseBlock, n)
	}
	blocks := dst[:n]
	for i := range blocks {
		b := &blocks[i]
		if rest := pulses[min(i*shellCodecFrameLength, len(pulses)):]; len(rest) >= shellCodecFrameLength {
			b.pulses = [shellCodecFrameLength]int16(rest)
		} else {
			b.pulses = [shellCodecFrameLength]int16{}
			copy(b.pulses[:], rest)
		}
		b.nonzero = 0
		for j, p := range b.pulses {
			v := int32(p)
			sign := v >> 31
			v = v ^ sign - sign
			b.p0[j] = v
			b.nonzero |= uint32(-v) >> 31 << uint(j)
		}
		// Scale the block down until every level of the shell tree fits its
		// table, not only the total.
		b.nLShifts = 0
		for !b.combine() {
			b.nLShifts++
			for j := range b.p0 {
				b.p0[j] >>= 1
			}
		}
	}
	return blocks
}

// combine adds up the magnitudes like combine_and_check and reports whether
// all sums are within silk_max_pulses_table {8, 10, 12, 16}.
func (b *pulseBlock) combine() bool {
	var over int32 // negative if one is not
	for i := range b.p1 {
		s := b.p0[2*i] + b.p0[2*i+1]
		b.p1[i] = s
		over |= 8 - s
	}
	for i := range b.p2 {
		s := b.p1[2*i] + b.p1[2*i+1]
		b.p2[i] = s
		over |= 10 - s
	}
	b.p3[0], b.p3[1] = b.p2[0]+b.p2[1], b.p2[2]+b.p2[3]
	b.sum = b.p3[0] + b.p3[1]
	over |= (12 - b.p3[0]) | (12 - b.p3[1]) | (16 - b.sum)
	return over >= 0
}

// selectPulseRateLevel mirrors silk_encode_pulses' rate-level search: the
// integer Q5 bit costs of silk_rate_levels_BITS_Q5 and
// silk_pulses_per_block_BITS_Q5 (scaled-down blocks cost the escape entry),
// with the first minimum winning ties.
func selectPulseRateLevel(row int, blocks []pulseBlock) int {
	// Three lanes of 16 bits per level add up nine costs at a time. They do
	// not carry, as a frame has 20 blocks and the costs are at most 255.
	var sum [3]uint64
	for i := range blocks {
		s := blocks[i].sum
		if blocks[i].nLShifts > 0 {
			s = silkMaxPulses + 1
		}
		c := &pulseSumCosts[s]
		sum[0] += c[0]
		sum[1] += c[1]
		sum[2] += c[2]
	}
	bestLevel, minSumBitsQ5 := 0, int32(1<<31-1)
	for level, bitsQ5 := range silkRateLevelsBitsQ5[row] {
		bitsQ5 += int32(sum[level>>2] >> uint(level&3*16) & 0xffff)
		if bitsQ5 < minSumBitsQ5 {
			minSumBitsQ5 = bitsQ5
			bestLevel = level
		}
	}
	return bestLevel
}

// pulseSumCosts[s] has silkPulsesPerBlockBitsQ5[level][s] for the nine levels,
// four to a word.
var pulseSumCosts = func() (t [silkMaxPulses + 2][3]uint64) {
	for level, costs := range silkPulsesPerBlockBitsQ5 {
		for s, c := range costs {
			t[s][level>>2] |= uint64(c) << uint(level&3*16)
		}
	}
	return t
}()

func encodePulseBlockSum(enc *entcode.Encoder, rateLevelIdx int, block *pulseBlock) {
	if block.nLShifts == 0 {
		enc.EncodeIcdf(int(block.sum), silkPulsesPerBlockICDF[rateLevelIdx][:], 8)
		return
	}

	enc.EncodeIcdf(silkMaxPulses+1, silkPulsesPerBlockICDF[rateLevelIdx][:], 8)
	for shift := 1; shift < block.nLShifts; shift++ {
		enc.EncodeIcdf(silkMaxPulses+1, silkPulsesPerBlockICDF[nRateLevels-1][:], 8)
	}
	offset := 0
	if block.nLShifts == 10 {
		offset = 1
	}
	enc.EncodeIcdf(int(block.sum), silkPulsesPerBlockICDF[nRateLevels-1][offset:], 8)
}

// encodeShellBlock codes how each sum of the tree splits into two, leaving
// out those that are zero.
func encodeShellBlock(enc *entcode.Encoder, b *pulseBlock) {
	encodeShellSplit(enc, b.p3[0], b.sum, &silkShellCodeTable3)
	for i := range b.p3 {
		if b.p3[i&1] == 0 {
			continue
		}
		encodeShellSplit(enc, b.p2[2*i], b.p3[i&1], &silkShellCodeTable2)
		for j := 2 * i; j < 2*i+2; j++ {
			if b.p2[j&3] == 0 {
				continue
			}
			encodeShellSplit(enc, b.p1[2*j&7], b.p2[j&3], &silkShellCodeTable1)
			for k := 2 * j; k < 2*j+2; k++ {
				if b.p1[k&7] != 0 {
					encodeShellSplit(enc, b.p0[2*k&15], b.p1[k&7], &silkShellCodeTable0)
				}
			}
		}
	}
}

// encodeShellSplit codes the first part of a sum above zero.
func encodeShellSplit(enc *entcode.Encoder, first, sum int32, table *[152]uint8) {
	enc.EncodeIcdf(int(first), table[silkShellCodeTableOffsets[sum]:], 8)
}

func encodePulseLSBs(enc *entcode.Encoder, block *pulseBlock) {
	for _, p := range block.pulses {
		absQ := int(p)
		if absQ < 0 {
			absQ = -absQ
		}
		for bit := block.nLShifts - 1; bit >= 0; bit-- {
			enc.EncodeIcdf((absQ>>bit)&1, silkLSBICDFDec[:], 8)
		}
	}
}

func encodePulseSigns(enc *entcode.Encoder, blocks []pulseBlock, signalType, quantOffset int) {
	icdf := &silkSignICDF[min(max(signalType*2+quantOffset, 0), 5)]
	for i := range blocks {
		b := &blocks[i]
		p := b.sum & 0x1F
		if p == 0 {
			continue
		}
		icdf2 := [2]uint8{icdf[min(p, 6)], 0}
		for m := b.nonzero; m != 0; m &= m - 1 {
			// 1 for a positive pulse, 0 for a negative one
			positive := ^uint16(b.pulses[bits.TrailingZeros32(m)&15]) >> 15
			enc.EncodeIcdf(int(positive), icdf2[:], 8)
		}
	}
}
