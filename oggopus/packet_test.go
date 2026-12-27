package oggopus

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestPacketWriterReaderLacingContinuedAndGranule(t *testing.T) {
	var stream bytes.Buffer
	writer := NewPacketWriter(&stream, 0xdecafbad)
	large := make([]byte, MaxPageData+4975)
	for i := range large {
		large[i] = byte(i * 31)
	}
	if err := writer.WritePacket(large, PacketWriteOptions{GranulePosition: 960}); err != nil {
		t.Fatal(err)
	}
	if err := writer.WritePacket([]byte("tail"), PacketWriteOptions{
		GranulePosition: 1920,
		EOS:             true,
	}); err != nil {
		t.Fatal(err)
	}

	raw := stream.Bytes()
	first, n, err := ParsePage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !first.BOS() || first.Continued() || first.EOS() {
		t.Fatalf("first flags = 0x%02x", first.HeaderType)
	}
	if first.GranulePosition != -1 || len(first.Segments) != MaxSegments {
		t.Fatalf("first page granule/segments = %d/%d", first.GranulePosition, len(first.Segments))
	}
	second, _, err := ParsePage(raw[n:])
	if err != nil {
		t.Fatal(err)
	}
	if !second.Continued() || !second.EOS() {
		t.Fatalf("second flags = 0x%02x", second.HeaderType)
	}
	if second.GranulePosition != 1920 {
		t.Fatalf("second granule = %d", second.GranulePosition)
	}

	reader := NewPacketReader(bytes.NewReader(raw))
	gotLarge, err := reader.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotLarge.Data, large) {
		t.Fatal("large packet mismatch")
	}
	if !gotLarge.BOS {
		t.Fatal("multi-page first packet lost BOS metadata")
	}
	if gotLarge.GranulePosition != -1 || gotLarge.EOS {
		t.Fatalf("large packet metadata = granule %d, eos %v", gotLarge.GranulePosition, gotLarge.EOS)
	}
	gotTail, err := reader.Next()
	if err != nil {
		t.Fatal(err)
	}
	if string(gotTail.Data) != "tail" || gotTail.GranulePosition != 1920 || !gotTail.EOS {
		t.Fatalf("tail = %+v", gotTail)
	}
	if _, err := reader.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("end error = %v", err)
	}
	if !reader.EOS() {
		t.Fatal("EOS not retained")
	}
}

func TestPacketWriterExact255MultipleUsesZeroTerminator(t *testing.T) {
	var stream bytes.Buffer
	writer := NewPacketWriter(&stream, 1)
	packet := bytes.Repeat([]byte{9}, 510)
	if err := writer.WritePacket(packet, PacketWriteOptions{GranulePosition: 480, EOS: true}); err != nil {
		t.Fatal(err)
	}
	page, _, err := ParsePage(stream.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(page.Segments, []byte{255, 255, 0}) {
		t.Fatalf("lacing = %v", page.Segments)
	}
	reader := NewPacketReader(bytes.NewReader(stream.Bytes()))
	got, err := reader.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Data, packet) {
		t.Fatal("packet mismatch")
	}
}

