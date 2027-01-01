package oggopus

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"
)

func TestOpusHeadRoundTripMetadata(t *testing.T) {
	head := Head{
		Version:         1,
		Channels:        6,
		PreSkip:         312,
		InputSampleRate: 44100,
		OutputGain:      -384,
		MappingFamily:   1,
		StreamCount:     4,
		CoupledCount:    2,
		ChannelMapping:  []byte{0, 4, 1, 2, 3, 5},
	}
	packet, err := head.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseHead(packet)
	if err != nil {
		t.Fatal(err)
	}
	if got.PreSkip != 312 || got.OutputGain != -384 || got.InputSampleRate != 44100 {
		t.Fatalf("metadata = %+v", got)
	}
	if !bytes.Equal(got.ChannelMapping, head.ChannelMapping) {
		t.Fatalf("mapping = %v", got.ChannelMapping)
	}
	reencoded, err := got.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, packet) {
		t.Fatal("OpusHead round trip was not deterministic")
	}
}

func TestOpusHeadValidation(t *testing.T) {
	valid := Head{Version: 1, Channels: 2, MappingFamily: 0}
	packet, err := valid.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	cases := [][]byte{
		packet[:18],
		append([]byte("NotHead!"), packet[8:]...),
		append(append([]byte(nil), packet...), 0),
	}
	zeroChannels := append([]byte(nil), packet...)
	zeroChannels[9] = 0
	cases = append(cases, zeroChannels)
	for i, data := range cases {
		if _, err := ParseHead(data); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("case %d error = %v", i, err)
		}
	}

	badMap := Head{
		Version:        1,
		Channels:       3,
		MappingFamily:  1,
		StreamCount:    2,
		CoupledCount:   1,
		ChannelMapping: []byte{0, 1, 4},
	}
	if _, err := badMap.MarshalBinary(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("mapping error = %v", err)
	}
}

func TestOpusTagsRoundTripAndValidation(t *testing.T) {
	tags := Tags{
		Vendor:   "go-opus",
		Comments: []string{"TITLE=テスト", "R128_TRACK_GAIN=-123"},
		Extra:    []byte{1, 2, 3},
	}
	packet, err := tags.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseTags(packet)
	if err != nil {
		t.Fatal(err)
	}
	reencoded, err := got.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reencoded, packet) {
		t.Fatal("OpusTags round trip was not deterministic")
	}

	badVendorLength := append([]byte(nil), packet...)
	binary.LittleEndian.PutUint32(badVendorLength[8:12], ^uint32(0))
	if _, err := ParseTags(badVendorLength); !errors.Is(err, ErrInvalidOpusTags) {
		t.Fatalf("vendor length error = %v", err)
	}
	badCount := append([]byte(nil), packet...)
	offset := 12 + len(tags.Vendor)
	binary.LittleEndian.PutUint32(badCount[offset:offset+4], ^uint32(0))
	if _, err := ParseTags(badCount); !errors.Is(err, ErrInvalidOpusTags) {
		t.Fatalf("comment count error = %v", err)
	}
	invalidUTF8 := Tags{Vendor: string([]byte{0xff})}
	if _, err := invalidUTF8.MarshalBinary(); !errors.Is(err, ErrInvalidOpusTags) {
		t.Fatalf("UTF-8 error = %v", err)
	}
}

