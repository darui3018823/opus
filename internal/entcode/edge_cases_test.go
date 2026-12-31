package entcode

import (
	"bytes"
	"testing"
)

func TestTellFracCorrectionBoundary(t *testing.T) {
	// Test exact r == tellFracCorrection[b] (must NOT increment b) and
	// r == tellFracCorrection[b]+1 (MUST increment b) for both Decoder and Encoder.
	for b := 0; b < 8; b++ {
		thresh := tellFracCorrection[b]
		for _, delta := range []uint32{0, 1} {
			r := thresh + delta
			if r >= 65536 {
				continue
			}
			// Shift r into [CodeBot+1, CodeTop] with l = ILog(rng) = 31 (shift by 15).
			rng := r << 15
			if ILog(rng) != 31 {
				t.Fatalf("b=%d delta=%d: unexpected ILog(0x%08x)=%d", b, delta, rng, ILog(rng))
			}

			dec := NewDecoder([]byte{0, 0, 0, 0})
			dec.rng = rng
			wantB := b
			if delta == 1 {
				wantB = b + 1
			}
			wantDec := (dec.nbitsTotal() << 3) - ((31 << 3) + wantB)
			if got := dec.TellFrac(); got != wantDec {
				t.Errorf("Decoder.TellFrac b=%d r=%d: got %d, want %d", b, r, got, wantDec)
			}

			enc := NewEncoder(32)
			enc.rng = rng
			wantEnc := (enc.ecNbitsTotal() << 3) - ((31 << 3) + wantB)
			if got := enc.TellFrac(); got != wantEnc {
				t.Errorf("Encoder.TellFrac b=%d r=%d: got %d, want %d", b, r, got, wantEnc)
			}
		}
	}
}

func TestDecodeUpdateStaleExtCache(t *testing.T) {
	enc := NewEncoder(64)
	enc.Encode(1, 2, 5)
	enc.Encode(4, 7, 13)
	enc.Encode(0, 3, 17)
	enc.Flush()
	data := enc.Bytes()

	ref := NewDecoder(data)
	ref.Decode(5)
	ref.DecodeUpdate(1, 2, 5)
	ref.Decode(13)
	ref.DecodeUpdate(4, 7, 13)
	sRef := ref.Decode(17)
	ref.DecodeUpdate(0, 3, 17)

	// Poison ext cache by not calling Decode(13) before DecodeUpdate(4, 7, 13).
	dec := NewDecoder(data)
	dec.Decode(5)
	dec.DecodeUpdate(1, 2, 5)
	// ext still holds values from ft=5 / earlier rng.
	dec.DecodeUpdate(4, 7, 13)
	sGot := dec.Decode(17)
	dec.DecodeUpdate(0, 3, 17)

	if sGot != sRef || dec.GetRng() != ref.GetRng() || dec.GetDif() != ref.GetDif() {
		t.Fatalf("stale ext cache mismatch: got (s=%d rng=0x%08x dif=0x%08x), want (s=%d rng=0x%08x dif=0x%08x)",
			sGot, dec.GetRng(), dec.GetDif(), sRef, ref.GetRng(), ref.GetDif())
	}
}

func TestEncodeDecodeBitBoundary(t *testing.T) {
	// Roundtrip at prob=16384 (50/50, used by recursive PVQ sign coding).
	bitsSeq := []bool{false, true, true, false, false, true, false, true}
	enc := NewEncoder(64)
	for _, b := range bitsSeq {
		enc.EncodeBit(b, 16384)
	}
	enc.Flush()

	dec := NewDecoder(enc.Bytes())
	for i, want := range bitsSeq {
		if got := dec.DecodeBit(16384); got != want {
			t.Fatalf("bit %d: got %v, want %v", i, got, want)
		}
	}

	// Exact boundary: dif == trueWidth must decode as false, dif == trueWidth-1 as true.
	for _, prob := range []uint16{1, 4096, 16384, 28000} {
		decFalse := NewDecoder([]byte{0, 0, 0, 0})
		trueWidth := (decFalse.rng >> 15) * uint32(prob)
		decFalse.win = uint64(trueWidth) << 32
		if got := decFalse.DecodeBit(prob); got != false {
			t.Fatalf("DecodeBit(prob=%d) at dif==trueWidth: got %v, want false", prob, got)
		}

		decTrue := NewDecoder([]byte{0, 0, 0, 0})
		decTrue.win = uint64(trueWidth-1) << 32
		if got := decTrue.DecodeBit(prob); got != true {
			t.Fatalf("DecodeBit(prob=%d) at dif==trueWidth-1: got %v, want true", prob, got)
		}
	}
}

