package oggopus

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type zeroProgressWriter struct{}

func (zeroProgressWriter) Write(p []byte) (int, error) { return 0, nil }

func TestPageValidationAndReadPageCRCAndShortWrite(t *testing.T) {
	// Reserved header flag bit 0x08 must be rejected.
	p := Page{
		Version:    StreamVersion,
		HeaderType: HeaderType(0x08),
		Segments:   []byte{1},
		Data:       []byte{0x42},
	}
	if err := p.Validate(); !errors.Is(err, ErrInvalidHeaderType) {
		t.Fatalf("Validate with reserved flag 0x08 = %v, want ErrInvalidHeaderType", err)
	}

	// Trailing extra data beyond lacing sum must be rejected.
	pExtra := Page{
		Version:  StreamVersion,
		Segments: []byte{2},
		Data:     []byte{1, 2, 3},
	}
	if err := pExtra.Validate(); !errors.Is(err, ErrInvalidPage) {
		t.Fatalf("Validate with extra Data bytes = %v, want ErrInvalidPage", err)
	}

	// ReadPage must reject a corrupted body byte via CRC check.
	good := Page{
		Version:         StreamVersion,
		HeaderType:      HeaderBOS,
		GranulePosition: 0,
		Serial:          77,
		Sequence:        0,
		Segments:        []byte{4},
		Data:            []byte{0x10, 0x20, 0x30, 0x40},
	}
	raw, err := good.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	corrupt := append([]byte(nil), raw...)
	corrupt[len(corrupt)-1] ^= 0x01
	if _, err := ReadPage(bytes.NewReader(corrupt)); !errors.Is(err, ErrChecksum) {
		t.Fatalf("ReadPage on body-corrupted page = %v, want ErrChecksum", err)
	}

	// WritePage must fail with io.ErrShortWrite if underlying writer makes no progress.
	if err := WritePage(zeroProgressWriter{}, good); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("WritePage on zero-progress writer = %v, want io.ErrShortWrite", err)
	}
}

func TestMetadataValidationBoundaries(t *testing.T) {
	// Version 16 must be rejected (RFC 7845 allows 1..15).
	hVer16 := Head{Version: 16, Channels: 2, MappingFamily: 0}
	if err := hVer16.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("Head version 16: got %v, want ErrInvalidOpusHead", err)
	}

	// Mapping family 0 with DemixingMatrix must be rejected.
	hFam0Demix := Head{Version: 1, Channels: 2, MappingFamily: 0, DemixingMatrix: []byte{0, 0}}
	if err := hFam0Demix.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("Head family 0 with DemixingMatrix: got %v, want ErrInvalidOpusHead", err)
	}

	// ChannelMapping index == decodedChannels (off-by-one) must be rejected.
	hChanIdx := Head{
		Version:        1,
		Channels:       2,
		MappingFamily:  1,
		StreamCount:    1,
		CoupledCount:   1, // decodedChannels = 2, valid indices are 0, 1, 255
		ChannelMapping: []uint8{0, 2},
	}
	if err := hChanIdx.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("Head channel index == decodedChannels: got %v, want ErrInvalidOpusHead", err)
	}

	// Mapping family 1 with 8 channels (7.1 Vorbis) must be accepted, and 9 rejected.
	hFam1Eight := Head{
		Version:        1,
		Channels:       8,
		MappingFamily:  1,
		StreamCount:    5,
		CoupledCount:   3,
		ChannelMapping: []uint8{0, 6, 1, 2, 3, 4, 5, 7},
	}
	if err := hFam1Eight.Validate(); err != nil {
		t.Fatalf("Head family 1 with 8 channels (7.1): unexpected error %v", err)
	}
	hFam1Nine := Head{
		Version:        1,
		Channels:       9,
		MappingFamily:  1,
		StreamCount:    9,
		CoupledCount:   0,
		ChannelMapping: []uint8{0, 1, 2, 3, 4, 5, 6, 7, 8},
	}
	if err := hFam1Nine.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("Head family 1 with 9 channels: got %v, want ErrInvalidOpusHead", err)
	}

	// ParseHead must accept versions 2..15 with trailing unknown bytes (RFC 7845).
	hV2 := Head{Version: 2, Channels: 1, PreSkip: 312, InputSampleRate: 48000, MappingFamily: 0}
	v2Raw, err := hV2.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary v2: %v", err)
	}
	v2WithTrailing := append(append([]byte(nil), v2Raw...), 0xAA, 0xBB, 0xCC)
	parsed, err := ParseHead(v2WithTrailing)
	if err != nil {
		t.Fatalf("ParseHead v2 with trailing fields failed: %v", err)
	}
	if parsed.Version != 2 || parsed.Channels != 1 || parsed.PreSkip != 312 {
		t.Fatalf("ParseHead v2 mismatch: %+v", parsed)
	}

	// Tags with invalid UTF-8 in a comment must be rejected.
	badTags := Tags{Vendor: "valid", Comments: []string{"OK=1", "BAD=\xff\xfe"}}
	if err := badTags.Validate(); !errors.Is(err, ErrInvalidOpusTags) {
		t.Fatalf("Tags invalid UTF-8 comment: got %v, want ErrInvalidOpusTags", err)
	}
}