func TestOpusHeadAmbisonicsFamilies(t *testing.T) {
	// Family 3: the demixing matrix replaces the mapping table.
	matrix := make([]byte, 2*4*4)
	for i := range matrix {
		matrix[i] = byte(i)
	}
	family3 := Head{Version: 1, Channels: 4, PreSkip: 312, MappingFamily: 3, StreamCount: 2, CoupledCount: 2, DemixingMatrix: matrix}
	packet, err := family3.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(packet) != 21+len(matrix) {
		t.Fatalf("family 3 OpusHead is %d bytes, want %d", len(packet), 21+len(matrix))
	}
	got, err := ParseHead(packet)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.DemixingMatrix, matrix) || len(got.ChannelMapping) != 0 || got.StreamCount != 2 || got.CoupledCount != 2 {
		t.Fatalf("family 3 round trip = %+v", got)
	}
	if _, err := ParseHead(packet[:len(packet)-1]); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("short family 3 matrix error = %v", err)
	}

	bad := []Head{
		// Wrong matrix size.
		{Version: 1, Channels: 4, MappingFamily: 3, StreamCount: 2, CoupledCount: 2, DemixingMatrix: matrix[:30]},
		// Family 3 with a mapping table.
		{Version: 1, Channels: 4, MappingFamily: 3, StreamCount: 2, CoupledCount: 2, DemixingMatrix: matrix, ChannelMapping: []byte{0, 1, 2, 3}},
		// Five channels are not an Ambisonics layout (families 2 and 3).
		{Version: 1, Channels: 5, MappingFamily: 2, StreamCount: 5, ChannelMapping: []byte{0, 1, 2, 3, 4}},
		{Version: 1, Channels: 5, MappingFamily: 3, StreamCount: 5, DemixingMatrix: make([]byte, 2*5*5)},
		// A matrix outside family 3.
		{Version: 1, Channels: 4, MappingFamily: 2, StreamCount: 4, ChannelMapping: []byte{0, 1, 2, 3}, DemixingMatrix: matrix},
	}
	for i, h := range bad {
		if _, err := h.MarshalBinary(); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("bad head %d error = %v", i, err)
		}
	}
	for _, channels := range []int{1, 4, 6, 9, 11, 16, 18, 225, 227} {
		mapping := make([]byte, channels)
		for i := range mapping {
			mapping[i] = byte(i)
		}
		h := Head{Version: 1, Channels: uint8(channels), MappingFamily: 2, StreamCount: uint8(channels), ChannelMapping: mapping}
		if err := h.Validate(); err != nil {
			t.Fatalf("family 2 with %d channels: %v", channels, err)
		}
	}
}

func TestOpusHeadMustFitOneOggPage(t *testing.T) {
	// Family 3 with 225 channels and 145 coded channels needs 21+2*145*225
	// = 65271 bytes, which cannot complete on one Ogg page.
	tooBig := Head{
		Version:        1,
		Channels:       225,
		MappingFamily:  3,
		StreamCount:    80,
		CoupledCount:   65,
		DemixingMatrix: make([]byte, 2*145*225),
	}
	if err := tooBig.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("oversized family 3 Validate error = %v", err)
	}
	if _, err := tooBig.MarshalBinary(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("oversized family 3 MarshalBinary error = %v", err)
	}
	// 144 coded channels gives 21+2*144*225 = 64821 bytes, which fits.
	fits := tooBig
	fits.CoupledCount = 64
	fits.DemixingMatrix = make([]byte, 2*144*225)
	if err := fits.Validate(); err != nil {
		t.Fatalf("fits family 3 Validate: %v", err)
	}

	packet := make([]byte, maxSinglePagePacketSize+1)
	copy(packet, OpusHeadSignature)
	packet[8] = 2 // a compatible minor version allows trailing fields
	packet[9] = 1
	if _, err := ParseHead(packet); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("oversized version 2 ParseHead error = %v", err)
	}
	if _, err := ParseHead(packet[:maxSinglePagePacketSize]); err != nil {
		t.Fatalf("maximum one-page version 2 ParseHead: %v", err)
	}
}

func TestOpusHeadCompatibleVersions(t *testing.T) {
	for version := uint8(0); version <= 15; version++ {
		head := Head{Version: version, Channels: 1}
		packet, err := head.MarshalBinary()
		if err != nil {
			t.Fatalf("version %d MarshalBinary: %v", version, err)
		}
		if got, err := ParseHead(packet); err != nil || got.Version != version {
			t.Fatalf("version %d ParseHead = %+v, %v", version, got, err)
		}
	}
	if _, err := (Head{Version: 16, Channels: 1}).MarshalBinary(); !errors.Is(err, ErrInvalidOpusHead) {
		t.Fatalf("version 16 MarshalBinary error = %v", err)
	}
	packet, err := (Head{Version: 2, Channels: 1}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	extended := append(packet, 0xaa)
	if _, err := ParseHead(extended); err != nil {
		t.Fatalf("version 2 trailing data: %v", err)
	}
	for _, version := range []uint8{0, 1} {
		packet[8] = version
		if _, err := ParseHead(append(packet, 0xaa)); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("version %d trailing data error = %v", version, err)
		}
	}
}