func TestDecoderBytesLeftWithRawBits(t *testing.T) {
	enc := NewEncoder(32)
	for i := 0; i < 12; i++ {
		enc.EncodeIcdf(i%4, []uint8{192, 128, 64, 0}, 8)
	}
	enc.EncodeBits(0x123456, 24)
	enc.EncodeBits(0xABCD, 16)
	enc.Flush()
	data := enc.Bytes()

	dec := NewDecoder(data)
	before := dec.BytesLeft()
	_ = dec.DecodeBits(24)
	_ = dec.DecodeBits(16)
	after := dec.BytesLeft()
	if after >= before {
		t.Fatalf("BytesLeft did not decrease after reading 40 raw bits: before=%d after=%d", before, after)
	}
	if want := len(data) - dec.GetPos() - dec.GetEndOffs(); after != want {
		t.Fatalf("BytesLeft = %d, want %d", after, want)
	}
}

func TestEncoderShrinkBelowUsedIsNoOp(t *testing.T) {
	enc := NewEncoder(40)
	for i := 0; i < 20; i++ {
		enc.EncodeIcdf(i%4, []uint8{192, 128, 64, 0}, 8)
	}
	enc.EncodeBits(0x1234, 16)
	// Attempt to shrink below already-used bytes must be ignored.
	enc.Shrink(1)
	enc.Flush()
	if got := len(enc.Bytes()); got != 40 {
		t.Fatalf("len(Bytes()) after invalid Shrink(1) = %d, want 40", got)
	}
}

func TestEncoderUsedBytesMinimumTwo(t *testing.T) {
	enc := NewEncoder(32)
	enc.EncodeBitLogp(false, 1)
	if got := enc.UsedBytes(); got != 2 {
		t.Fatalf("UsedBytes() for 1-bit stream before Flush = %d, want 2", got)
	}
	empty := NewEncoder(32)
	empty.Flush()
	if got := empty.UsedBytes(); got != 2 {
		t.Fatalf("UsedBytes() for empty flushed stream = %d, want 2", got)
	}
}

func TestPatchInitialBitsAllBranches(t *testing.T) {
	// 1. Default branch: fewer than nbits encoded -> returns false.
	enc0 := NewEncoder(16)
	if enc0.PatchInitialBits(0b11, 2) {
		t.Fatalf("PatchInitialBits on empty encoder returned true, want false")
	}

	// 2. val branch: enough bits encoded so rng <= CodeTop>>nbits, no renormalize yet (rem < 0, len(buf) == 0).
	encVal := NewEncoder(16)
	encVal.EncodeBitLogp(false, 1)
	encVal.EncodeBitLogp(false, 1)
	encVal.EncodeBitLogp(false, 1)
	if len(encVal.buf) != 0 || encVal.rem >= 0 {
		t.Fatalf("expected val branch state, got len(buf)=%d rem=%d", len(encVal.buf), encVal.rem)
	}
	if !encVal.PatchInitialBits(0b101, 3) {
		t.Fatalf("PatchInitialBits (val branch) returned false")
	}
	encVal.Flush()
	decVal := NewDecoder(encVal.Bytes())
	for i, want := range []bool{true, false, true} {
		if got := decVal.DecodeBitLogp(1); got != want {
			t.Fatalf("val branch bit %d: got %v, want %v", i, got, want)
		}
	}

	// 3. rem branch: first byte shifted into rem, buf still empty.
	encRem := NewEncoder(16)
	for i := 0; i < 10; i++ {
		encRem.EncodeBitLogp(false, 1)
	}
	if len(encRem.buf) != 0 || encRem.rem < 0 {
		t.Fatalf("expected rem branch state, got len(buf)=%d rem=%d", len(encRem.buf), encRem.rem)
	}
	if !encRem.PatchInitialBits(0b1101, 4) {
		t.Fatalf("PatchInitialBits (rem branch) returned false")
	}
	encRem.Flush()
	decRem := NewDecoder(encRem.Bytes())
	for i, want := range []bool{true, true, false, true} {
		if got := decRem.DecodeBitLogp(1); got != want {
			t.Fatalf("rem branch bit %d: got %v, want %v", i, got, want)
		}
	}

	// 4. buf branch: first byte finalized into buf[0].
	encBuf := NewEncoder(32)
	for i := 0; i < 24; i++ {
		encBuf.EncodeBitLogp(false, 1)
	}
	if len(encBuf.buf) == 0 {
		t.Fatalf("expected buf branch state, got len(buf)=0")
	}
	if !encBuf.PatchInitialBits(0b1011, 4) {
		t.Fatalf("PatchInitialBits (buf branch) returned false")
	}
	encBuf.Flush()
	decBuf := NewDecoder(encBuf.Bytes())
	for i, want := range []bool{true, false, true, true} {
		if got := decBuf.DecodeBitLogp(1); got != want {
			t.Fatalf("buf branch bit %d: got %v, want %v", i, got, want)
		}
	}
}

