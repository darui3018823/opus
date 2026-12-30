package opus_test

import (
	"errors"
	"fmt"
	"math"

	"github.com/darui3018823/opus"
)

func ExampleInspectPacket() {
	// A stereo, fullband CELT packet containing one 10 ms frame.
	packet := []byte{byte(30<<3) | 0x04, 0}
	info, err := opus.InspectPacket(packet, opus.SampleRate48kHz)
	if err != nil {
		panic(err)
	}
	fmt.Printf("config=%d channels=%d frames=%d samples=%d\n", info.Config, info.Channels, info.FrameCount, info.SampleCount)
	// Output:
	// config=30 channels=2 frames=1 samples=480
}

func ExampleEncoder_Encode() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 1, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}

	// frameSize is samples per channel. A mono 20 ms input therefore contains
	// 960 interleaved values; stereo would contain 1920.
	pcm := make([]int16, opus.FrameSize20ms)
	packet, err := encoder.Encode(pcm, opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}
	duration, err := opus.PacketGetNumSamples(packet, opus.SampleRate48kHz)
	if err != nil {
		panic(err)
	}
	fmt.Printf("encoded %d samples per channel\n", duration)
	// Output:
	// encoded 960 samples per channel
}

func ExampleDecoder_Decode() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 2, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms*2), opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}

	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, 2)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.MaxFrameSize*2)
	samples, err := decoder.Decode(packet, pcm)
	if err != nil {
		panic(err)
	}
	pcm = pcm[:samples*decoder.Channels()]
	fmt.Printf("decoded %d samples per channel into %d interleaved values\n", samples, len(pcm))
	// Output:
	// decoded 960 samples per channel into 1920 interleaved values
}

func ExampleMultistreamEncoder_Encode() {
	const (
		channels       = 2
		streams        = 2
		coupledStreams = 0
	)
	mapping := []byte{0, 1}
	encoder, err := opus.NewMultistreamEncoder(
		opus.SampleRate48kHz,
		channels,
		streams,
		coupledStreams,
		mapping,
		opus.ApplicationAudio,
	)
	if err != nil {
		panic(err)
	}
	packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms*channels), opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}

	decoder, err := opus.NewMultistreamDecoder(
		opus.SampleRate48kHz,
		channels,
		streams,
		coupledStreams,
		mapping,
	)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.MaxFrameSize*channels)
	samples, err := decoder.Decode(packet, pcm)
	if err != nil {
		panic(err)
	}
	pcm = pcm[:samples*channels]
	fmt.Printf(
		"decoded %d samples per channel from %d streams into %d channels\n",
		samples,
		decoder.Streams(),
		decoder.Channels(),
	)
	// Output:
	// decoded 960 samples per channel from 2 streams into 2 channels
}

func ExampleDecoder_DecodePLC() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 1, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.FrameSize20ms)
	for i := range pcm {
		pcm[i] = int16(12000 * math.Sin(2*math.Pi*440*float64(i)/opus.SampleRate48kHz))
	}
	packet, err := encoder.Encode(pcm, opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}

	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, 1)
	if err != nil {
		panic(err)
	}
	if _, err := decoder.Decode(packet, make([]int16, opus.FrameSize20ms)); err != nil {
		panic(err)
	}

	// The next packet was lost. Conceal one 20 ms frame of audio.
	concealed := make([]int16, opus.FrameSize20ms)
	samples, err := decoder.DecodePLC(concealed, opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}
	audible := false
	for _, sample := range concealed {
		if sample != 0 {
			audible = true
			break
		}
	}
	fmt.Printf("concealed %d samples per channel, audible=%t\n", samples, audible)
	// Output:
	// concealed 960 samples per channel, audible=true
}