func TestOpusHeadRejectsUnknownMappingFamilies(t *testing.T) {
	for _, family := range []uint8{4, 127, 240, 254} {
		head := Head{
			Version:        1,
			Channels:       1,
			MappingFamily:  family,
			StreamCount:    1,
			ChannelMapping: []byte{0},
		}
		if err := head.Validate(); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("family %d Validate error = %v", family, err)
		}
		if _, err := head.MarshalBinary(); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("family %d MarshalBinary error = %v", family, err)
		}
	}
	// Packets with unknown families are rejected by parsing as well.
	packet, err := (Head{Version: 1, Channels: 1, MappingFamily: 255, StreamCount: 1, ChannelMapping: []byte{0}}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range []uint8{4, 240, 254} {
		packet[18] = family
		if _, err := ParseHead(packet); !errors.Is(err, ErrInvalidOpusHead) {
			t.Fatalf("family %d ParseHead error = %v", family, err)
		}
	}
}

func TestOpusTagsR128GainValidation(t *testing.T) {
	valid := []string{
		"R128_TRACK_GAIN=-32768",
		"R128_ALBUM_GAIN=32767",
		"R128_TRACK_GAIN=+123",
		"R128_ALBUM_GAIN=000123",
		"r128_track_gain=-00000",
	}
	for _, comment := range valid {
		tags := Tags{Vendor: "gain", Comments: []string{comment}}
		packet, err := tags.MarshalBinary()
		if err != nil {
			t.Fatalf("%q MarshalBinary: %v", comment, err)
		}
		if _, err := ParseTags(packet); err != nil {
			t.Fatalf("%q ParseTags: %v", comment, err)
		}
	}

	invalid := [][]string{
		{"R128_TRACK_GAIN=1", "r128_track_gain=2"},
		{"R128_ALBUM_GAIN=1", "R128_ALBUM_GAIN=2"},
		{"R128_TRACK_GAIN="},
		{"R128_TRACK_GAIN=+"},
		{"R128_TRACK_GAIN=-"},
		{"R128_TRACK_GAIN= 12"},
		{"R128_TRACK_GAIN=12 "},
		{"R128_TRACK_GAIN=12x"},
		{"R128_TRACK_GAIN=32768"},
		{"R128_TRACK_GAIN=-32769"},
		{"R128_ALBUM_GAIN=+32768"},
		{"R128_ALBUM_GAIN=0000000"},
		{"R128_ALBUM_GAIN=1 2"},
		{"R128_ALBUM_GAIN=0x10"},
	}
	for _, comments := range invalid {
		tags := Tags{Vendor: "gain", Comments: comments}
		if _, err := tags.MarshalBinary(); !errors.Is(err, ErrInvalidOpusTags) {
			t.Fatalf("%v MarshalBinary error = %v", comments, err)
		}
	}
	// Reading keeps such tags: they must not make a file unplayable.
	for _, comments := range invalid {
		tags, err := ParseTags(buildTagsPacketForTest(t, comments))
		if err != nil {
			t.Fatalf("%v ParseTags: %v", comments, err)
		}
		if !slices.Equal(tags.Comments, comments) {
			t.Fatalf("ParseTags comments = %q, want %q", tags.Comments, comments)
		}
		if err := tags.Validate(); !errors.Is(err, ErrInvalidOpusTags) {
			t.Fatalf("%v Validate error = %v", comments, err)
		}
	}
}

func buildTagsPacketForTest(t *testing.T, comments []string) []byte {
	t.Helper()
	var out bytes.Buffer
	out.WriteString("OpusTags")
	vendor := "gain"
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(vendor)))
	out.Write(lenBuf[:])
	out.WriteString(vendor)
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(comments)))
	out.Write(lenBuf[:])
	for _, comment := range comments {
		binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(comment)))
		out.Write(lenBuf[:])
		out.WriteString(comment)
	}
	return out.Bytes()
}