func TestPacketWriterFullPageStartsNextPacketFresh(t *testing.T) {
	var stream bytes.Buffer
	writer := NewPacketWriter(&stream, 5)
	for i := range MaxSegments {
		if err := writer.WritePacket([]byte{byte(i)}, PacketWriteOptions{GranulePosition: int64(i + 1)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.WritePacket([]byte("next"), PacketWriteOptions{GranulePosition: 256, EOS: true}); err != nil {
		t.Fatal(err)
	}
	first, n, err := ParsePage(stream.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := ParsePage(stream.Bytes()[n:])
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Segments) != MaxSegments || second.Continued() {
		t.Fatalf("page boundary: first segments %d, second flags 0x%02x", len(first.Segments), second.HeaderType)
	}
}

func TestPacketWriterSpilledPageKeepsCompletedGranule(t *testing.T) {
	var stream bytes.Buffer
	writer := NewPacketWriter(&stream, 6)
	if err := writer.WritePacket(make([]byte, 10), PacketWriteOptions{GranulePosition: 960}); err != nil {
		t.Fatal(err)
	}
	// The next packet fills the rest of the page and continues on the next.
	if err := writer.WritePacket(make([]byte, 255*300), PacketWriteOptions{GranulePosition: 1920, EOS: true}); err != nil {
		t.Fatal(err)
	}
	first, n, err := ParsePage(stream.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Segments) != MaxSegments || first.Segments[MaxSegments-1] != 255 {
		t.Fatalf("first page segments = %d, last lace %d", len(first.Segments), first.Segments[len(first.Segments)-1])
	}
	if first.GranulePosition != 960 {
		t.Fatalf("first page granule = %d, want 960 (the packet completed on it)", first.GranulePosition)
	}
	second, _, err := ParsePage(stream.Bytes()[n:])
	if err != nil {
		t.Fatal(err)
	}
	if !second.Continued() || second.GranulePosition != 1920 {
		t.Fatalf("second page continued=%v granule=%d", second.Continued(), second.GranulePosition)
	}
}

func TestPacketReaderSequenceContinuationAndTruncation(t *testing.T) {
	first := Page{
		Version:         0,
		GranulePosition: -1,
		Serial:          9,
		Sequence:        0,
		Segments:        []byte{255},
		Data:            bytes.Repeat([]byte{1}, 255),
	}
	second := Page{
		Version:         0,
		HeaderType:      HeaderContinued,
		GranulePosition: 960,
		Serial:          9,
		Sequence:        1,
		Segments:        []byte{1},
		Data:            []byte{2},
	}
	var valid bytes.Buffer
	if err := WritePage(&valid, first); err != nil {
		t.Fatal(err)
	}
	if err := WritePage(&valid, second); err != nil {
		t.Fatal(err)
	}

	truncated := NewPacketReader(bytes.NewReader(valid.Bytes()[:len(valid.Bytes())-1]))
	if _, err := truncated.Next(); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncation error = %v", err)
	}

	second.Sequence = 2
	var skipped bytes.Buffer
	_ = WritePage(&skipped, first)
	_ = WritePage(&skipped, second)
	if _, err := NewPacketReader(&skipped).Next(); !errors.Is(err, ErrSequence) {
		t.Fatalf("sequence error = %v", err)
	}

	second.Sequence = 1
	second.HeaderType = 0
	var missing bytes.Buffer
	_ = WritePage(&missing, first)
	_ = WritePage(&missing, second)
	if _, err := NewPacketReader(&missing).Next(); !errors.Is(err, ErrMissingContinue) {
		t.Fatalf("continuation error = %v", err)
	}
}

func TestPacketReaderRejectsUnfinishedPacketAtEOFAndEOS(t *testing.T) {
	page := Page{
		Version:         0,
		HeaderType:      HeaderBOS,
		GranulePosition: -1,
		Serial:          4,
		Segments:        []byte{255},
		Data:            bytes.Repeat([]byte{3}, 255),
	}
	var stream bytes.Buffer
	_ = WritePage(&stream, page)
	reader := NewPacketReader(bytes.NewReader(stream.Bytes()))
	for call := 1; call <= 2; call++ {
		if _, err := reader.Next(); !errors.Is(err, ErrTruncatedPacket) {
			t.Fatalf("EOF error on call %d = %v", call, err)
		}
	}

	page.HeaderType |= HeaderEOS
	stream.Reset()
	_ = WritePage(&stream, page)
	reader = NewPacketReader(bytes.NewReader(stream.Bytes()))
	for call := 1; call <= 2; call++ {
		if _, err := reader.Next(); !errors.Is(err, ErrTruncatedPacket) {
			t.Fatalf("EOS error on call %d = %v", call, err)
		}
	}
}

func TestPacketReaderRejectsPacketOverMaxPacketSize(t *testing.T) {
	var stream bytes.Buffer
	writer := NewPacketWriter(&stream, 8)
	if err := writer.WritePacket(make([]byte, MaxPacketSize+1), PacketWriteOptions{GranulePosition: 960, EOS: true}); err != nil {
		t.Fatal(err)
	}
	reader := NewPacketReader(bytes.NewReader(stream.Bytes()))
	if _, err := reader.Next(); !errors.Is(err, ErrPacketTooLarge) {
		t.Fatalf("error = %v, want ErrPacketTooLarge", err)
	}

	stream.Reset()
	writer = NewPacketWriter(&stream, 8)
	if err := writer.WritePacket(make([]byte, MaxPacketSize), PacketWriteOptions{GranulePosition: 960, EOS: true}); err != nil {
		t.Fatal(err)
	}
	reader = NewPacketReader(bytes.NewReader(stream.Bytes()))
	got, err := reader.Next()
	if err != nil || len(got.Data) != MaxPacketSize {
		t.Fatalf("MaxPacketSize packet: len %d, error %v", len(got.Data), err)
	}
}

func TestPacketWriterCloseAfterContinuedFlushDoesNotSetContinued(t *testing.T) {
	var stream bytes.Buffer
	w, err := NewWriter(&stream, 1, Head{Version: 1, Channels: 1}, Tags{Vendor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	smallPkt := append([]byte{0xf8}, make([]byte, 99)...) // 1 segment
	medPkt := append([]byte{0xf8}, make([]byte, 299)...)  // 2 segments (255 + 45)

	var granule int64
	for range MaxSegments - 1 {
		granule += 960
		if err := w.WritePacket(smallPkt, PacketWriteOptions{GranulePosition: granule}); err != nil {
			t.Fatal(err)
		}
	}
	// Spills across the 255-segment boundary onto a continued page and flushes it.
	granule += 960
	if err := w.WritePacket(medPkt, PacketWriteOptions{GranulePosition: granule, Flush: true}); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	raw := stream.Bytes()
	var last Page
	for len(raw) > 0 {
		page, n, err := ParsePage(raw)
		if err != nil {
			t.Fatal(err)
		}
		last = page
		raw = raw[n:]
	}
	if !last.EOS() || last.Continued() || len(last.Segments) != 0 || last.GranulePosition != granule {
		t.Fatalf("empty EOS page = flags 0x%02x segments %d granule %d", last.HeaderType, len(last.Segments), last.GranulePosition)
	}

	r, err := NewReader(bytes.NewReader(stream.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		_, err := r.NextPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("Reader rejected Writer output after %d packets: %v", count, err)
		}
		count++
	}
	if count != MaxSegments {
		t.Fatalf("read %d packets, want %d", count, MaxSegments)
	}
}