func TestStreamHeaderAndSinglePageEOSValidation(t *testing.T) {
	head := Head{Version: 1, Channels: 1, PreSkip: 312, InputSampleRate: 48000, MappingFamily: 0}
	headBytes, err := head.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary head: %v", err)
	}
	tagsBytes, err := (Tags{Vendor: "test"}).MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary tags: %v", err)
	}

	// 1. OpusTags with non-zero granule position must be rejected.
	var badTagsBuf bytes.Buffer
	pw := NewPacketWriter(&badTagsBuf, 100)
	if err := pw.WritePacket(headBytes, PacketWriteOptions{GranulePosition: 0, Flush: true}); err != nil {
		t.Fatalf("write head: %v", err)
	}
	if err := pw.WritePacket(tagsBytes, PacketWriteOptions{GranulePosition: 960, Flush: true}); err != nil {
		t.Fatalf("write tags: %v", err)
	}
	if _, err := NewReader(bytes.NewReader(badTagsBuf.Bytes())); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NewReader with nonzero OpusTags granule = %v, want ErrInvalidOpusStream", err)
	}

	// 2. Single-page EOS audio stream whose pageDuration < granule < PreSkip must be rejected.
	// (When granule <= pageDuration, trim != 0 also catches it; when pageDuration < granule < PreSkip,
	// only the explicit granule < PreSkip check rejects the invalid stream.)
	headLargeSkip := Head{Version: 1, Channels: 1, PreSkip: 1200, InputSampleRate: 48000, MappingFamily: 0}
	var badEOSBuf bytes.Buffer
	w, err := NewWriter(&badEOSBuf, 101, headLargeSkip, Tags{Vendor: "test"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	// Minimal valid 20 ms (960 samples) mono CELT FB packet (config 31 = 0xF8).
	pkt20ms := []byte{0xF8, 0x00}
	if err := w.WritePacket(pkt20ms, PacketWriteOptions{GranulePosition: 1000, EOS: true}); err != nil {
		t.Fatalf("WritePacket: %v", err)
	}
	r, err := NewReader(bytes.NewReader(badEOSBuf.Bytes()))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	if _, err := r.NextPacket(); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NextPacket with single-page EOS granule < PreSkip = %v, want ErrInvalidOpusStream", err)
	}
}

