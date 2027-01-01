package opus

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"testing"
)

// The functions named ref* are the direct forms of the multichannel layers,
// sample by sample and packet by packet, that the block and append versions
// must reproduce bit for bit.

func refDemixFloat(m *MappingMatrix, columns int, coded []float32) []float32 {
	frames := len(coded) / m.cols
	acc := make([]float32, frames*m.rows)
	for col := 0; col < columns; col++ {
		for i := 0; i < frames; i++ {
			x := coded[i*m.cols+col]
			for row := 0; row < m.rows; row++ {
				c := float32(1.0/32768) * float32(m.data[col*m.rows+row])
				acc[i*m.rows+row] += float32(c * x)
			}
		}
	}
	return acc
}

func refDemixInt16(m *MappingMatrix, columns int, coded []float32) []int16 {
	frames := len(coded) / m.cols
	out := make([]int16, frames*m.rows)
	for col := 0; col < columns; col++ {
		for i := 0; i < frames; i++ {
			x := int32(libopusFloatToInt16(float64(coded[i*m.cols+col])))
			for row := 0; row < m.rows; row++ {
				tmp := int32(m.data[col*m.rows+row]) * x
				out[i*m.rows+row] = int16(int32(out[i*m.rows+row]) + (tmp+16384)>>15)
			}
		}
	}
	return out
}

func refDemixInt24(m *MappingMatrix, columns int, coded []float32) []int32 {
	frames := len(coded) / m.cols
	out := make([]int32, frames*m.rows)
	for col := 0; col < columns; col++ {
		for i := 0; i < frames; i++ {
			x := int64(res2Int24(float64(coded[i*m.cols+col])))
			for row := 0; row < m.rows; row++ {
				out[i*m.rows+row] += int32((int64(m.data[col*m.rows+row])*x + 16384) >> 15)
			}
		}
	}
	return out
}

func refMultiplyIn(m *MappingMatrix, input []float64) []float32 {
	frames := len(input) / m.cols
	out := make([]float32, frames*m.rows)
	for i := 0; i < frames; i++ {
		for row := 0; row < m.rows; row++ {
			var sum float32
			for col := 0; col < m.cols; col++ {
				sum += float32(float32(m.data[col*m.rows+row]) * float32(input[i*m.cols+col]))
			}
			out[row*frames+i] = float32(1.0/32768) * sum
		}
	}
	return out
}

// equalFloatBits compares bit patterns; NaNs only have to be NaNs.
func equalFloatBits(a, b []float32) error {
	if len(a) != len(b) {
		return fmt.Errorf("%d values, want %d", len(a), len(b))
	}
	for i := range a {
		if math.Float32bits(a[i]) != math.Float32bits(b[i]) && (a[i] == a[i] || b[i] == b[i]) {
			return fmt.Errorf("value %d = %g (%08x), want %g (%08x)", i, a[i], math.Float32bits(a[i]), b[i], math.Float32bits(b[i]))
		}
	}
	return nil
}

func randomMatrix(rng *rand.Rand, rows, cols int) *MappingMatrix {
	data := make([]int16, rows*cols)
	for i := range data {
		switch rng.Intn(6) {
		case 0:
		case 1:
			data[i] = -32768
		case 2:
			data[i] = 32767
		default:
			data[i] = int16(rng.Intn(65536) - 32768)
		}
	}
	m, err := NewMappingMatrix(rows, cols, 0, data)
	if err != nil {
		panic(err)
	}
	return m
}

// matrixTestSample draws PCM of the given kind: 0 in range, 1 beyond full
// scale and with signed zeros, 2 with infinities, NaNs and huge values.
func matrixTestSample(rng *rand.Rand, kind int) float32 {
	switch rng.Intn(12) {
	case 0:
		return float32(math.Copysign(0, -1))
	case 1:
		return []float32{-1, 1, 0.5 / 32768, -1.5 / 32768, 1e-42}[rng.Intn(5)]
	case 2:
		if kind > 0 {
			return 300 * (2*rng.Float32() - 1)
		}
	case 3:
		if kind > 1 {
			return []float32{float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.NaN()), 3e38, -3e38}[rng.Intn(5)]
		}
	}
	return 2*rng.Float32() - 1
}

