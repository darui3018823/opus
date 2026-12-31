package oggopus_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/darui3018823/opus"
	"github.com/darui3018823/opus/oggopus"
)

func ExampleWriter() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 1, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	encoded, err := encoder.Encode(make([]int16, opus.FrameSize20ms), opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}

	var container bytes.Buffer
	writer, err := oggopus.NewWriter(
		&container,
		1,
		oggopus.Head{
			Version:         1,
			Channels:        1,
			PreSkip:         uint16(encoder.Lookahead()),
			InputSampleRate: opus.SampleRate48kHz,
		},
		oggopus.Tags{Vendor: "example"},
	)
	if err != nil {
		panic(err)
	}
	if err := writer.WriteValidatedPacket(encoded, oggopus.PacketWriteOptions{
		GranulePosition: opus.FrameSize20ms,
	}); err != nil {
		panic(err)
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}

	reader, err := oggopus.NewReader(bytes.NewReader(container.Bytes()))
	if err != nil {
		panic(err)
	}
	packet, err := reader.NextPacket()
	if err != nil {
		panic(err)
	}
	fmt.Printf(
		"vendor=%q duration=%d eos=%t same-packet=%t\n",
		reader.Tags.Vendor,
		packet.Duration48k,
		packet.EOS,
		bytes.Equal(packet.Data, encoded),
	)
	// Output:
	// vendor="example" duration=960 eos=true same-packet=true
}

func ExampleReader_NextPacket() {
	const channels = 1
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, channels, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	var container bytes.Buffer
	writer, err := oggopus.NewWriter(
		&container,
		1,
		oggopus.Head{
			Version:         1,
			Channels:        channels,
			PreSkip:         uint16(encoder.Lookahead()),
			InputSampleRate: opus.SampleRate48kHz,
		},
		oggopus.Tags{Vendor: "example"},
	)
	if err != nil {
		panic(err)
	}
	const frames = 4
	granule := int64(0)
	for i := 0; i < frames; i++ {
		packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms*channels), opus.FrameSize20ms)
		if err != nil {
			panic(err)
		}
		granule += opus.FrameSize20ms
		options := oggopus.PacketWriteOptions{GranulePosition: granule}
		if i == frames-1 {
			options.GranulePosition -= 120 // trim 120 samples from the end
			options.EOS = true
		}
		if err := writer.WriteValidatedPacket(packet, options); err != nil {
			panic(err)
		}
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}

	reader, err := oggopus.NewReader(bytes.NewReader(container.Bytes()))
	if err != nil {
		panic(err)
	}
	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, channels)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.MaxFrameSize*channels)
	playable := 0
	for {
		packet, err := reader.NextPacket()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			panic(err)
		}
		decoded, err := decoder.Decode(packet.Data, pcm)
		if err != nil {
			panic(err)
		}
		playable += decoded - packet.DiscardStart - packet.DiscardEnd
	}
	fmt.Printf("playable samples per channel: %d\n", playable)
	// Output:
	// playable samples per channel: 3408
}

func ExampleReader_SeekPCM() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 1, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	var container bytes.Buffer
	writer, err := oggopus.NewWriter(
		&container,
		1,
		oggopus.Head{
			Version:         1,
			Channels:        1,
			PreSkip:         uint16(encoder.Lookahead()),
			InputSampleRate: opus.SampleRate48kHz,
		},
		oggopus.Tags{Vendor: "example"},
	)
	if err != nil {
		panic(err)
	}
	const packets = 8
	granule := int64(0)
	for i := 0; i < packets; i++ {
		packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms), opus.FrameSize20ms)
		if err != nil {
			panic(err)
		}
		granule += opus.FrameSize20ms
		options := oggopus.PacketWriteOptions{
			GranulePosition: granule,
			Flush:           i < packets-1, // one packet per page for seeking
			EOS:             i == packets-1,
		}
		if err := writer.WriteValidatedPacket(packet, options); err != nil {
			panic(err)
		}
	}
	if err := writer.Close(); err != nil {
		panic(err)
	}

	// bytes.Reader implements io.ReadSeeker, which SeekPCM requires.
	reader, err := oggopus.NewReader(bytes.NewReader(container.Bytes()))
	if err != nil {
		panic(err)
	}
	const target = int64(5000) // playable sample index after pre-skip
	if err := reader.SeekPCM(target); err != nil {
		panic(err)
	}
	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, 1)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.MaxFrameSize)
	preroll := 0
	for {
		packet, err := reader.NextPacket()
		if err != nil {
			panic(err)
		}
		decoded, err := decoder.Decode(packet.Data, pcm)
		if err != nil {
			panic(err)
		}
		// Decode pre-roll packets to prime the codec, then discard their PCM.
		playable := decoded - packet.DiscardStart - packet.DiscardEnd
		if playable == 0 {
			preroll++
			continue
		}
		fmt.Printf(
			"decoded %d pre-roll packets; target packet discards %d of %d samples; %d samples remain\n",
			preroll,
			packet.DiscardStart,
			decoded,
			playable,
		)
		break
	}
	// Output:
	// decoded 5 pre-roll packets; target packet discards 512 of 960 samples; 448 samples remain
}

func ExampleNewReader_invalidStream() {
	_, err := oggopus.NewReader(bytes.NewReader([]byte("this is not an Ogg Opus stream")))
	fmt.Println("invalid Opus stream:", errors.Is(err, oggopus.ErrInvalidOpusStream))
	fmt.Println("invalid capture:", errors.Is(err, oggopus.ErrInvalidCapture))
	// Output:
	// invalid Opus stream: true
	// invalid capture: true
}