func TestSeekPreRollBisectBoundaryAndScannerOverlap(t *testing.T) {
	// Build a multi-page stream (> 32 KiB) where each page has one 20 ms packet (960 samples).
	head := Head{Version: 1, Channels: 1, PreSkip: 312, InputSampleRate: 48000, MappingFamily: 0}
	var buf bytes.Buffer
	w, err := NewWriter(&buf, 200, head, Tags{Vendor: "seek-test"})
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	// 20 ms mono CELT FB packet (TOC 0xF8 = config 31) padded to 500 bytes so 90 pages > 45 KiB.
	pkt := make([]byte, 500)
	pkt[0] = 0xF8
	const numPages = 90
	for i := 1; i <= numPages; i++ {
		opts := PacketWriteOptions{
			GranulePosition: int64(i * 960),
			Flush:           true,
			EOS:             i == numPages,
		}
		if err := w.WritePacket(pkt, opts); err != nil {
			t.Fatalf("WritePacket %d: %v", i, err)
		}
	}
	streamBytes := buf.Bytes()

	// 1. SeekPCM must deliver at least seekPreRoll48k (3840 samples = 80 ms) of
	// pre-roll discarded samples when seeking well past the start of the stream.
	r, err := NewReader(bytes.NewReader(streamBytes))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	// Target sample 40000 (well past pre-skip + 80 ms pre-roll).
	if err := r.SeekPCM(40000); err != nil {
		t.Fatalf("SeekPCM(40000): %v", err)
	}
	discarded := 0
	for {
		p, err := r.NextPacket()
		if err != nil {
			t.Fatalf("NextPacket after SeekPCM: %v", err)
		}
		discarded += p.DiscardStart
		if p.DiscardStart < p.Duration48k {
			break
		}
	}
	const rfc7845PreRoll48k = 3840 // 80 ms at 48 kHz (RFC 7845 §4.6)
	if discarded < rfc7845PreRoll48k {
		t.Fatalf("SeekPCM pre-roll discarded only %d samples, want >= %d (80 ms RFC 7845 pre-roll)", discarded, rfc7845PreRoll48k)
	}

	// 2. bisectPageAtOrBefore must find page 1 (granule 1920) when target equals its exact granule.
	page, _, found, err := bisectPageAtOrBefore(bytes.NewReader(streamBytes), r.audioOffset, r.linkEndOffset, 200, 1920)
	if err != nil {
		t.Fatalf("bisectPageAtOrBefore: %v", err)
	}
	if !found || page.GranulePosition != 1920 {
		t.Fatalf("bisectPageAtOrBefore(target=1920): found=%v granule=%d, want true/1920", found, page.GranulePosition)
	}

	// 3. pageScanner.next must find an "OggS" page whose capture pattern straddles
	// the 32 KiB read chunk boundary (offset 32766..32769).
	targetPage := Page{
		Version:         StreamVersion,
		HeaderType:      HeaderEOS,
		GranulePosition: 960,
		Serial:          300,
		Sequence:        1,
		Segments:        []byte{2},
		Data:            []byte{0x80, 0x00},
	}
	pageBytes, err := targetPage.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary targetPage: %v", err)
	}
	const chunkSize = 32 * 1024
	const straddlePos = chunkSize - 2 // "Og" at end of chunk 0, "gS" at start of chunk 1
	padded := make([]byte, straddlePos+len(pageBytes))
	copy(padded[straddlePos:], pageBytes)
	gotPage, gotOff, _, err := scanNextPage(bytes.NewReader(padded), 0, int64(len(padded)))
	if err != nil {
		t.Fatalf("scanNextPage across 32 KiB chunk boundary failed: %v", err)
	}
	if gotOff != straddlePos || gotPage.Serial != 300 {
		t.Fatalf("scanNextPage got offset=%d serial=%d, want %d/300", gotOff, gotPage.Serial, straddlePos)
	}

	// 4. findLogicalStreamEnd must reject an EOS page with GranulePosition == -1.
	negEOS := Page{
		Version:         StreamVersion,
		HeaderType:      HeaderEOS,
		GranulePosition: -1,
		Serial:          400,
		Sequence:        2,
		Segments:        []byte{2},
		Data:            []byte{0x80, 0x00},
	}
	negEOSBytes, err := negEOS.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary negEOS: %v", err)
	}
	if _, _, err := findLogicalStreamEnd(bytes.NewReader(negEOSBytes), 0, int64(len(negEOSBytes)), 400); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("findLogicalStreamEnd with EOS granule -1 = %v, want ErrInvalidOpusStream", err)
	}

	// 5. bisectPageAtOrBefore linear tail scan must accept a page whose granule equals target
	// after skipping intermediate continued pages (granule -1).
	var tailBuf bytes.Buffer
	tpw := NewPacketWriter(&tailBuf, 500)
	if err := tpw.WritePacket(pkt, PacketWriteOptions{GranulePosition: 960, Flush: true}); err != nil {
		t.Fatalf("tail write pkt0: %v", err)
	}
	if err := tpw.WritePacket(pkt, PacketWriteOptions{GranulePosition: 1920, Flush: true}); err != nil {
		t.Fatalf("tail write pkt1: %v", err)
	}
	// Packet spanning four pages (three intermediate granule=-1 pages, then
	// completion at granule 2880) forces bisection to stop at page 1 (1920) so
	// the linear tail scan must match the exact target granule 2880.
	bigPkt := make([]byte, 3*MaxPageData+100)
	bigPkt[0] = 0xF8
	if err := tpw.WritePacket(bigPkt, PacketWriteOptions{GranulePosition: 2880, Flush: true}); err != nil {
		t.Fatalf("tail write bigPkt: %v", err)
	}
	if err := tpw.WritePacket(pkt, PacketWriteOptions{GranulePosition: 3840, EOS: true}); err != nil {
		t.Fatalf("tail write pkt2: %v", err)
	}
	tailBytes := tailBuf.Bytes()
	tailPage, _, tailFound, err := bisectPageAtOrBefore(bytes.NewReader(tailBytes), 0, int64(len(tailBytes)), 500, 2880)
	if err != nil {
		t.Fatalf("bisectPageAtOrBefore tail scan: %v", err)
	}
	if !tailFound || tailPage.GranulePosition != 2880 {
		t.Fatalf("bisectPageAtOrBefore tail scan target=2880: found=%v granule=%d, want true/2880", tailFound, tailPage.GranulePosition)
	}
}