func TestProjectionMatrixProductsMatchReference(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for iter := 0; iter < 400; iter++ {
		coupled := rng.Intn(8)
		streams := max(1, coupled+rng.Intn(6))
		coded := streams + coupled
		rows := 1 + rng.Intn(coded)
		kind := rng.Intn(3)
		frames := []int{1, 7, 20, 120, 255, 256, 257, 960, 1111}[rng.Intn(9)]
		matrix := randomMatrix(rng, rows, coded)
		if matrices, err := predefinedAmbisonicsMatrices(coded); err == nil && rng.Intn(2) == 0 {
			matrix, rows = matrices.demixing, coded
		}
		dec, err := NewProjectionDecoder(48000, rows, streams, coupled, matrix.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		interleaved := make([]float32, frames*coded)
		for i := range interleaved {
			interleaved[i] = matrixTestSample(rng, kind)
		}
		for s := 0; s < streams; s++ {
			first, n := s+coupled, 1
			if s < coupled {
				first, n = 2*s, 2
			}
			pcm := make([]float32, frames*n)
			for i := range pcm {
				pcm[i] = interleaved[i/n*coded+first+i%n]
			}
			dec.multistream.streamPCM[s] = pcm
		}
		name := fmt.Sprintf("iteration %d: %dx%d, %d frames, input %d", iter, rows, coded, frames, kind)
		columns := dec.demixedColumns()
		for pass := 0; pass < 2; pass++ { // the second one reuses the buffers
			if err := equalFloatBits(dec.demixNew(frames), refDemixFloat(matrix, columns, interleaved)); err != nil {
				t.Fatalf("%s: float: %v", name, err)
			}
			pcm16 := make([]int16, frames*rows)
			dec.demixInt16(pcm16, frames)
			for i, want := range refDemixInt16(matrix, columns, interleaved) {
				if pcm16[i] != want {
					t.Fatalf("%s: int16 sample %d = %d, want %d", name, i, pcm16[i], want)
				}
			}
			if kind > 1 {
				continue // float to int32 is not defined for these
			}
			pcm24 := make([]int32, frames*rows)
			dec.demixInt24(pcm24, frames)
			for i, want := range refDemixInt24(matrix, columns, interleaved) {
				if pcm24[i] != want {
					t.Fatalf("%s: int24 sample %d = %d, want %d", name, i, pcm24[i], want)
				}
			}
		}

		square := randomMatrix(rng, coded, coded)
		if matrices, err := predefinedAmbisonicsMatrices(coded); err == nil {
			square = matrices.mixing
		}
		input := make([]float64, len(interleaved))
		for i, v := range interleaved {
			input[i] = float64(v)
		}
		planes := make([]float32, len(input))
		square.multiplyPlanes(planes, input, frames, &dec.scratch)
		if err := equalFloatBits(planes, refMultiplyIn(square, input)); err != nil {
			t.Fatalf("%s: mixing: %v", name, err)
		}
	}
}

// TestDemixInt16EveryProduct covers the rounding of every coefficient with
// the samples around its ties and at the ends of the range.
func TestDemixInt16EveryProduct(t *testing.T) {
	samples := []int{-32768, -32767, -16385, -16384, -16383, -3, -2, -1, 0, 1, 2, 3, 16383, 16384, 16385, 32766, 32767}
	pcm := make([]float32, len(samples))
	for i, v := range samples {
		pcm[i] = float32(v) / 32768
	}
	dec, err := NewProjectionDecoder(48000, 1, 1, 0, []byte{0, 0})
	if err != nil {
		t.Fatal(err)
	}
	dec.multistream.streamPCM[0] = pcm
	out := make([]int16, len(samples))
	for m := -32768; m <= 32767; m++ {
		dec.demixing.data[0] = int16(m)
		dec.demixInt16(out, len(samples))
		for i, x := range samples {
			if want := int16((m*x + 16384) >> 15); out[i] != want {
				t.Fatalf("%d * %d = %d, want %d", m, x, out[i], want)
			}
		}
	}
}

func TestMultistreamMappingMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for iter := 0; iter < 500; iter++ {
		streams := 1 + rng.Intn(5)
		coupled := rng.Intn(streams + 1)
		coded := streams + coupled
		channels := 1 + rng.Intn(9)
		mapping := make([]byte, channels)
		for i := range mapping {
			mapping[i] = byte(rng.Intn(coded + 1))
			if int(mapping[i]) == coded {
				mapping[i] = 255
			}
			if rng.Intn(3) == 0 && i < coded {
				mapping[i] = byte(i)
			}
		}
		dec, err := NewMultistreamDecoder(48000, channels, streams, coupled, mapping)
		if err != nil {
			t.Fatal(err)
		}
		frames := 1 + rng.Intn(40)
		for s := range dec.streamPCM {
			dec.streamPCM[s] = make([]float32, frames*dec.decoders[s].channels)
			for i := range dec.streamPCM[s] {
				dec.streamPCM[s][i] = matrixTestSample(rng, 0)
			}
		}
		want := make([]float32, frames*channels)
		for c, mapped := range mapping {
			if mapped == 255 {
				continue
			}
			s, k := codedChannelLocation(int(mapped), coupled)
			for i := 0; i < frames; i++ {
				want[i*channels+c] = dec.streamPCM[s][i*dec.decoders[s].channels+k]
			}
		}
		// The caller's buffers hold old samples.
		f32, f64 := make([]float32, len(want)), make([]float64, len(want))
		i16, i24 := make([]int16, len(want)), make([]int32, len(want))
		for i := range want {
			f32[i], f64[i], i16[i], i24[i] = 9, 9, 9, 9
		}
		dec.writeFloat32(f32, frames)
		dec.writeFloat64(f64, frames)
		dec.writeInt16(i16, frames)
		dec.writeInt24(i24, frames)
		if err := equalFloatBits(f32, want); err != nil {
			t.Fatalf("mapping %v of %d+%d: %v", mapping, streams, coupled, err)
		}
		for i, v := range want {
			if math.Float64bits(f64[i]) != math.Float64bits(float64(v)) ||
				i16[i] != libopusFloatToInt16(float64(v)) || i24[i] != res2Int24(float64(v)) {
				t.Fatalf("mapping %v of %d+%d: sample %d = %g, %d, %d for %g", mapping, streams, coupled, i, f64[i], i16[i], i24[i], v)
			}
		}
	}
}