func TestEncodeBitsExact32BitWindow(t *testing.T) {
	// used=7 (< 8) + nbits=25 == 32 must NOT prematurely flush a byte when used < 8.
	enc := NewEncoder(32)
	enc.EncodeBitLogp(true, 1)
	const v1 = uint32(0x5A)      // 7 bits
	const v2 = uint32(0x1ABCDEF) // 25 bits
	enc.EncodeBits(v1, 7)
	enc.EncodeBits(v2, 25)
	enc.Flush()

	dec := NewDecoder(enc.Bytes())
	if !dec.DecodeBitLogp(1) {
		t.Fatalf("leading bit mismatch")
	}
	if got := dec.DecodeBits(7); got != v1 {
		t.Fatalf("first raw bits: got 0x%x, want 0x%x", got, v1)
	}
	if got := dec.DecodeBits(25); got != v2 {
		t.Fatalf("second raw bits: got 0x%x, want 0x%x", got, v2)
	}
}

func TestCloneIntoAndResetStateCompleteness(t *testing.T) {
	src := NewEncoder(48)
	for i := 0; i < 12; i++ {
		src.EncodeIcdf(i%4, []uint8{192, 128, 64, 0}, 8)
	}
	// Exceed 32 raw bits so endBytes is populated before CloneInto.
	src.EncodeBits(0x123456, 24)
	src.EncodeBits(0xABCD, 16)
	src.EncodeBits(0x5, 3)
	src.AddTellBits(19)
	if len(src.endBytes) == 0 {
		t.Fatalf("expected non-empty endBytes before CloneInto")
	}

	dst := NewEncoder(48)
	dst.EncodeBits(0xFF, 8)
	src.CloneInto(dst)

	if dst.Tell() != src.Tell() {
		t.Fatalf("CloneInto Tell mismatch: got %d, want %d", dst.Tell(), src.Tell())
	}
	src.Flush()
	dst.Flush()
	if !bytes.Equal(src.Bytes(), dst.Bytes()) {
		t.Fatalf("CloneInto Bytes mismatch:\ngot  %x\nwant %x", dst.Bytes(), src.Bytes())
	}

	// Reset must clear nbitsExtra and mergeUsed/mergeBits (even before any new raw
	// bits are written, e.g. an empty flushed packet or pre-Flush Bytes call).
	src.Reset(32)
	fresh := NewEncoder(32)
	src.Flush()
	fresh.Flush()
	if !bytes.Equal(src.Bytes(), fresh.Bytes()) {
		t.Fatalf("Reset left stale merge state on empty flush: got %x, want %x", src.Bytes(), fresh.Bytes())
	}
	src.EncodeBitLogp(true, 1)
	fresh.EncodeBitLogp(true, 1)
	if src.Tell() != fresh.Tell() {
		t.Fatalf("Reset left stale Tell: got %d, want %d", src.Tell(), fresh.Tell())
	}
}