func TestPacketWriterMidPacketGranuleAndEmptyClose(t *testing.T) {
	// Closing before any packet is written must fail with ErrInvalidGranule.
	var emptyBuf bytes.Buffer
	emptyPW := NewPacketWriter(&emptyBuf, 600)
	if err := emptyPW.Close(); !errors.Is(err, ErrInvalidGranule) {
		t.Fatalf("Close before any WritePacket = %v, want ErrInvalidGranule", err)
	}

	// RFC 3533 §6: a page ending mid-packet with no completed packet on it must
	// carry GranulePosition == -1, not the previous page's lastGranule.
	var buf bytes.Buffer
	pw := NewPacketWriter(&buf, 601)
	if err := pw.WritePacket([]byte{0x01, 0x02}, PacketWriteOptions{GranulePosition: 960, Flush: true}); err != nil {
		t.Fatalf("write small packet: %v", err)
	}
	big := make([]byte, MaxPageData+10)
	if err := pw.WritePacket(big, PacketWriteOptions{GranulePosition: 1920, EOS: true}); err != nil {
		t.Fatalf("write big packet: %v", err)
	}
	br := bytes.NewReader(buf.Bytes())
	p0, err := ReadPage(br)
	if err != nil {
		t.Fatalf("ReadPage 0: %v", err)
	}
	p1, err := ReadPage(br)
	if err != nil {
		t.Fatalf("ReadPage 1: %v", err)
	}
	p2, err := ReadPage(br)
	if err != nil {
		t.Fatalf("ReadPage 2: %v", err)
	}
	if p0.GranulePosition != 960 || p1.GranulePosition != -1 || p2.GranulePosition != 1920 {
		t.Fatalf("page granules = (%d, %d, %d), want (960, -1, 1920)",
			p0.GranulePosition, p1.GranulePosition, p2.GranulePosition)
	}
}