func refParseSelfDelimited(data []byte) ([]byte, int, error) {
	if len(data) < 2 {
		return nil, 0, errors.New("truncated")
	}
	pos, count, cbr, padding := 1, 1, false, 0
	switch data[0] & 3 {
	case 1:
		count, cbr = 2, true
	case 2:
		count = 2
	case 3:
		ch := data[pos]
		pos++
		count, cbr = int(ch&0x3F), ch&0x80 == 0
		if count < 1 || count > 48 {
			return nil, 0, errors.New("frame count")
		}
		for more := ch&0x40 != 0; more; pos++ {
			if pos >= len(data) {
				return nil, 0, errors.New("padding")
			}
			more = data[pos] == 255
			padding += min(int(data[pos]), 254)
		}
	}
	var sizes []int
	for coded := 1; coded == 1 || !cbr && coded <= count; coded++ {
		n, used, err := parseOpusFrameLength(data[pos:])
		if err != nil {
			return nil, 0, err
		}
		sizes = append(sizes, n)
		pos += used
	}
	for len(sizes) < count {
		sizes = append(sizes, sizes[0])
	}
	var frames [][]byte
	for _, n := range sizes {
		if pos+n > len(data) {
			return nil, 0, errors.New("exceeds input")
		}
		frames = append(frames, data[pos:pos+n])
		pos += n
	}
	if pos+padding > len(data) {
		return nil, 0, errors.New("exceeds input")
	}
	payload, code, err := packOpusFrames(frames, !cbr && count > 1)
	if err != nil {
		return nil, 0, err
	}
	return append([]byte{data[0]&0xFC | byte(code)}, payload...), pos + padding, nil
}

func TestSelfDelimitedParserMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	accepted := 0
	for iter := 0; iter < 60000; iter++ {
		data := make([]byte, rng.Intn(80))
		rng.Read(data)
		if len(data) > 2 && rng.Intn(2) == 0 {
			// Few frames with short sizes.
			data[1] = data[1]&0xC0 | byte(rng.Intn(6))
			for i := 2; i < len(data) && i < 10; i++ {
				data[i] = byte(rng.Intn(12))
			}
		}
		want, wantUsed, wantErr := refParseSelfDelimited(data)
		got, used, err := parseSelfDelimitedPacket(data)
		if (err == nil) != (wantErr == nil) {
			t.Fatalf("%x: error %v, want %v", data, err, wantErr)
		}
		if err != nil {
			if !errors.Is(err, ErrInvalidPacket) {
				t.Fatalf("%x: error %v", data, err)
			}
			continue
		}
		accepted++
		if used != wantUsed || !bytes.Equal(got, want) {
			t.Fatalf("%x: %x (%d bytes), want %x (%d bytes)", data, got, used, want, wantUsed)
		}
		var h selfDelimitedHeader
		if err := h.parse(data); err != nil {
			t.Fatal(err)
		}
		for _, rate := range []int{0, 48000, 8000, 44100} {
			info, wantErr := inspectPacket(want, rate)
			samples, err := h.duration(rate)
			if fmt.Sprint(err) != fmt.Sprint(wantErr) || err == nil && samples != info.totalSamples {
				t.Fatalf("%x at %d Hz: duration (%d, %v), want (%d, %v)", data, rate, samples, err, info.totalSamples, wantErr)
			}
		}
	}
	if accepted < 5000 {
		t.Fatalf("only %d packets parsed", accepted)
	}
}

// refRepacketize frames packet through the packet helpers.
func refRepacketize(packet []byte, selfDelimited, pad bool, maxLen int) ([]byte, error) {
	frames, err := splitOpusFrames(packet[1:], int(packet[0]&3))
	if err != nil {
		return nil, err
	}
	equal := true
	for _, f := range frames {
		equal = equal && len(f) == len(frames[0])
	}
	payload, code, err := packOpusFrames(frames, !equal)
	if err != nil {
		return nil, err
	}
	var delimiter []byte
	if selfDelimited {
		if delimiter, err = encodeOpusFrameLength(len(frames[len(frames)-1])); err != nil {
			return nil, err
		}
	}
	size := 1 + len(delimiter) + len(payload)
	if pad && size < maxLen {
		code = 3
		if payload, err = packOpusFramesCode3(frames, !equal, false, 0); err != nil {
			return nil, err
		}
		if missing := maxLen - 1 - len(delimiter) - len(payload); missing > 0 {
			run, padBytes := libopusPaddingRun(missing)
			if payload, err = packOpusFramesCode3Run(frames, !equal, run, padBytes); err != nil {
				return nil, err
			}
			payload = payload[:len(payload)-padBytes]
			out := append([]byte{packet[0]&0xFC | 3}, insertDelimiter(payload, frames, delimiter)...)
			return append(out, make([]byte, padBytes)...), nil
		}
		size = maxLen
	}
	if size > maxLen {
		return nil, ErrBufferTooSmall
	}
	return append([]byte{packet[0]&0xFC | byte(code)}, insertDelimiter(payload, frames, delimiter)...), nil
}

func insertDelimiter(payload []byte, frames [][]byte, delimiter []byte) []byte {
	header := len(payload)
	for _, f := range frames {
		header -= len(f)
	}
	out := append([]byte(nil), payload[:header]...)
	out = append(out, delimiter...)
	return append(out, payload[header:]...)
}

