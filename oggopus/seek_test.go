package oggopus

import (
	"bytes"
	"errors"
	"io"
	"testing"

	opus "github.com/darui3018823/opus"
)

const seekTestPacketDuration = 960

func makeSeekTestStream(t *testing.T, packets int, preSkip uint16, endTrim int) []byte {
	t.Helper()
	var stream bytes.Buffer
	w, err := NewWriter(&stream, 77, Head{Version: 1, Channels: 1, PreSkip: preSkip}, Tags{Vendor: "seek"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < packets; i++ {
		granule := int64((i + 1) * seekTestPacketDuration)
		options := PacketWriteOptions{GranulePosition: granule, Flush: true}
		if i == packets-1 {
			options.GranulePosition -= int64(endTrim)
			options.Flush = false
			options.EOS = true
		}
		if err := w.WritePacket([]byte{0xf8, byte(i + 1), 0xfe}, options); err != nil {
			t.Fatal(err)
		}
	}
	return stream.Bytes()
}

func TestReaderSeekStartAndInterior(t *testing.T) {
	const preSkip = 312
	data := makeSeekTestStream(t, 12, preSkip, 120)
	r, err := NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(0); err != nil {
		t.Fatal(err)
	}
	first, err := r.NextPacket()
	if err != nil {
		t.Fatal(err)
	}
	if first.Data[1] != 1 || first.DiscardStart != preSkip {
		t.Fatalf("seek start packet = id %d discard %d", first.Data[1], first.DiscardStart)
	}

	const target = int64(7000)
	if err := r.SeekPCM(target); err != nil {
		t.Fatal(err)
	}
	var playable Packet
	var prerollSamples int
	for {
		packet, err := r.NextPacket()
		if err != nil {
			t.Fatal(err)
		}
		if packet.DiscardStart < packet.Duration48k {
			playable = packet
			break
		}
		prerollSamples += packet.Duration48k
	}
	if playable.Data[1] != 8 {
		t.Fatalf("first target packet id = %d, want 8", playable.Data[1])
	}
	if playable.DiscardStart != 592 {
		t.Fatalf("target discard = %d, want 592", playable.DiscardStart)
	}
	if prerollSamples < seekPreRoll48k {
		t.Fatalf("pre-roll = %d samples, want at least %d", prerollSamples, seekPreRoll48k)
	}
}

func TestReaderSeekPageBoundaryAndEnd(t *testing.T) {
	const (
		preSkip = 120
		packets = 8
		endTrim = 240
	)
	data := makeSeekTestStream(t, packets, preSkip, endTrim)
	r, err := NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	boundary := int64(5*seekTestPacketDuration - preSkip)
	if err := r.SeekPCM(boundary); err != nil {
		t.Fatal(err)
	}
	for {
		packet, err := r.NextPacket()
		if err != nil {
			t.Fatal(err)
		}
		if packet.DiscardStart == 0 {
			if packet.Data[1] != 6 {
				t.Fatalf("packet after boundary id = %d, want 6", packet.Data[1])
			}
			break
		}
	}

	end := int64(packets*seekTestPacketDuration - endTrim - preSkip)
	if err := r.SeekPCM(end); err != nil {
		t.Fatal(err)
	}
	if !r.EOS() {
		t.Fatal("Seek(end) did not mark EOS")
	}
	if _, err := r.NextPacket(); !errors.Is(err, io.EOF) {
		t.Fatalf("NextPacket after Seek(end) = %v, want EOF", err)
	}
	if err := r.SeekPCM(0); err != nil {
		t.Fatalf("SeekPCM(0) after SeekPCM(end): %v", err)
	}
	first, err := r.NextPacket()
	if err != nil {
		t.Fatal(err)
	}
	if first.Data[1] != 1 || first.DiscardStart != preSkip {
		t.Fatalf("restart packet = id %d discard %d", first.Data[1], first.DiscardStart)
	}
}

func TestReaderSeekRangeErrorsPreserveState(t *testing.T) {
	data := makeSeekTestStream(t, 6, 0, 0)
	r, err := NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	first, err := r.NextPacket()
	if err != nil {
		t.Fatal(err)
	}
	if first.Data[1] != 1 {
		t.Fatal("unexpected first packet")
	}
	for _, sample := range []int64{-1, 6*seekTestPacketDuration + 1} {
		if err := r.SeekPCM(sample); !errors.Is(err, ErrSeekOutOfRange) {
			t.Fatalf("SeekPCM(%d) error = %v", sample, err)
		}
	}
	next, err := r.NextPacket()
	if err != nil {
		t.Fatal(err)
	}
	if next.Data[1] != 2 {
		t.Fatalf("packet after failed seek id = %d, want 2", next.Data[1])
	}
}

func TestReaderSeekRejectsNonSeekableSource(t *testing.T) {
	data := makeSeekTestStream(t, 2, 0, 0)
	r, err := NewReader(bytes.NewBuffer(data))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(0); !errors.Is(err, ErrNotSeekable) {
		t.Fatalf("SeekPCM error = %v, want ErrNotSeekable", err)
	}
}

func TestPacketReaderSeekResyncDropsOrphanContinuation(t *testing.T) {
	page := Page{
		Version:         StreamVersion,
		HeaderType:      HeaderContinued | HeaderEOS,
		GranulePosition: seekTestPacketDuration,
		Serial:          99,
		Sequence:        10,
		Segments:        []byte{3, 3},
		Data:            []byte{1, 2, 3, 0xf8, 0xff, 0xfe},
	}
	var stream bytes.Buffer
	if err := WritePage(&stream, page); err != nil {
		t.Fatal(err)
	}
	r := newPacketReaderAt(bytes.NewReader(stream.Bytes()), page.Serial, page.Sequence, true)
	packet, err := r.Next()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(packet.Data, []byte{0xf8, 0xff, 0xfe}) || !packet.EOS {
		t.Fatalf("resynchronized packet = %+v", packet)
	}
	if packet.FirstPacketOnPage || !packet.LastPacketOnPage {
		t.Fatalf("resynchronized packet page flags = first %v last %v", packet.FirstPacketOnPage, packet.LastPacketOnPage)
	}
}

func TestReaderAcceptsInitialContinuedAudioPage(t *testing.T) {
	const serial = 101
	head, err := (Head{Version: 1, Channels: 1}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	tags, err := (Tags{Vendor: "continued"}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var stream bytes.Buffer
	for _, page := range []Page{
		{Version: 0, HeaderType: HeaderBOS, GranulePosition: 0, Serial: serial, Sequence: 0, Segments: []byte{byte(len(head))}, Data: head},
		{Version: 0, GranulePosition: 0, Serial: serial, Sequence: 1, Segments: []byte{byte(len(tags))}, Data: tags},
		{
			Version:         0,
			HeaderType:      HeaderContinued | HeaderEOS,
			GranulePosition: seekTestPacketDuration,
			Serial:          serial,
			Sequence:        2,
			Segments:        []byte{3, 3},
			Data:            []byte{1, 2, 3, 0xf8, 0xff, 0xfe},
		},
	} {
		if err := WritePage(&stream, page); err != nil {
			t.Fatal(err)
		}
	}
	data := stream.Bytes()
	for _, seekFirst := range []bool{false, true} {
		r, err := NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if seekFirst {
			if err := r.SeekPCM(0); err != nil {
				t.Fatal(err)
			}
		}
		packet, err := r.NextPacket()
		if err != nil {
			t.Fatalf("seek=%v: %v", seekFirst, err)
		}
		if !bytes.Equal(packet.Data, []byte{0xf8, 0xff, 0xfe}) {
			t.Fatalf("seek=%v packet = %x", seekFirst, packet.Data)
		}
	}
}

func TestReaderSeekStartPreservesExpectedSequence(t *testing.T) {
	data := makeSeekTestStream(t, 2, 0, 0)
	reader := bytes.NewReader(data)
	var rebuilt bytes.Buffer
	pageIndex := 0
	for reader.Len() > 0 {
		page, err := ReadPage(reader)
		if err != nil {
			t.Fatal(err)
		}
		if pageIndex == 2 {
			page.Sequence += 7
		}
		if err := WritePage(&rebuilt, page); err != nil {
			t.Fatal(err)
		}
		pageIndex++
	}
	r, err := NewReader(bytes.NewReader(rebuilt.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NextPacket(); !errors.Is(err, ErrSequence) {
		t.Fatalf("NextPacket error = %v, want ErrSequence", err)
	}
}

func TestScanNextPageHonorsEndBoundary(t *testing.T) {
	first, err := (Page{
		Version:         StreamVersion,
		GranulePosition: 960,
		Serial:          1,
		Segments:        []byte{3},
		Data:            []byte{0xf8, 0xff, 0xfe},
	}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	second, err := (Page{
		Version:         StreamVersion,
		HeaderType:      HeaderBOS,
		GranulePosition: 0,
		Serial:          2,
		Segments:        []byte{3},
		Data:            []byte{1, 2, 3},
	}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	data := append(first, second...)
	from := int64(len(first) - 2)
	end := int64(len(first))
	if _, _, _, err := scanNextPage(bytes.NewReader(data), from, end); !errors.Is(err, io.EOF) {
		t.Fatalf("scanNextPage crossed end boundary: %v", err)
	}

	// A capture pattern inside the range is also rejected when its page body
	// extends beyond the current logical-stream boundary.
	if _, _, _, err := scanNextPage(bytes.NewReader(data), 0, int64(len(first)-1)); !errors.Is(err, io.EOF) {
		t.Fatalf("scanNextPage accepted page extending beyond end: %v", err)
	}
}

// oneByteReadSeeker returns at most one byte per Read, as some io.ReadSeeker
// implementations may.
type oneByteReadSeeker struct{ *bytes.Reader }

func (r oneByteReadSeeker) Read(p []byte) (int, error) {
	if len(p) > 1 {
		p = p[:1]
	}
	return r.Reader.Read(p)
}

func TestReaderSeekWithShortReads(t *testing.T) {
	data := makeSeekTestStream(t, 12, 312, 0)
	r, err := NewReader(oneByteReadSeeker{bytes.NewReader(data)})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(7000); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NextPacket(); err != nil {
		t.Fatal(err)
	}
}

type countingReadSeeker struct {
	io.ReadSeeker
	seeks int
	read  int64
}

func (c *countingReadSeeker) Seek(offset int64, whence int) (int64, error) {
	c.seeks++
	return c.ReadSeeker.Seek(offset, whence)
}

func (c *countingReadSeeker) Read(p []byte) (int, error) {
	n, err := c.ReadSeeker.Read(p)
	c.read += int64(n)
	return n, err
}

// TestReaderSeekBisectionConverges guards the bisection in SeekPCM: a probe
// whose first page lies at or past the upper bound must still shrink the
// interval. Before the fix a seek on this stream re-read the same probe until
// the iteration cap, issuing 198 seeks and reading 1.8 times the stream.
func TestReaderSeekBisectionConverges(t *testing.T) {
	data := benchSeekStream(t)
	src := &countingReadSeeker{ReadSeeker: bytes.NewReader(data)}
	r, err := NewReader(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []int64{0, 960 * 200, 960 * 4000, 960 * 6500, 960*128*64 - 312} {
		src.seeks, src.read = 0, 0
		if err := r.SeekPCM(target); err != nil {
			t.Fatalf("SeekPCM(%d): %v", target, err)
		}
		t.Logf("target %d: %d seeks, %d bytes read of %d", target, src.seeks, src.read, len(data))
		if src.seeks > 100 || src.read > int64(len(data)) {
			t.Errorf("SeekPCM(%d): %d seeks, read %d of %d bytes", target, src.seeks, src.read, len(data))
		}
	}
}

func TestReaderSeekPCMContinuedPageBeforeTrimmedEOS(t *testing.T) {
	var buf bytes.Buffer
	w, err := NewWriter(&buf, 1, Head{Version: 1, Channels: 1, PreSkip: 312}, Tags{Vendor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	pkt := []byte{0xf8, 0x01, 0x02}
	bigPkt, err := opus.PacketPad(pkt, 70000) // spans 2 pages; second page holds only the continued tail
	if err != nil {
		t.Fatal(err)
	}

	var granule int64
	for range 4 {
		granule += 960
		if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: granule, Flush: true}); err != nil {
			t.Fatal(err)
		}
	}
	granule += 960 // 4800
	if err := w.WritePacket(bigPkt, PacketWriteOptions{GranulePosition: granule, Flush: true}); err != nil {
		t.Fatal(err)
	}
	for range 9 {
		granule += 960
		if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: granule}); err != nil {
			t.Fatal(err)
		}
	}
	granule += 960 - 760 // EOS page with 760 samples end trim
	if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: granule, EOS: true}); err != nil {
		t.Fatal(err)
	}

	r, err := NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(9000); err != nil {
		t.Fatal(err)
	}
	var firstPlayableDiscard, lastDiscardEnd, playable int
	foundFirst := false
	for {
		p, err := r.NextPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !foundFirst && p.DiscardStart < p.Duration48k {
			firstPlayableDiscard = p.DiscardStart
			foundFirst = true
		}
		playable += p.Duration48k - p.DiscardStart - p.DiscardEnd
		lastDiscardEnd = p.DiscardEnd
	}
	wantPlayable := int(granule - 312 - 9000)
	if firstPlayableDiscard != 672 || lastDiscardEnd != 760 || playable != wantPlayable {
		t.Fatalf("after SeekPCM(9000): firstPlayableDiscard=%d (want 672), lastDiscardEnd=%d (want 760), playable=%d (want %d)",
			firstPlayableDiscard, lastDiscardEnd, playable, wantPlayable)
	}
}

func TestReaderSeekPCMValidatesEmptyEOSGranule(t *testing.T) {
	var buf bytes.Buffer
	headBytes, err := (Head{Version: 1, Channels: 1}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	tagsBytes, err := (Tags{Vendor: "test"}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	pw := NewPacketWriter(&buf, 1)
	if err := pw.WritePacket(headBytes, PacketWriteOptions{GranulePosition: 0, Flush: true}); err != nil {
		t.Fatal(err)
	}
	if err := pw.WritePacket(tagsBytes, PacketWriteOptions{GranulePosition: 0, Flush: true}); err != nil {
		t.Fatal(err)
	}
	if err := pw.WritePacket([]byte{0xf8, 0x01, 0x02}, PacketWriteOptions{GranulePosition: 960, Flush: true}); err != nil {
		t.Fatal(err)
	}
	if err := WritePage(&buf, Page{
		Version:         StreamVersion,
		HeaderType:      HeaderEOS,
		GranulePosition: 5000, // invalid: does not match previous audio page granule 960
		Serial:          1,
		Sequence:        3,
	}); err != nil {
		t.Fatal(err)
	}

	r, err := NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SeekPCM(0); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NextPacket(); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := r.NextPacket(); !errors.Is(err, ErrInvalidOpusStream) {
			t.Fatalf("attempt %d after SeekPCM(0): got %v, want ErrInvalidOpusStream", attempt, err)
		}
	}
}

func TestReaderSeekPCMNonzeroInitialGranule(t *testing.T) {
	t.Run("OffsetExceedsPreSkip", func(t *testing.T) {
		var buf bytes.Buffer
		w, err := NewWriter(&buf, 1, Head{Version: 1, Channels: 1, PreSkip: 312}, Tags{Vendor: "live"})
		if err != nil {
			t.Fatal(err)
		}
		pkt := []byte{0xf8, 0x01, 0x02}
		const packets = 10
		for i := range packets {
			opts := PacketWriteOptions{
				GranulePosition: int64(48000 + (i+1)*960),
				Flush:           i < packets-1,
				EOS:             i == packets-1,
			}
			if err := w.WritePacket(pkt, opts); err != nil {
				t.Fatal(err)
			}
		}

		r, err := NewReader(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		// RFC 7845 section 4.5: the initial offset does not consume pre-skip,
		// so the playable length is decoded samples minus the full pre-skip.
		totalPlayable := int64(packets*960) - 312
		if err := r.SeekPCM(totalPlayable + 1); !errors.Is(err, ErrSeekOutOfRange) {
			t.Fatalf("SeekPCM(%d) = %v, want ErrSeekOutOfRange", totalPlayable+1, err)
		}
		for _, target := range []int64{0, 1000, 8000} {
			if err := r.SeekPCM(target); err != nil {
				t.Fatalf("SeekPCM(%d): %v", target, err)
			}
			playable := int64(0)
			for {
				p, err := r.NextPacket()
				if errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					t.Fatalf("SeekPCM(%d) NextPacket: %v", target, err)
				}
				playable += int64(p.Duration48k - p.DiscardStart - p.DiscardEnd)
			}
			want := totalPlayable - target
			if playable != want {
				t.Fatalf("SeekPCM(%d): got %d playable samples, want %d", target, playable, want)
			}
		}
		if err := r.SeekPCM(totalPlayable); err != nil {
			t.Fatalf("SeekPCM(end): %v", err)
		}
		if _, err := r.NextPacket(); !errors.Is(err, io.EOF) {
			t.Fatalf("after SeekPCM(end): got %v, want EOF", err)
		}
	})

	t.Run("OffsetPreservesFullPreSkip", func(t *testing.T) {
		var buf bytes.Buffer
		w, err := NewWriter(&buf, 2, Head{Version: 1, Channels: 1, PreSkip: 1200}, Tags{Vendor: "live"})
		if err != nil {
			t.Fatal(err)
		}
		pkt := []byte{0xf8, 0x01, 0x02}
		// Initial offset = 600; two 960-sample packets end at granule 2520.
		// The full 1200-sample pre-skip is discarded, leaving 720 playable.
		if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: 1560}); err != nil {
			t.Fatal(err)
		}
		if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: 2520, EOS: true}); err != nil {
			t.Fatal(err)
		}
		r, err := NewReader(bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.SeekPCM(721); !errors.Is(err, ErrSeekOutOfRange) {
			t.Fatalf("SeekPCM(721) = %v, want ErrSeekOutOfRange", err)
		}
		if err := r.SeekPCM(100); err != nil {
			t.Fatal(err)
		}
		var playable int
		var discards []int
		for {
			p, err := r.NextPacket()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			discards = append(discards, p.DiscardStart)
			playable += p.Duration48k - p.DiscardStart - p.DiscardEnd
		}
		if playable != 620 {
			t.Fatalf("SeekPCM(100): playable=%d, want 620", playable)
		}
		if len(discards) != 2 || discards[0] != 960 || discards[1] != 340 {
			t.Fatalf("SeekPCM(100): discards=%v, want [960 340]", discards)
		}
	})

	t.Run("PreSkipLongerThanDecodedOnEOSPage", func(t *testing.T) {
		var buf bytes.Buffer
		w, err := NewWriter(&buf, 3, Head{Version: 1, Channels: 1, PreSkip: 1200}, Tags{Vendor: "live"})
		if err != nil {
			t.Fatal(err)
		}
		pkt := []byte{0xf8, 0x01, 0x02}
		if err := w.WritePacket(pkt, PacketWriteOptions{GranulePosition: 1560, EOS: true}); err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), buf.Bytes()...)
		r, err := NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		p, err := r.NextPacket()
		if err != nil {
			t.Fatal(err)
		}
		if p.DiscardStart != p.Duration48k || p.DiscardEnd != 0 {
			t.Fatalf("packet timing = duration %d start %d end %d", p.Duration48k, p.DiscardStart, p.DiscardEnd)
		}
		if _, err := r.NextPacket(); !errors.Is(err, io.EOF) {
			t.Fatalf("after only packet: %v, want EOF", err)
		}

		r, err = NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if err := r.SeekPCM(0); err != nil {
			t.Fatalf("SeekPCM(0) with zero playable samples: %v", err)
		}
		if _, err := r.NextPacket(); !errors.Is(err, io.EOF) {
			t.Fatalf("NextPacket after SeekPCM(0): %v, want EOF", err)
		}
	})
}
