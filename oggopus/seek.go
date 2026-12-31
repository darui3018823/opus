package oggopus

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

const seekPreRoll48k = 3840

// SeekPCM positions the reader for a playable sample in the current logical
// stream, measured per channel at 48 kHz after pre-skip. The valid range is
// zero through the link's playable length, inclusive. It performs the RFC 7845
// 80 ms decoder pre-roll: NextPacket may return earlier packets first and marks
// all samples before the target in DiscardStart.
//
// SeekPCM returns ErrNotSeekable unless the source passed to NewReader
// implements io.ReadSeeker, and ErrSeekOutOfRange for an invalid sample. A
// target at the playable length positions the reader at the link boundary, so
// the next call may advance to a chained stream. Seeking mutates reader and
// source state and must not run concurrently with other Reader operations.
func (r *Reader) SeekPCM(sample int64) (err error) {
	if r.seeker == nil {
		return ErrNotSeekable
	}
	currentOffset, err := r.seeker.Seek(0, io.SeekCurrent)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNotSeekable, err)
	}
	restore := true
	defer func() {
		if restore {
			_, _ = r.seeker.Seek(currentOffset, io.SeekStart)
		}
	}()

	end, err := r.seeker.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("%w: determine stream size: %v", ErrNotSeekable, err)
	}
	if !r.haveLinkEnd {
		r.linkFinalGranule, r.linkEndOffset, err = findLogicalStreamEnd(r.seeker, r.audioOffset, end, r.Serial())
		if err != nil {
			return err
		}
		r.haveLinkEnd = true
	}
	if !r.haveLinkStart {
		r.linkStartGranule, err = r.findLogicalStreamStart()
		if err != nil {
			return err
		}
		r.haveLinkStart = true
	}
	playable := r.linkFinalGranule - r.linkStartGranule
	if playable < 0 {
		playable = 0
	}
	if sample < 0 || sample > playable {
		return fmt.Errorf("%w: sample %d outside [0,%d]", ErrSeekOutOfRange, sample, playable)
	}
	if sample == playable {
		if _, err := r.seeker.Seek(r.linkEndOffset, io.SeekStart); err != nil {
			return err
		}
		r.packets = NewPacketReader(r.seeker)
		r.pending = nil
		r.preSkipRemaining = 0
		r.haveAudioGranule = false
		r.seekDiscardActive = false
		r.atEnd = true
		r.physicalEOF = false
		r.terminalErr = nil
		restore = false
		return nil
	}

	targetGranule := sample + r.linkStartGranule
	searchGranule := targetGranule - seekPreRoll48k
	startOffset := r.audioOffset
	startSequence := uint32(0)
	allowOrphan := false
	if searchGranule > r.linkStartGranule {
		page, offset, found, err := bisectPageAtOrBefore(r.seeker, r.audioOffset, r.linkEndOffset, r.Serial(), searchGranule)
		if err != nil {
			return err
		}
		if found {
			startOffset = offset
			startSequence = page.Sequence
			allowOrphan = page.Continued()
		}
	}
	if _, err := r.seeker.Seek(startOffset, io.SeekStart); err != nil {
		return err
	}
	if startOffset == r.audioOffset {
		r.packets = newPacketReaderAt(r.seeker, r.Serial(), r.audioSequence, true)
		r.preSkipRemaining = int(r.Head.PreSkip)
	} else {
		r.packets = newPacketReaderAt(r.seeker, r.Serial(), startSequence, allowOrphan)
		r.preSkipRemaining = 0
	}
	r.pending = nil
	r.previousPageGranule = 0
	r.haveAudioGranule = false
	r.seekDiscardActive = true
	r.seekTargetGranule = targetGranule
	r.atEnd = false
	r.physicalEOF = false
	r.terminalErr = nil
	restore = false
	return nil
}

// findLogicalStreamStart determines the granule position of playable sample 0
// for the current link, accounting for any non-zero initial granule offset
// (RFC 7845 section 4.5) as well as PreSkip. The initial offset shifts the
// timestamp without consuming any pre-skip samples.
func (r *Reader) findLogicalStreamStart() (int64, error) {
	if _, err := r.seeker.Seek(r.audioOffset, io.SeekStart); err != nil {
		return 0, err
	}
	packets := NewPacketReader(r.seeker)
	packets.allowOrphan = true
	var pageDuration int64
	var last Packet
	havePacket := false
	for {
		packet, err := packets.Next()
		if err != nil {
			if errors.Is(err, io.EOF) && packets.haveEOS {
				if packets.haveSerial && packets.serial != r.Serial() {
					return 0, fmt.Errorf("%w: got %d, want %d", ErrSerial, packets.serial, r.Serial())
				}
				if packets.haveSkippedGranule {
					return packets.skippedGranule + int64(r.Head.PreSkip), nil
				}
				return int64(r.Head.PreSkip), nil
			}
			return 0, err
		}
		if packet.Serial != r.Serial() {
			return 0, fmt.Errorf("%w: got %d, want %d", ErrSerial, packet.Serial, r.Serial())
		}
		if len(packet.Data) == 0 {
			return 0, fmt.Errorf("%w: zero-length audio packet", ErrInvalidOpusStream)
		}
		duration, err := r.packetDuration(packet.Data)
		if err != nil {
			return 0, fmt.Errorf("%w: packet duration: %v", ErrInvalidOpusStream, err)
		}
		pageDuration += int64(duration)
		last = packet
		havePacket = true
		if packet.LastPacketOnPage {
			break
		}
	}
	if !havePacket {
		return int64(r.Head.PreSkip), nil
	}
	if packets.haveSkippedGranule {
		return packets.skippedGranule + int64(r.Head.PreSkip), nil
	}
	if last.GranulePosition < 0 {
		return 0, fmt.Errorf("%w: completed audio page has no granule position", ErrInvalidOpusStream)
	}
	firstPageStart := int64(0)
	if last.GranulePosition >= pageDuration {
		firstPageStart = last.GranulePosition - pageDuration
	}
	return firstPageStart + int64(r.Head.PreSkip), nil
}