func ExampleDecoder_DecodeFECWithDuration() {
	const (
		sampleRate = opus.SampleRate16kHz
		frameSize  = sampleRate / 50 // 20 ms
	)
	encoder, err := opus.NewEncoder(sampleRate, 1, opus.ApplicationVOIP)
	if err != nil {
		panic(err)
	}
	if err := encoder.SetBitrate(24000); err != nil {
		panic(err)
	}
	encoder.SetInbandFEC(true)
	encoder.SetPacketLossPerc(20)

	packets := make([][]byte, 6)
	for p := range packets {
		pcm := make([]int16, frameSize)
		for i := range pcm {
			t := float64(p*frameSize+i) / float64(sampleRate)
			pcm[i] = int16(12000 * math.Sin(2*math.Pi*220*t))
		}
		packets[p], err = encoder.Encode(pcm, frameSize)
		if err != nil {
			panic(err)
		}
	}

	decoder, err := opus.NewDecoder(sampleRate, 1)
	if err != nil {
		panic(err)
	}
	for p := 0; p < 4; p++ {
		if _, err := decoder.Decode(packets[p], make([]int16, frameSize)); err != nil {
			panic(err)
		}
	}

	// Packet 4 is lost. Recover it from packet 5's in-band FEC before decoding
	// packet 5 normally.
	recovered := make([]int16, frameSize)
	samples, err := decoder.DecodeFECWithDuration(packets[5], recovered, frameSize)
	if err != nil {
		panic(err)
	}
	hasLBRR, err := opus.PacketHasLBRR(packets[5])
	if err != nil {
		panic(err)
	}
	audible := false
	for _, sample := range recovered {
		if sample != 0 {
			audible = true
			break
		}
	}
	if _, err := decoder.Decode(packets[5], make([]int16, frameSize)); err != nil {
		panic(err)
	}
	fmt.Printf("recovered %d samples, lbrr=%t, audible=%t\n", samples, hasLBRR, audible)
	// Output:
	// recovered 320 samples, lbrr=true, audible=true
}

func ExampleSurroundEncoder_Encode() {
	const channels = 6 // 5.1 layout in Vorbis channel order
	encoder, err := opus.NewSurroundEncoder(
		opus.SampleRate48kHz,
		channels,
		opus.MappingFamilyVorbis,
		opus.ApplicationAudio,
	)
	if err != nil {
		panic(err)
	}
	packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms*channels), opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}

	decoder, err := opus.NewSurroundDecoder(opus.SampleRate48kHz, channels, opus.MappingFamilyVorbis)
	if err != nil {
		panic(err)
	}
	pcm := make([]int16, opus.MaxFrameSize*channels)
	samples, err := decoder.Decode(packet, pcm)
	if err != nil {
		panic(err)
	}
	fmt.Printf(
		"mapping_family=%d channels=%d streams=%d lfe_stream=%d decoded=%d\n",
		encoder.MappingFamily(),
		channels,
		encoder.Streams(),
		encoder.LFEStream(),
		samples,
	)
	// Output:
	// mapping_family=1 channels=6 streams=4 lfe_stream=3 decoded=960
}

func ExampleNewEncoder_invalidArguments() {
	_, err := opus.NewEncoder(44100, 1, opus.ApplicationAudio)
	fmt.Println("sample rate:", errors.Is(err, opus.ErrUnsupportedSampleRate))
	_, err = opus.NewEncoder(opus.SampleRate48kHz, 3, opus.ApplicationAudio)
	fmt.Println("channels:", errors.Is(err, opus.ErrUnsupportedChannels))
	// Output:
	// sample rate: true
	// channels: true
}

func ExampleDecoder_Decode_error() {
	encoder, err := opus.NewEncoder(opus.SampleRate48kHz, 1, opus.ApplicationAudio)
	if err != nil {
		panic(err)
	}
	packet, err := encoder.Encode(make([]int16, opus.FrameSize20ms), opus.FrameSize20ms)
	if err != nil {
		panic(err)
	}
	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, 1)
	if err != nil {
		panic(err)
	}

	// Malformed Opus framing.
	_, err = decoder.Decode([]byte{0x02}, make([]int16, opus.FrameSize20ms))
	fmt.Println("invalid packet:", errors.Is(err, opus.ErrInvalidPacket))

	// Destination slice is too small for the decoded packet.
	_, err = decoder.Decode(packet, make([]int16, 10))
	fmt.Println("small buffer:", errors.Is(err, opus.ErrBufferTooSmall))
	// Output:
	// invalid packet: true
	// small buffer: true
}