func TestStreamHeaderPlacementAndMultiPageEOSGranuleBounds(t *testing.T) {
	head := Head{Version: 1, Channels: 1, PreSkip: 312, InputSampleRate: 48000, MappingFamily: 0}
	headBytes, err := head.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary head: %v", err)
	}
	tagsBytes, err := (Tags{Vendor: "test"}).MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary tags: %v", err)
	}
	pkt20ms := []byte{0xF8, 0x00}

	mustWritePages := func(pages ...Page) []byte {
		var b bytes.Buffer
		for _, p := range pages {
			if err := WritePage(&b, p); err != nil {
				t.Fatalf("WritePage: %v", err)
			}
		}
		return b.Bytes()
	}

	// 1. OpusHead with PageSequence != 0 must be rejected.
	raw := mustWritePages(
		Page{Version: StreamVersion, HeaderType: HeaderBOS, GranulePosition: 0, Serial: 700, Sequence: 1, Segments: []byte{byte(len(headBytes))}, Data: headBytes},
		Page{Version: StreamVersion, GranulePosition: 0, Serial: 700, Sequence: 2, Segments: []byte{byte(len(tagsBytes))}, Data: tagsBytes},
	)
	if _, err := NewReader(bytes.NewReader(raw)); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NewReader with OpusHead seq=1 = %v, want ErrInvalidOpusStream", err)
	}

	// 2. OpusHead sharing page 0 with OpusTags must be rejected.
	var sharedHeadBuf bytes.Buffer
	pw := NewPacketWriter(&sharedHeadBuf, 701)
	if err := pw.WritePacket(headBytes, PacketWriteOptions{GranulePosition: 0, Flush: false}); err != nil {
		t.Fatalf("write head: %v", err)
	}
	if err := pw.WritePacket(tagsBytes, PacketWriteOptions{GranulePosition: 0, Flush: true}); err != nil {
		t.Fatalf("write tags: %v", err)
	}
	if _, err := NewReader(bytes.NewReader(sharedHeadBuf.Bytes())); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NewReader with OpusHead sharing page 0 = %v, want ErrInvalidOpusStream", err)
	}

	// 3. OpusTags with BOS flag set must be rejected.
	raw = mustWritePages(
		Page{Version: StreamVersion, HeaderType: HeaderBOS, GranulePosition: 0, Serial: 702, Sequence: 0, Segments: []byte{byte(len(headBytes))}, Data: headBytes},
		Page{Version: StreamVersion, HeaderType: HeaderBOS, GranulePosition: 0, Serial: 702, Sequence: 1, Segments: []byte{byte(len(tagsBytes))}, Data: tagsBytes},
	)
	if _, err := NewReader(bytes.NewReader(raw)); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NewReader with OpusTags BOS flag = %v, want ErrInvalidOpusStream", err)
	}

	// 4. OpusTags sharing its page with an audio packet must be rejected.
	var sharedTagsBuf bytes.Buffer
	pw = NewPacketWriter(&sharedTagsBuf, 703)
	if err := pw.WritePacket(headBytes, PacketWriteOptions{GranulePosition: 0, Flush: true}); err != nil {
		t.Fatalf("write head: %v", err)
	}
	if err := pw.WritePacket(tagsBytes, PacketWriteOptions{GranulePosition: 0, Flush: false}); err != nil {
		t.Fatalf("write tags: %v", err)
	}
	if err := pw.WritePacket(pkt20ms, PacketWriteOptions{GranulePosition: 960, EOS: true}); err != nil {
		t.Fatalf("write audio: %v", err)
	}
	if _, err := NewReader(bytes.NewReader(sharedTagsBuf.Bytes())); !errors.Is(err, ErrInvalidOpusStream) {
		t.Fatalf("NewReader with OpusTags sharing page with audio = %v, want ErrInvalidOpusStream", err)
	}

	// 5. Multi-page EOS granule < previousPageGranule and > naturalEnd must both be rejected.
	for _, tc := range []struct {
		name       string
		eosGranule int64
	}{
		{"below_prev", 500},
		{"above_natural_end", 2500},
	} {
		var sbuf bytes.Buffer
		w, err := NewWriter(&sbuf, 704, head, Tags{Vendor: "test"})
		if err != nil {
			t.Fatalf("NewWriter %s: %v", tc.name, err)
		}
		if err := w.WritePacket(pkt20ms, PacketWriteOptions{GranulePosition: 960, Flush: true}); err != nil {
			t.Fatalf("WritePacket 1 %s: %v", tc.name, err)
		}
		if err := w.WritePacket(pkt20ms, PacketWriteOptions{GranulePosition: tc.eosGranule, EOS: true}); err != nil {
			t.Fatalf("WritePacket 2 %s: %v", tc.name, err)
		}
		r, err := NewReader(bytes.NewReader(sbuf.Bytes()))
		if err != nil {
			t.Fatalf("NewReader %s: %v", tc.name, err)
		}
		if _, err := r.NextPacket(); err != nil {
			t.Fatalf("NextPacket 1 %s: %v", tc.name, err)
		}
		if _, err := r.NextPacket(); !errors.Is(err, ErrInvalidOpusStream) {
			t.Fatalf("NextPacket 2 %s (granule=%d) = %v, want ErrInvalidOpusStream", tc.name, tc.eosGranule, err)
		}
	}
}