func findLogicalStreamEnd(rs io.ReadSeeker, start, end int64, serial uint32) (int64, int64, error) {
	var scan pageScanner
	low, high := start, end
	bestOffset := int64(-1)
	for range 64 {
		if high-low <= 1 {
			break
		}
		mid := low + (high-low)/2
		page, offset, next, err := scan.next(rs, mid, end)
		if errors.Is(err, io.EOF) {
			high = mid
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		if page.Serial == serial {
			bestOffset = offset
			low = max(next, mid+1)
		} else {
			// No page starts in [mid, offset), so the last page of this
			// link starts before mid. offset itself may lie beyond high.
			high = mid
		}
	}
	from := start
	if bestOffset >= 0 {
		from = bestOffset
	}
	for from < end {
		page, offset, next, err := scan.next(rs, from, end)
		if err != nil {
			return 0, 0, err
		}
		if page.Serial != serial {
			break
		}
		if page.EOS() {
			if page.GranulePosition < 0 {
				return 0, 0, fmt.Errorf("%w: EOS page has no granule position", ErrInvalidOpusStream)
			}
			return page.GranulePosition, next, nil
		}
		from = max(next, offset+1)
	}
	return 0, 0, fmt.Errorf("%w: logical stream has no EOS page", ErrInvalidOpusStream)
}

func bisectPageAtOrBefore(rs io.ReadSeeker, start, end int64, serial uint32, target int64) (Page, int64, bool, error) {
	var scan pageScanner
	low, high := start, end
	var best Page
	bestOffset := int64(-1)
	bestNext := start
	for range 64 {
		if high-low <= 1 {
			break
		}
		mid := low + (high-low)/2
		page, offset, next, err := scan.next(rs, mid, end)
		if errors.Is(err, io.EOF) {
			high = mid
			continue
		}
		if err != nil {
			return Page{}, 0, false, err
		}
		if page.Serial != serial {
			return Page{}, 0, false, fmt.Errorf("%w: got %d, want %d", ErrSerial, page.Serial, serial)
		}
		if page.GranulePosition >= 0 && page.GranulePosition <= target {
			best, bestOffset, bestNext = page, offset, next
			low = max(next, mid+1)
		} else {
			// No page starts in [mid, offset), so the answer starts before
			// mid. Using offset could stall or even widen the interval.
			high = mid
		}
	}
	if bestOffset < 0 {
		return Page{}, 0, false, nil
	}
	for from := bestNext; from < end; {
		page, offset, next, err := scan.next(rs, from, end)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Page{}, 0, false, err
		}
		if page.Serial != serial {
			return Page{}, 0, false, fmt.Errorf("%w: got %d, want %d", ErrSerial, page.Serial, serial)
		}
		if page.GranulePosition < 0 || page.GranulePosition <= target {
			if page.GranulePosition >= 0 {
				best, bestOffset = page, offset
			}
			from = max(next, offset+1)
			continue
		}
		break
	}
	return best, bestOffset, true, nil
}

func scanNextPage(rs io.ReadSeeker, from, end int64) (Page, int64, int64, error) {
	var scan pageScanner
	return scan.next(rs, from, end)
}

// pageScanner keeps the capture-pattern search buffer across the probes of one
// seek, so a bisection does not allocate a fresh chunk per probe.
type pageScanner struct {
	buffer []byte
}

func (s *pageScanner) next(rs io.ReadSeeker, from, end int64) (Page, int64, int64, error) {
	const chunkSize = 32 * 1024
	if s.buffer == nil {
		s.buffer = make([]byte, chunkSize)
	}
	buffer := s.buffer
	for from < end {
		if _, err := rs.Seek(from, io.SeekStart); err != nil {
			return Page{}, 0, 0, err
		}
		readSize := min(int64(len(buffer)), end-from)
		// Fill the chunk so a short Read cannot split the capture pattern
		// across a smaller overlap than len(CapturePattern)-1.
		n, err := io.ReadFull(rs, buffer[:readSize])
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return Page{}, 0, 0, err
		}
		if n == 0 {
			return Page{}, 0, 0, io.EOF
		}
		search := buffer[:n]
		for {
			index := bytes.Index(search, []byte(CapturePattern))
			if index < 0 {
				break
			}
			candidate := from + int64(n-len(search)+index)
			if _, err := rs.Seek(candidate, io.SeekStart); err != nil {
				return Page{}, 0, 0, err
			}
			page, err := ReadPage(rs)
			if err == nil {
				next, err := rs.Seek(0, io.SeekCurrent)
				if err != nil {
					return Page{}, 0, 0, err
				}
				if next <= end {
					return page, candidate, next, nil
				}
			}
			search = search[index+1:]
		}
		advance := int64(n)
		if n >= len(CapturePattern)-1 {
			advance -= int64(len(CapturePattern) - 1)
		}
		from += max(advance, 1)
	}
	return Page{}, 0, 0, io.EOF
}