func TestAppendRepacketizedMatchesReference(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	prefix := []byte("prefix")
	for iter := 0; iter < 20000; iter++ {
		count := []int{1, 1, 2, 2, 3, 6, 48}[rng.Intn(7)]
		frames := make([][]byte, count)
		size := []int{0, 1, 10, 250, 251, 252, 253, 256, 1275}[rng.Intn(9)]
		for i := range frames {
			n := size
			if iter%2 == 0 {
				n = min(MaxFrameBytes, max(0, size+rng.Intn(5)-2))
			}
			frames[i] = make([]byte, n)
			rng.Read(frames[i])
		}
		padBytes := 0
		if rng.Intn(3) == 0 {
			padBytes = rng.Intn(600)
		}
		payload, code, err := packOpusFramesPadded(frames, rng.Intn(2) == 0, padBytes)
		if err != nil {
			t.Fatal(err)
		}
		packet := append([]byte{0xE0 | byte(code)}, payload...) // CELT 2.5 ms
		plain, err := refRepacketize(packet, false, false, math.MaxInt)
		if err != nil {
			t.Fatal(err)
		}
		selfDelimited, pad := rng.Intn(2) == 0, rng.Intn(2) == 0
		maxLen := len(plain) + rng.Intn(12) - 4
		if rng.Intn(3) == 0 {
			maxLen = len(plain) + rng.Intn(2000)
		}
		want, wantErr := refRepacketize(packet, selfDelimited, pad, maxLen)
		got, err := appendRepacketized(append([]byte(nil), prefix...), packet, selfDelimited, pad, maxLen)
		if !errors.Is(err, wantErr) || (err == nil) != (wantErr == nil) {
			t.Fatalf("%d frames of %d bytes, delimited=%v pad=%v max=%d (plain %d): error %v, want %v", count, size, selfDelimited, pad, maxLen, len(plain), err, wantErr)
		}
		if err == nil && !bytes.Equal(got, append(append([]byte(nil), prefix...), want...)) {
			t.Fatalf("%d frames of %d bytes, delimited=%v pad=%v max=%d: packet differs", count, size, selfDelimited, pad, maxLen)
		}
	}
}

