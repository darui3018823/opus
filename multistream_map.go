package opus

import "github.com/darui3018823/opus/internal/kernels"

// msRoute moves the coded channels of one elementary stream between its own
// interleaved PCM and the interleaved PCM of all channels. Both channels of a
// coupled stream share a route where the layout allows it.
type msRoute struct {
	channel int // stream channel of outer[0]
	outer   [2]int
	pair    bool // outer[1] carries stream channel 1 (and channel is 0)
}

// decoderRoutes lists, per stream, where its channels go in the output, and
// the output channels that stay silent.
func decoderRoutes(mapping []byte, streams, coupledStreams int) (routes [][]msRoute, silent []int) {
	routes = make([][]msRoute, streams)
	for output, mapped := range mapping {
		if mapped == 255 {
			silent = append(silent, output)
			continue
		}
		stream, channel := codedChannelLocation(int(mapped), coupledStreams)
		if channel == 1 {
			// Complete a route that only has the left channel so far.
			joined := false
			for i := range routes[stream] {
				if r := &routes[stream][i]; r.channel == 0 && !r.pair {
					r.outer[1], r.pair, joined = output, true, true
					break
				}
			}
			if joined {
				continue
			}
		}
		routes[stream] = append(routes[stream], msRoute{channel: channel, outer: [2]int{output}})
	}
	return routes, silent
}

// scatterPCM writes the routed channels of src, streamChannels interleaved
// samples per frame, to dst, which interleaves stride channels.
func scatterPCM[D, S int16 | int32 | float32 | float64](dst []D, stride int, src []S, streamChannels int, routes []msRoute) {
	if stride == streamChannels && len(routes) == 1 &&
		(stride == 1 || routes[0].pair && routes[0].outer == [2]int{0, 1}) {
		dst = dst[:len(src)]
		for i, v := range src {
			dst[i] = D(v)
		}
		return
	}
	for _, r := range routes {
		a := r.outer[0]
		switch {
		case r.pair:
			b := r.outer[1]
			for i := 0; i+1 < len(src); i += 2 {
				dst[a], dst[b] = D(src[i]), D(src[i+1])
				a += stride
				b += stride
			}
		case streamChannels == 1:
			for _, v := range src {
				dst[a] = D(v)
				a += stride
			}
		default:
			for i := r.channel; i < len(src); i += streamChannels {
				dst[a] = D(src[i])
				a += stride
			}
		}
	}
}

// clearChannels silences the listed channels of interleaved PCM.
func clearChannels[D int16 | int32 | float32 | float64](dst []D, stride int, channels []int) {
	for _, c := range channels {
		for i := c; i < len(dst); i += stride {
			dst[i] = 0
		}
	}
}

// gatherPCM extracts the stream channels that the input channels a and b (one
// channel if b < 0) of the interleaved src hold.
func gatherPCM(dst, src []float64, stride, a, b int) {
	if b < 0 {
		for i := range dst {
			dst[i] = src[a]
			a += stride
		}
		return
	}
	if stride == 2 && a == 0 && b == 1 {
		copy(dst, src[:len(dst)])
		return
	}
	for i := 0; i+1 < len(dst); i += 2 {
		dst[i], dst[i+1] = src[a], src[b]
		a += stride
		b += stride
	}
}

// The writers below convert the PCM decodeStreams (or its loss-concealing
// siblings) left in d.streamPCM to frames samples per channel of output.

func (d *MultistreamDecoder) streamSamples(stream, frames int) ([]float32, int) {
	channels := d.decoders[stream].channels
	return d.streamPCM[stream][:frames*channels], channels
}

func (d *MultistreamDecoder) writeFloat32(out []float32, frames int) {
	for stream, routes := range d.routes {
		src, channels := d.streamSamples(stream, frames)
		scatterPCM(out, d.channels, src, channels, routes)
	}
	clearChannels(out, d.channels, d.silent)
}

func (d *MultistreamDecoder) writeFloat64(out []float64, frames int) {
	for stream, routes := range d.routes {
		src, channels := d.streamSamples(stream, frames)
		scatterPCM(out, d.channels, src, channels, routes)
	}
	clearChannels(out, d.channels, d.silent)
}

func (d *MultistreamDecoder) writeInt16(out []int16, frames int) {
	for stream, routes := range d.routes {
		src, channels := d.streamSamples(stream, frames)
		d.int16Buf = growInt16(d.int16Buf, len(src))
		kernels.Float32ToInt16(d.int16Buf, src)
		scatterPCM(out, d.channels, d.int16Buf, channels, routes)
	}
	clearChannels(out, d.channels, d.silent)
}

func (d *MultistreamDecoder) writeInt24(out []int32, frames int) {
	for stream, routes := range d.routes {
		src, channels := d.streamSamples(stream, frames)
		if cap(d.int32Buf) < len(src) {
			d.int32Buf = make([]int32, len(src))
		}
		buf := d.int32Buf[:len(src)]
		float32ToInt24(buf, src)
		scatterPCM(out, d.channels, buf, channels, routes)
	}
	clearChannels(out, d.channels, d.silent)
}