// TestMultistreamDecodeAllocations pins the decode paths into the caller's
// buffer to no allocation, and the others to the returned slice.
func TestMultistreamDecodeAllocations(t *testing.T) {
	const frameSize = 960
	enc, err := NewProjectionEncoder(48000, 6, MappingFamilyProjection, ApplicationAudio)
	if err != nil {
		t.Fatal(err)
	}
	pcm := make([]int16, frameSize*6)
	rng := rand.New(rand.NewSource(5))
	for i := range pcm {
		pcm[i] = int16(rng.Intn(8000) - 4000)
	}
	packet, err := enc.Encode(pcm, frameSize)
	if err != nil {
		t.Fatal(err)
	}
	projection, err := NewProjectionDecoder(48000, 6, enc.Streams(), enc.CoupledStreams(), enc.DemixingMatrixBytes())
	if err != nil {
		t.Fatal(err)
	}
	plain, err := NewMultistreamDecoder(48000, 6, enc.Streams(), enc.CoupledStreams(), []byte{0, 1, 2, 3, 4, 5})
	if err != nil {
		t.Fatal(err)
	}
	out24 := make([]int32, len(pcm))
	for _, tc := range []struct {
		name string
		want float64
		run  func() error
	}{
		{"projection/int16", 0, func() error { _, err := projection.Decode(packet, pcm); return err }},
		{"projection/int24", 0, func() error { _, err := projection.Decode24(packet, out24); return err }},
		{"projection/float32", 1, func() error { _, err := projection.DecodeFloat32(packet); return err }},
		{"multistream/int16", 0, func() error { _, err := plain.Decode(packet, pcm); return err }},
		{"multistream/int24", 0, func() error { _, err := plain.Decode24(packet, out24); return err }},
		{"multistream/float32", 1, func() error { _, err := plain.DecodeFloat32(packet); return err }},
		{"multistream/duration", 0, func() error {
			_, err := MultistreamPacketGetNumSamples(packet, enc.Streams(), 48000)
			return err
		}},
	} {
		if err := tc.run(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := testing.AllocsPerRun(20, func() { _ = tc.run() }); got > tc.want {
			t.Errorf("%s: %v allocations, want at most %v", tc.name, got, tc.want)
		}
	}
}

// TestMultistreamFECFailureKeepsState damages the SILK recovery data of the
// second stream. The call fails, and no stream, the concealing first one
// included, may have moved.
func TestMultistreamFECFailureKeepsState(t *testing.T) {
	const (
		rate      = 16000
		frameSize = 320
		lost      = 5
	)
	celtEnc, err := NewEncoder(rate, 1, ApplicationRestrictedLowDelay)
	if err != nil {
		t.Fatal(err)
	}
	silkEnc, err := NewEncoder(rate, 1, ApplicationVOIP)
	if err != nil {
		t.Fatal(err)
	}
	if err := silkEnc.SetBitrate(24000); err != nil {
		t.Fatal(err)
	}
	silkEnc.SetInbandFEC(true)
	silkEnc.SetPacketLossPerc(30)
	var celtPackets, silkPackets [][]byte
	for p := 0; p < 10; p++ {
		pcm := make([]float64, frameSize)
		for i := range pcm {
			at := float64(p*frameSize+i) / rate
			pcm[i] = .5*math.Sin(2*math.Pi*170*at) + .2*math.Sin(2*math.Pi*510*at)
		}
		a, err := celtEnc.EncodeFloat(pcm, frameSize)
		if err != nil {
			t.Fatal(err)
		}
		b, err := silkEnc.EncodeFloat(pcm, frameSize)
		if err != nil {
			t.Fatal(err)
		}
		celtPackets, silkPackets = append(celtPackets, a), append(silkPackets, b)
	}
	join := func(p int, silkPacket []byte) []byte {
		packet, err := joinMultistreamPackets([][]byte{celtPackets[p], silkPacket})
		if err != nil {
			t.Fatal(err)
		}
		return packet
	}
	newPrimed := func() *MultistreamDecoder {
		dec, err := NewMultistreamDecoder(rate, 2, 2, 0, []byte{0, 1})
		if err != nil {
			t.Fatal(err)
		}
		for p := 0; p < lost; p++ {
			if _, err := dec.DecodeFloat32(join(p, silkPackets[p])); err != nil {
				t.Fatal(err)
			}
		}
		return dec
	}
	dec, untouched := newPrimed(), newPrimed()
	rng := rand.New(rand.NewSource(6))
	failures := 0
	for try := 0; try < 3000 && failures < 20; try++ {
		bad := append([]byte(nil), silkPackets[lost+1][:2+rng.Intn(6)]...)
		rng.Read(bad[1:])
		if err := func() error {
			_, err := newPrimedClone(dec).DecodeFECFloat32(join(lost+1, bad), frameSize)
			return err
		}(); err == nil {
			continue
		}
		failures++
		if _, err := dec.DecodeFECFloat32(join(lost+1, bad), frameSize); err == nil {
			t.Fatal("damaged recovery data decoded the second time")
		}
	}
	if failures == 0 {
		t.Skip("no damaged packet failed to decode")
	}
	for p := lost + 1; p < 10; p++ {
		packet := join(p, silkPackets[p])
		got, err := dec.DecodeFloat32(packet)
		if err != nil {
			t.Fatal(err)
		}
		want, err := untouched.DecodeFloat32(packet)
		if err != nil {
			t.Fatal(err)
		}
		if err := equalFloatBits(got, want); err != nil {
			t.Fatalf("packet %d after %d failed recoveries: %v", p, failures, err)
		}
	}
}

func newPrimedClone(d *MultistreamDecoder) *MultistreamDecoder {
	clone := *d
	clone.streamPCM = make([][]float32, d.streams)
	clone.split = msPacketSplitter{}
	clone.decoders = nil
	for _, dec := range d.decoders {
		child, err := dec.cloneState()
		if err != nil {
			panic(err)
		}
		clone.decoders = append(clone.decoders, child)
	}
	return &clone
}
