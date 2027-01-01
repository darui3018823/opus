# Current Implementation Snapshot

Last reviewed: 2026-12-31 (documentation audit; `internal/kernels` and performance 2026-12-27)

This document describes what the code currently implements. It is intentionally
more conservative than the roadmap and README marketing text: when this file
disagrees with older planning documents, treat this file as the current
code-derived status.

The compatibility target is RFC 6716 and core libopus behavior. DRED, QEXT,
OSCE/DNN processing, Opus Custom, and the libopus C ABI are outside the
compatibility claim. Encoder packets are byte-identical to libopus 1.6.1 (a
float build without SIMD kernels) under `ModePolicyLibopus`, the default since
v1.5.0, in the tested configurations listed under Test Status. The API
behaviour that differs on purpose is listed in the parity audit below.
`ModePolicyLegacy` keeps the earlier Go decisions. Opaque packet-extension
transport does not imply extension codec support. See `docs/LIBOPUS_SCOPE.md` for the
claim boundary.

## Public Package

Module: `github.com/darui3018823/opus`

The single-stream API is concentrated in `opus.go`; multistream, surround, and
projection APIs are in `multistream.go`, `surround.go`, and `projection.go`.
Packet transformation APIs are in `repacketizer.go` and `extensions.go`.
The `oggopus` subpackage implements Ogg page and Ogg Opus container APIs.
Constants are in `constants.go` and package-level error values in `errors.go`.
Public version constants are generated into `version_gen.go` from the
repository-level `VERSION` file; `go generate ./...` refreshes them and CI
rejects generated-file drift. `VERSION` holds `1.11.1`, the release candidate
after `v1.11.0`.
Release preparation follows [`docs/RELEASE_CHECKLIST.md`](RELEASE_CHECKLIST.md),
and compatibility-breaking cleanup is recorded separately in
[`docs/V2_API_CANDIDATES.md`](V2_API_CANDIDATES.md).

Public size constants distinguish separate limits:

- `MaxFrameSize` / `FrameSize120ms`: 5760 samples per channel at 48 kHz,
  representing the maximum 120 ms packet duration.
- `MaxFrameBytes`: the RFC 6716 maximum of 1275 compressed bytes for one frame.
- `MaxPacketFrames`: the RFC 6716 maximum of 48 frames per packet.
- `MaxPacketSize`: `(MaxFrameBytes + 2) * MaxPacketFrames`, a conservative
  storage bound for an unpadded single-stream packet. Explicit
  `SetPacketPadding` can intentionally produce a larger packet.

### Encoder

Implemented public entry points:

- `NewEncoder(sampleRate, channels int, application Application) (*Encoder, error)`
- `NewEncoderWithProfile(sampleRate, channels int, application Application, profile EncoderProfile) (*Encoder, error)`
- `(*Encoder).Encode(pcm []int16, frameSize int) ([]byte, error)`
- `(*Encoder).Encode24(pcm []int32, frameSize int) ([]byte, error)`
- `(*Encoder).EncodeFloat(pcm []float64, frameSize int) ([]byte, error)`
- `(*Encoder).EncodeFloat32(pcm []float32, frameSize int) ([]byte, error)`
- `(*Encoder).Bitrate() int`
- `(*Encoder).EffectiveBitrate() int`
- `(*Encoder).Complexity() int`
- `(*Encoder).VBR() bool`
- `(*Encoder).VBRConstraint() bool`
- `(*Encoder).Application() Application`
- `(*Encoder).SampleRate() int` / `(*Encoder).Channels() int`
- `(*Encoder).Lookahead() int`
- `(*Encoder).FinalRange() uint32`
- `(*Encoder).InDTX() bool`
- `(*Encoder).SetBitrate(bitrate int) error`
- `(*Encoder).SetComplexity(complexity int) error`
- `(*Encoder).SetVBR(vbr bool)`
- `(*Encoder).SetVBRConstraint(constrained bool)`
- `(*Encoder).SetDTX(enabled bool)` / `(*Encoder).DTX() bool`
- `(*Encoder).SetInbandFEC(enabled bool)` / `(*Encoder).InbandFEC() bool`
- `(*Encoder).SetInbandFECMode(mode int) error` / `(*Encoder).InbandFECMode() int`
- `(*Encoder).SetMaxPacketSize(n int) error` / `(*Encoder).MaxPacketSize() int`
  (libopus `max_data_bytes`, default 1500)
- `(*Encoder).SetPacketLossPerc(perc int)` / `(*Encoder).PacketLossPerc() int`
- `(*Encoder).SetPacketPadding(n int)`
- `(*Encoder).SetForceChannels(channels int) error` / `(*Encoder).ForceChannels() int`
- `(*Encoder).SetLSBDepth(depth int) error` / `(*Encoder).LSBDepth() int`
- `(*Encoder).SetExpertFrameDuration(duration ExpertFrameDuration) error` /
  `(*Encoder).ExpertFrameDuration() ExpertFrameDuration`
- `(*Encoder).SetPredictionDisabled(bool)` / `(*Encoder).PredictionDisabled() bool`
- `(*Encoder).SetPhaseInversionDisabled(bool)` / `(*Encoder).PhaseInversionDisabled() bool`
- `(*Encoder).SetApplication(application Application) error`
- `(*Encoder).SetSignalType(signal SignalType)`
- `(*Encoder).SignalType() SignalType`
- `(*Encoder).SetMaxBandwidth(bw int) error`
- `(*Encoder).MaxBandwidth() int`
- `(*Encoder).SetBandwidth(bw int) error` / `(*Encoder).Bandwidth() int` /
  `(*Encoder).GetBandwidth() int`
- `(*Encoder).Reset() error`

Public packet inspection entry points:

- `InspectPacket(packet []byte, sampleRate int) (PacketInfo, error)`
- `PacketGetConfig(packet []byte) (int, error)`
- `PacketGetMode(packet []byte) (int, error)`
- `PacketGetBandwidth(packet []byte) (int, error)`
- `PacketGetNumChannels(packet []byte) (int, error)`
- `PacketGetNumFrames(packet []byte) (int, error)`
- `PacketGetSamplesPerFrame(packet []byte, sampleRate int) (int, error)`
- `PacketGetNumSamples(packet []byte, sampleRate int) (int, error)`
- `PacketParse(packet []byte) (toc byte, frames [][]byte, payloadOffset int, err error)`
  (`opus_packet_parse`; frames alias the packet; accepts and rejects exactly
  the packets libopus does, `TestCGOPacketParseMatchesLibopus`)
- `PacketHasLBRR(packet []byte) (bool, error)`
- `SoftClipFloat32(pcm []float32, channels int, mem []float32) error`
- `NewRepacketizer() *Repacketizer`
- `(*Repacketizer).Cat(packet []byte) error`
- `(*Repacketizer).Out() ([]byte, error)`
- `(*Repacketizer).OutRange(begin, end int) ([]byte, error)`
- `PacketPad(packet []byte, newLen int) ([]byte, error)`
- `PacketUnpad(packet []byte) ([]byte, error)`
- `MultistreamPacketPad(packet []byte, streams, newLen int) ([]byte, error)`
- `MultistreamPacketUnpad(packet []byte, streams int) ([]byte, error)`
- `PacketExtensionsCount(packet []byte) (int, error)`
- `PacketExtensionsParse(packet []byte) ([]PacketExtension, error)`
- `PacketExtensionsGenerate(packet []byte, extensions []PacketExtension, paddingBytes int) ([]byte, error)`

All packet inspection helpers validate complete RFC 6716 framing and per-frame
byte limits. The two duration helpers that accept a sample rate also reject
packets longer than 120 ms; the TOC/configuration helpers do not perform that
duration check.
The repacketizer combines matching single-stream frames without transcoding,
enforces the 120 ms limit, and supports canonical padding removal. Packet
extensions are parsed and generated in code-3 padding with repeat expansion.
DRED and QEXT payloads are transported opaquely; their codecs are outside this
package.
See `docs/CTL_PARITY.md` for the libopus 1.6.1 CTL/helper parity matrix.
The opt-in real-corpus matched-bitrate scoreboard is documented in
`docs/REAL_CORPUS_SCOREBOARD.md` and implemented as an `opusref` diagnostic test
guarded by `OPUS_REAL_CORPUS=1`.
The SILK/hybrid mode-rate-quality policy diff is tracked in
`docs/MODE_RATE_POLICY_DIFF.md`. Post-audit Phase 3 stopped without adopting a
new gate after two consecutive candidates failed to produce a net per-bit win;
future policy changes still require a concrete scoreboard target first.

Public multistream and surround entry points:

- `NewMultistreamEncoder(...) (*MultistreamEncoder, error)` /
  `NewMultistreamEncoderWithProfile(..., profile EncoderProfile)`
  (`EncoderProfileLibopus`: automatic bitrate, complexity 9 and constrained
  VBR on every stream, the libopus create-time defaults; the plain
  constructors keep complexity 5 and CBR)
- `NewMultistreamDecoder(...) (*MultistreamDecoder, error)`
- int16, signed-24-bit-in-int32, float32, and float64 encode/decode methods
- multistream/surround int16, signed-24-bit-in-int32, float32, and float64 PLC
  and in-band FEC decode, including explicit lost-duration control, packed
  elementary packets, and per-stream CELT PLC fallback during FEC recovery
- per-stream encoder/decoder access; aggregate encoder application, signal,
  bitrate, VBR/CVBR, complexity, DTX/FEC/loss, LSB-depth,
  prediction/phase-inversion, bandwidth, and expert frame-duration controls;
  aggregate decoder gain/phase controls; reset, mapping, stream-count,
  coupled-stream-count, bandwidth/duration, and final-range getters
- `NewSurroundEncoder(...) (*SurroundEncoder, error)` /
  `NewSurroundEncoderWithProfile(..., profile EncoderProfile)`
- `NewSurroundDecoder(...) (*SurroundDecoder, error)`
- mapping families 0 (mono/stereo), 1 (Vorbis order, 1 through 8 channels), and
  255 (discrete uncoupled channels)

Multistream packets use RFC 6716 Appendix B self-delimited framing for every
elementary stream except the last. Tests cover Go encode/decode round trips,
duplicate and silent mappings, duration validation, mixed CELT/SILK PLC bursts,
multistream FEC recovery, and bidirectional libopus 1.6.1 interoperability. The
FEC path is additionally cross-checked with libopus-generated two-stream LBRR
packets. Surround
mapping-family 1 uses the libopus/Vorbis
stream layouts, identifies the LFE stream for 5.1/6.1/7.1, applies
frame-duration-dependent stream bitrate allocation, and keeps coupled streams
on stereo CELT to preserve the spatial image. For layouts above stereo, a
stateful libopus-style 21-band analysis combines per-channel energies according
to left, center, right, and LFE roles. Its signal-to-mask slope feeds CELT
allocation trim for each elementary stream; analyzer history is reset with the
parent and committed only after successful packet assembly.

Public projection and Ambisonics entry points:

- `NewProjectionEncoder(...) (*ProjectionEncoder, error)` /
  `NewProjectionEncoderWithProfile(..., profile EncoderProfile)`
- `NewProjectionDecoder(...) (*ProjectionDecoder, error)`
- `NewAmbisonicsEncoder(...) (*ProjectionEncoder, error)`
- `NewAmbisonicsDecoder(...) (*AmbisonicsDecoder, error)`
- `NewMappingMatrix(...) (*MappingMatrix, error)`
- `NewMappingMatrixFromBytes(...) (*MappingMatrix, error)`

RFC 8486 mapping family 2 supports ACN/SN3D Ambisonics through channel mapping,
including optional non-diegetic stereo. Mapping family 3 uses projection
mixing/demixing matrices; predefined libopus 1.6.1 matrices are available for
first- through fifth-order layouts. Tests cover PCM API variants, round trips,
matrix validation, expert frame-duration propagation, and bidirectional family
2/3 libopus interoperability.

The `oggopus` subpackage provides:

- CRC-checked Ogg `Page` parsing, reading, marshaling, and writing
- lacing and continued-packet reconstruction through `PacketReader`, which
  rejects a packet longer than `MaxPacketSize` (16 MiB) with
  `ErrPacketTooLarge`
- packet-to-page output through `PacketWriter`; a page that ends inside a
  packet carries the granule of the last packet completed on it
- `OpusHead` and `OpusTags` parsing and marshaling, including the RFC 8486
  mapping family 3 demixing matrix (`Head.DemixingMatrix`) and the Ambisonics
  channel-count check of families 2 and 3
- Ogg Opus `Reader` and `Writer` APIs; Reader automatically continues across
  chained logical streams with per-link headers, tags, serials, and packet
  indices, while each Writer emits one logical stream. `WriteValidatedPacket`
  validates single-stream or multistream Opus framing from the `OpusHead`
  mapping before output; `WritePacket` remains available for opaque packets.
  `Close` before any audio packet returns `ErrInvalidOpusStream`.
- validated 48 kHz packet timing with pre-skip/end-trim discard metadata
- `(*Reader).SeekPCM(sample int64)` for granule-position bisection seeking on
  `io.ReadSeeker` sources with RFC 7845 80 ms decoder pre-roll

The decoder exposes `SampleRate`, `Channels`, `FinalRange`, and `Pitch`
getters. For a single-stream packet, `FinalRange` is the final entropy range of
the last constituent Opus frame, matching libopus; multistream `FinalRange` is
the XOR across elementary streams. All 12 official vectors currently report
zero `FinalRange` mismatches against libopus 1.6.1 and their `.bit` records.
`Pitch` is reported in output-rate samples.
Decoder output gain is available through `SetGain` and `Gain`, using Q8 dB.
Single-stream encode/decode also supports signed 24-bit PCM stored in `int32`
through `Encode24` and `Decode24`. Encoder and decoder phase-inversion controls
are wired to CELT intensity-stereo processing.

A stereo encoder can force a mono Opus stream; input is downmixed before a
stateful mono codec instance. LSB depth bounds the input precision used by the
CELT encoder and the tonality analysis, as in libopus. Prediction disabling
follows libopus under `ModePolicyLibopus` (SILK codes every packet as the first
after a reset and CELT runs without prediction); under `ModePolicyLegacy` it
keeps the stream off the SILK and hybrid modes.

Accepted sample rates are `8000`, `12000`, `16000`, `24000`, and `48000`.
Accepted channel counts are mono and stereo.

`SetBitrate` accepts positive numeric rates as well as `BitrateAuto` and
`BitrateMax`. Numeric requests are clamped to [500, 750000 x channels] at the
CTL boundary, as `OPUS_SET_BITRATE` does; `EffectiveBitrate` then applies
the same RFC 1275-byte per-frame ceiling as `BitrateMax` (510 kbit/s for 20 ms
and longer constituent frames, 1.02 Mbit/s for 10 ms). `Bitrate` returns the
configured/clamped request or policy sentinel. The automatic policy follows
libopus' frame-size/sample-rate/channel formula. For requests longer than
20 ms, the maximum policy applies the byte limit to each constituent 20 ms
Opus frame rather than dividing one frame budget across the whole packet.

`NewEncoder` preserves the historical defaults (64 kbit/s, complexity 5, CBR).
`SetModePolicy` selects the automatic mode / channel / bandwidth policy:
`ModePolicyLibopus` (libopus 1.6.1's `opus_encode_native`; the default of
every encoder since v1.5.0) or `ModePolicyLegacy` (the Go encoder's earlier
rules). It should be called before the first `Encode`; a change after
encoding has started resets the stream state as `Reset` does, keeping every
setting. `NewEncoderWithProfile(..., EncoderProfileLibopus)` also selects
automatic bitrate, complexity 9 and constrained VBR.

Encoder, decoder, multistream, surround, projection, and container reader/writer
instances are stateful and are not safe for concurrent use. One instance owns
the codec or framing history for one logical Opus stream set; packets
must be processed in order, and callers must serialize all methods on a shared
instance, including getters, controls, and `Reset`. Distinct instances may run
concurrently. Instances must not be copied after first use. Caller-provided
PCM, packet, and destination slices are borrowed only for the duration of a
method call; returned packet and PCM slices are caller-owned.

The top-level encoder uses internal CELT encoders at 48 kHz for 2.5, 5, 10,
and 20 ms transform geometries. Under `ModePolicyLibopus`, non-48 kHz CELT
input is zero-stuffed to 48 kHz (`st->upsample`) before CELT encoding instead
of being resampled; `ModePolicyLegacy` resamples it to 48 kHz. The following
paragraphs up to the transition redundancy describe the `ModePolicyLegacy`
selection rules; the default policy follows libopus's (see Test Status). The
CELT emitted TOC byte uses the requested valid frame duration, with the **coded bandwidth
selected per the input sample rate, target bitrate, explicit bandwidth settings,
and signal-content detector** (see Slice 2-6 and the post-2-6 notes below); it
is no longer always fullband.

As of SILK Encoder slices 11 and 12, the top-level encoder can also emit a
SILK-only path for low-bitrate speech: `ApplicationVOIP` or an explicit voice
signal hint, with channel- and FEC-aware bitrate boundaries. The base upper
bound is 40 kbps mono or 48 kbps stereo; active LBRR extends it by 8 kbps per
channel. Native 8/12/16 kHz input maps to SILK NB/MB/WB; 24/48 kHz voice input
is downsampled to a 16 kHz WB SILK layer and emits a WB SILK-only TOC config.
That path uses the internal SILK encoder, emits SILK-only duration configs for
20/40/60 ms Opus frames for mono, and packs longer supported durations as
standard multiple Opus frame streams. Stereo SILK packets use 20 ms streams for
60 ms and longer public packet durations to keep individual Opus frame payloads
inside the 1275-byte framing limit. Explicit `SignalMusic`,
restricted-low-delay, bitrates outside the predictive-mode policy, a forced bandwidth that cannot be
represented by the selected SILK layer, or, while bandwidth selection is
automatic, a max-bandwidth cap below the SILK bandwidth keep the encoder out of
the SILK-only path. An explicit forced bandwidth takes precedence over the
max-bandwidth cap. DTX, VBR/CVBR, and packet padding do not by themselves opt
the packet out of the supported SILK-only path. In CBR mode, undersized
SILK-only streams are padded up to the nominal per-stream bitrate target; VBR
and CVBR keep compact stream sizes, and digital-silence SILK streams use the
minimal one-byte SILK silence payload unless explicit packet padding is
requested or the stream must carry LBRR retained from the preceding active
packet. Such a silent carrier runs the SILK state once, reports non-DTX,
includes its entropy range in `FinalRange`, and expires any inactive LBRR it
would otherwise leave for a later packet.

As of SILK Encoder slice 13, high-bitrate 24/48 kHz voice input can emit hybrid
packets. The encoder writes a 16 kHz SILK low band and CELT high band into one
shared range stream in decoder-compatible order (`SILK -> hybrid redundancy flag
-> CELT start=17`). 24 kHz voice emits SWB hybrid
config 13; 48 kHz voice emits FB hybrid config 15 when the selected bandwidth is
fullband. Automatic signal-content bandwidth narrowing runs before hybrid mode
selection; if the analysed signal narrows below SWB, the encoder falls back to a
CELT-only packet using that narrower bandwidth. Explicit forced bandwidths still
take precedence over max-bandwidth caps. In this original Go-policy hybrid path
(now `ModePolicyLegacy`), hybrid is limited to 20 ms Opus frames, optionally
packed as standard multi-frame packets for longer public frame sizes; under
`ModePolicyLibopus`, 10 ms hybrid packets also follow libopus (see Test Status).
For non-redundant VBR/CVBR hybrid frames, CELT now selects the
final shared payload size internally after coarse energy, TF, spreading,
dynamic allocation, and allocation trim, then shrinks the shared entropy coder
before pulse allocation. Allocation trim includes the frame's TF estimate,
matching the corresponding libopus analysis term. The target uses the actual
SILK prefix rate plus the existing high-band activity calibration and is
clamped to libopus-style
`min_allowed`; hard onsets may therefore exceed the nominal rate target without
changing the decoder's allocation basis. A six-frame final-range regression
requires every encoder range to match the Go decoder, and an `opusref` test
cross-decodes the same onset sequence with libopus 1.6.1. CBR and transition
redundancy retain their fixed-size paths.

The mode policy has an upper hybrid boundary as well as the SILK-to-hybrid
boundary. Mono hybrid is selected through 112 kbps and stereo through 192 kbps;
active LBRR extends those limits by 16 kbps per channel. Above the boundary,
voice returns to CELT so the transform layer receives the full packet budget.
Tests cover channel, CVBR, bandwidth, FEC/loss, and transition cases.

The encoder implements both directions of libopus-style SILK/hybrid↔CELT
transition redundancy. It tracks the previous packet's coding mode with
`Encoder.prevMode`. For hybrid→CELT, the switch is deferred by one packet: the
transitional packet stays hybrid and appends a trailing 5 ms (240 @ 48 kHz)
fullband CELT redundant frame (`celt_to_silk=0`) to the last sub-frame. For
CELT→SILK-only or CELT→hybrid, the first sub-frame carries a leading 5 ms CELT
redundant frame (`celt_to_silk=1`); SILK-only infers its length from the bytes
remaining after the position bit, while hybrid explicitly codes the redundancy
flag and byte count. Redundancy sizes use `computeRedundancyBytes` (libopus
`compute_redundancy_bytes`). Redundant frames are encoded on a dedicated reset
CELT encoder so they carry no overlap history; leading frames use the destination
band limit (17 for SILK wideband, 19/21 for hybrid SWB/FB). libopus 1.6.1 decodes
all three transition forms (verified by
`TestCGOEncodeRefHybridRedundancyTransition` and
`TestCGOEncodeRefCELTToSILKRedundancyTransition`).

Supported public encode packet durations are 2.5 and 5 ms (CELT-only), 10 ms
(every mode; CELT-only under `ModePolicyLegacy`), and exact 20 ms multiples from
20 through 120 ms. Unsupported frame sizes and
durations over the Opus 120 ms packet limit are rejected with
`ErrUnsupportedFrameSize`. `SetExpertFrameDuration` selects any of those fixed
durations, or `ExpertFrameDurationArgument` to retain the default behavior. In
fixed mode, an Encode call's `frameSize` is the number of available samples per
channel; it must be at least the selected duration, the matching full input
buffer must be present, and only the selected prefix is consumed. The control
is propagated by multistream, surround, and projection encoders, survives
`Reset`, and is cross-checked against libopus 1.6.1 for every fixed duration.

The October 2026 performance pass (v1.7.0, PR #32) roughly halves encode and decode time against v1.6.0 and removes about 97%
of the bytes allocated, without changing decoded PCM, final ranges or encoded
bytes; see "Final Comparison With v1.6.0" in `docs/PERF_BASELINE.md`.
Internal changes callers do not see: encoder frame traces
(`silk.Encoder.LastFrameTrace`/`PacketFrameTraces`) are recorded only while
`silk.EnableFrameTraces()` is held, and the CELT decoder's internal `Decode`
returns a buffer valid until its next call (the public `Decode`/`DecodeFloat`
results are still caller-owned).

The arbitrary-length FFT path caches immutable Bluestein plans and performs the
convolution FFTs in place. On the Windows amd64 audit machine this reduced the
20 ms stereo CELT benchmark from approximately 458 KB/48 allocations to
229 KB/30 allocations for encode, and from approximately 422 KB/51 allocations
to 192 KB/33 allocations for decode. `TestCoreAllocationRegression` guards the
allocation counts after plan warm-up.

Phase 3 performance work now has a unified public benchmark harness:
`BenchmarkPerf` covers encode and decode for 48 kHz / 20 ms CELT, SILK-only,
and hybrid packets across mono and stereo, with `-benchmem` allocation
reporting. The first local baseline is recorded in `docs/PERF_BASELINE.md`;
future optimization iterations are expected to compare against it with
benchstat-style before/after data and preserve packet/PCM behavior.
The first SILK encoder optimization reuses NSQ history buffers during
speculative rate-control state restoration while keeping snapshots immutable,
reducing the measured SILK stereo encode baseline from 20.14 ms to 18.47 ms
and hybrid stereo encode allocation from 3.23 MB to 2.96 MB on the local
Windows amd64 machine.
The next allocation pass hoists per-subframe noise-shape scratch buffers inside
`analyzeNoiseShapeFLP`; measured against the previous optimization under the
same 1s benchmark command, it reduces SILK stereo encode allocation from
4.77 MB to 3.16 MB and hybrid stereo encode allocation from 2.98 MB to
2.26 MB.
The following pass reuses the noise-shape analysis input buffer on the SILK
encoder, preserving the zero-filled prefix semantics for short pitch history;
under the same 1s parent-worktree benchmark, it further reduces SILK stereo
encode allocation to 2.78 MB and hybrid stereo encode allocation to 2.09 MB.
The next small pass stack-allocates warped-autocorrelation scratch, reducing
SILK stereo allocation count by approximately 8% against its parent iteration.

Post-audit Phase 4 adds an exact 64-frame packet/final-range digest guard and a
256-frame predictive long-stream benchmark. Three adopted SILK allocation
passes stack-allocate inverse-prediction-gain and NLSF-to-LPC conversion
scratch and reuse the delayed-decision NSQ candidate states on the encoder.
Against the fresh pre-phase local medians, allocation fell from 672 KB/8,541
allocations to 286 KB/2,239 for SILK mono, from 2.10 MB/10,973 to
1.41 MB/5,416 for SILK stereo, from 586 KB/4,409 to 388 KB/1,290 for hybrid
mono, and from 1.79 MB/9,457 to 1.31 MB/4,035 for hybrid stereo. The final
long-stream measurement retained only 432-4,992 bytes of median live heap
after warm-up, rather than frame-proportional state. Absolute predictive
encode cost remains higher than CELT; the largest remaining allocation families
include stereo trellis and CELT transform working storage.
The post-audit Medium pass additionally stack-allocates the bounded predictor
and residual scratch inside `reconstructNLSFQ15`, without changing the returned
NLSF buffer's ownership. The same-condition SILK-mono benchmark reduced median
allocation from approximately 282 KB/2,221 allocations to 252 KB/1,711; the
four predictive packet/final-range digests remain deterministic.
The 2026-07-21 destination-scratch pass removes per-candidate trial, NLSF
reconstruction, and LPC-result allocations from the bounded residual search.
Same-window stereo medians fell from 1.38 MB/4,839 to 1.27 MB/3,179 for SILK
and from 1.27 MB/3,464 to 1.17 MB/1,821 for hybrid. Final mono medians were
161 KB/231 allocations for SILK and 327 KB/298 for hybrid. The 256-frame
benchmark retained 384-4,880 median live bytes and all predictive digests
remain unchanged.

### Phase 2: Production CELT Encoder (Historical Slice Record)

> These slice notes record the original Go encoder development. Under the
> default `ModePolicyLibopus`, mode, bandwidth, rate-control, DTX and FEC
> decisions follow libopus as described under Test Status; the remaining
> `ModePolicyLegacy` limitations are listed at the end of this section.

#### Slice 2-1: VBR/CVBR Rate Control (Complete)
- **Status:** Complete
- Added `celt.RateMode` enum (`RateModeCBR`, `RateModeVBR`, `RateModeCVBR`).
- Implemented CVBR bit reservoir tracking (`vbrOffset`) across frames.
- Replaced target padding logic with proper target length constraints, avoiding desyncs.
- Plumbed `SetVBR` and `SetVBRConstraint` via top-level `Encoder`.
- Created comprehensive VBR packet size variance and roundtrip tests.

#### Slice 2-2: Multi-frame Packets (Complete)
- **Status:** Complete
- Added `packOpusFrames` (inverse of `splitOpusFrames`) and `encodeOpusFrameLength`
  (inverse of `parseOpusFrameLength`), building RFC 6716 §3.2 count code 0/1/2/3
  packets and choosing the most compact code (equal-size CBR → code 1 / 3-CBR;
  variable sizes → code 2 / 3-VBR).
- The top-level `Encoder` now packs multi-frame packets: a requested `frameSize`
  that is an exact 2..6× multiple of the 20 ms base is split into that many
  consecutive 20 ms CELT frames (resampler and CELT state stay continuous across
  chunks) and packed into one packet, enabling 40 ms / 60 ms output. The TOC
  per-frame config stays 20 ms; duration is expressed via the count code.
- Tests: `encodeOpusFrameLength`↔`parseOpusFrameLength` round-trip over 0..1275,
  `packOpusFrames`→`splitOpusFrames` identity across counts/size profiles, and
  end-to-end 40/60 ms encode→decode in both CBR and VBR.

#### Slice 2-3: VBR Shrink Wiring + Code-3 Padding (Complete)
- **Status:** Complete
- Wired the CELT VBR/CVBR path through `entcode.Encoder.Shrink` (shrinking the
  range coder to the activity-derived target before any symbols are written, so
  the coarse-energy and allocation decisions stay budget-symmetric with the
  decoder).
- Added top-level code-3 packet padding: `encodePaddingCount`,
  `packOpusFramesPadded`, and `(*Encoder).SetPacketPadding(n)`.
- Post-audit CELT/music Phase 1 adds libopus-style constrained-VBR damping to
  the activity-derived target. Quiet tonal streams no longer begin at one
  quarter of the nominal budget and recover only after several damaged frames;
  the existing reservoir keeps one-second byte totals unchanged. The permanent
  stereo-chords regression checks 24/32/48/64 kbps matched-byte quality,
  deterministic packets, libopus cross-decode, and per-packet final ranges.

#### Slice 2-4: Silence Detection / DTX (Complete)
- **Status:** Complete
- The CELT encoder now detects digital silence after analysis (summed SIG-domain
  band energy below a fixed threshold) and emits a minimal silence frame: only
  the logp-15 silence flag is written, mirroring the decoder's silence handling
  (it advances the tell to the packet end so all later symbol guards fail and
  forces the band energies to the -28 dB floor). The encoder updates its
  inter-frame predictor to the -28 floor and seeds the fold/final range from the
  range value right after the silence bit, keeping it bit-symmetric with the
  decoder's post-frame state.
- Silence-frame sizing: VBR/CVBR (and DTX) keep the minimal flushed packet
  (~2-3 bytes); plain CBR with DTX off pads silent frames to the full target so
  the constant-bitrate contract holds.
- Added `(*Encoder).SetDTX(bool)` / `DTX()` at both the CELT and top-level
  layers. With DTX enabled, silent frames are emitted as minimal packets even in
  CBR, and multi-frame packing switches to the variable-length path (silent and
  loud frames in one packet have different sizes).
- Tests: `TestCeltSilenceRoundTrip` (enc/dec final-range symmetry + silent
  reconstruction, mono+stereo), `TestCeltSilenceMinimalSize`,
  `TestCeltSilenceCBRPaddedSize`, `TestEncoderDTXSilencePackets`,
  `TestEncoderDTXOffCBRFixedSize`, `TestEncoderDTXMultiFrame`. 12/12 official
  vectors unchanged.

#### Slice 2-5a: Allocation Shaping (Complete)
- **Status:** Complete
- Replaced the CELT encoder's fixed baseline decisions (spread = NORMAL,
  dynalloc offsets = 0, alloc_trim = 5) with float ports of the libopus
  `celt_encoder.c` analysis functions (`internal/celt/celt_analysis.go`):
  - `spreadingDecision`: per-band tonality from the normalised spectrum with
    recursive averaging and hysteresis (uniform spread_weight simplification).
  - `dynallocAnalysis`: a masking "follower" over band log energies producing
    per-band boost counts; the internal 2/3-budget break is dropped because
    `dynallocEncode` already clamps the coded boost against the real range-coder
    budget and the per-band cap, symmetric with the decoder.
  - `allocTrimAnalysis`: trim index from spectral tilt plus, for stereo,
    low-frequency inter-channel correlation.
- These feed the existing symbol writers, so the decoder reads them unchanged;
  enc/dec final-range symmetry is preserved.
- Delay-aligned round-trip SNR improved (sine440 25.1→35.9, sine1k 22.7→38.9,
  sine4k 27.3→28.9, sine1k-stereo 26.8→34.7 dB); the
  `TestEncoderRoundTripAlignedSNR` thresholds were raised to 24..30 dB.
- 12/12 official vectors unchanged.

#### Slice 2-5b: Transient Detection + Short-Block MDCT + Anti-Collapse (Complete)
- **Status:** Complete
- Added a float port of libopus `transient_analysis` (`internal/celt/celt_analysis.go`,
  the `!FIXED_POINT` branch): a high-pass filter plus forward/backward leaky
  masking integrators produce a bitrate-normalised temporal noise-to-mask ratio
  (`mask_metric`) compared against the same `>200` threshold libopus uses. The
  signal scale cancels in the metric, so the encoder's ×32768 domain matches the
  threshold. The weak-transient and tone-detection refinements (low-bitrate
  hybrid only) are omitted.
- The CELT encoder now runs detection on the time-domain pre-emphasis buffers
  before the MDCT. On a detected transient it computes `M = 2^LM` interleaved
  `NBase`-point forward MDCTs (a new encoder `shortCeltMode`, the analysis
  counterpart of the decoder's transient synthesis) into the `coeff[b+i*M]`
  layout the decoder expects, instead of one long block. The `isTransient`
  symbol is coded as before; `tfEncode` already branches on it.
- Anti-collapse: the encoder tracks `consec_transient` and codes the
  anti-collapse bit as `consec_transient < 2` (libopus semantics), read
  pre-update and advanced at end of frame. The decoder applies anti-collapse
  using the PVQ collapse masks, unchanged.
- Verification: `TestTransientAnalysisDetection` (attack vs steady tone),
  `TestCLTMDCTShortBlockRoundtrip` (dsp short forward/backward pair reconstructs
  through chained overlap-add, 149 dB), and `TestCeltTransientRoundTrip` (every
  frame's final range matches across the transient↔steady boundary, and short
  blocks cut pre-echo ~1.8× vs forced long blocks on an impulse-in-silence).
- 12/12 official vectors unchanged; steady-sine aligned SNR unchanged (steady
  tones don't trigger detection).
- Later CELT slices added both per-band `tf_analysis` and the complexity≥8
  second long-block MDCT for `bandLogE2`.

#### Slice 2-5c: Stereo Decisions (intensity / dual_stereo) (Complete)
- **Status:** Complete
- Replaced the CELT encoder's fixed stereo parameters (intensity band = `end`,
  i.e. intensity stereo disabled, and `dual_stereo = false`) with float ports of
  the libopus stereo decisions (`internal/celt/celt_analysis.go`):
  - `stereoAnalysis` (libopus `bands.c stereo_analysis`): chooses dual stereo
    (independent L/R) vs joint mid/side from an L1-norm entropy proxy comparing
    the L/R and M/S representations over the low bands.
  - `hysteresisDecision` + `intensityThresholds`/`intensityHysteresis` (libopus
    `celt_encoder.c`): picks the intensity-stereo starting band from the
    equivalent bitrate in kbps, biased toward the previous frame's choice. The
    encoder keeps the previous value in a new `intensity` state field (zeroed by
    `Reset`, matching libopus `OPUS_RESET_STATE`).
- These feed `computeAllocationEncode`, which writes both into the stream; the
  decoder reads them unchanged, so enc/dec final-range symmetry is preserved (any
  in-range choice round-trips). At the default 64 kbps stereo the intensity band
  resolves to 15, so the high bands switch to single-channel coding.
- Delay-aligned stereo SNR is unchanged-to-slightly-better (sine1k-stereo
  34.7→35.3 dB); the tone sits below the intensity band so the freed high-band
  bits don't cost quality.
- Verification: `TestStereoAnalysisDecision` (L==R → mid/side, decorrelated →
  dual), `TestIntensityHysteresis` (64 kbps → band 15, sticky near the
  boundary), and `TestCeltStereoDecisionRoundTrip` (correlated/anti-correlated/
  decorrelated stereo all decode with matching final range).
- 12/12 official vectors unchanged; `go build/vet/test ./...` green.
- Later CELT slices completed per-band `tf_analysis` and the complexity≥8
  second long-block MDCT for `bandLogE2`.

#### Slice 2-6: Bandwidth Selection (Phase 4 lite) (Complete)
- **Status:** Complete
- The CELT encoder gained a configurable coded-band count (`(*celt.Encoder).SetEndBand`),
  so it can code NB (13 bands), WB (17), SWB (19), or FB (21) instead of always
  fullband. The value must match the band count the decoder derives from the
  packet's TOC config; `endBand` is a config field, not cleared by `Reset`.
- The top-level encoder selects the coded bandwidth per frame from the input
  sample rate's Nyquist limit, a coarse bitrate ceiling, and the explicit
  bandwidth settings, then sets the CELT end-band and emits the matching TOC
  config (CELT-only NB/WB/SWB/FB, 20 ms). Selection is config-driven (not
  signal-driven), so all frames in a multi-frame packet share one config.
  - Nyquist mapping: 8 kHz → NB, 12/16 kHz → WB (CELT has no medium band, so
    12 kHz rounds up to WB rather than dropping 4–6 kHz), 24 kHz → SWB, 48 kHz → FB.
  - Bitrate ceiling (heuristic, conservative; default 64 kbps stays FB):
    <16 kbps → NB, <28 → WB, <44 → SWB, else FB.
- New public API: `SetMaxBandwidth(bw)` (caps automatic selection only),
  `SetBandwidth(bw)` (forces a bandwidth, still clamped to Nyquist;
  `BandwidthAuto` returns to auto), and `Bandwidth()` (reports the current
  config-driven choice). A new `BandwidthAuto` constant was added.
- Verification: `TestBandwidthSelection` (Nyquist/cap/force/bitrate logic),
  `TestBandwidthRoundTrip` (each forced bandwidth emits the right config and
  decodes a 1 kHz tone back: NB 47, WB 45, SWB 40, FB 39 dB aligned SNR),
  `TestTOCByteMultiRate` (updated: each input rate emits its Nyquist bandwidth),
  and the libopus cross-check `TestCGOEncodeRefBandwidth` (libopus decodes every
  bandwidth-limited stream: NB 46.7, WB 44.8, SWB 39.7, FB 39.0 dB).
- 12/12 official vectors unchanged; `go build/vet/test ./...` green.

#### Post-2-6: Signal-driven bandwidth, signal hints, and review fixes (Complete)
- **Status:** Complete
- Automatic bandwidth selection now narrows the config-driven ceiling using a
  signal-content detector (`bandwidth_detect.go`): input PCM is downmixed,
  Hann-windowed, FFT analysed, and mapped to NB/WB/SWB/FB by the highest active
  bin above a -50 dB relative threshold. Narrowing uses hysteresis and never
  widens beyond sample-rate/bitrate/manual caps.
- `ApplicationVOIP` and `SignalVoice` use voice-oriented bitrate thresholds;
  `ApplicationAudio`, `ApplicationRestrictedLowDelay`, and `SignalMusic` use
  music/general thresholds. Public `SetSignalType` / `SignalType` expose this
  content hint independently of `SetApplication`. The requested signal state
  defaults to `SignalAuto`; only Auto derives its effective internal hint from
  the application, while explicit Voice/Music survives application changes,
  short-frame encoder selection, forced mono, and reset.
- The same automatic bandwidth narrowing is applied before hybrid selection, so
  low-bandwidth 24/48 kHz voice input does not enter hybrid solely because the
  sample rate and target bitrate would otherwise allow it. Hybrid selection
  preserves the config-driven SWB/FB bandwidth for spectrally sparse
  tonal/harmonic voice, preventing steady voiced frames from falling to NB
  CELT-only merely because their highest harmonic is below 4 kHz; dense
  low-bandwidth signals still narrow and fall back to CELT-only.
- Mode-selection precedence now matches the public bandwidth controls:
  `SetBandwidth` is an explicit force and is not further restricted by a
  previously configured `SetMaxBandwidth` cap; the max cap applies only after
  returning to `BandwidthAuto`.
- Public getters were added for encoder bitrate, complexity, VBR state, and
  application mode.
- v1.1.1 fixed library-review issues: stereo CELT/hybrid packets can be decoded
  by mono decoders by using stereo CELT state and downmixing after decode; encode
  and decode paths enforce the Opus 120 ms packet duration limit; `Decode`
  returns `ErrBufferTooSmall` instead of silently truncating; `GetLastPacketDuration`
  reports the actual decoded duration; mono SILK multi-frame LBRR side flags are
  consumed to keep the range decoder aligned; CELT reset clears the final-range
  folding seed; low-budget transient fallback recomputes long-block coefficients;
  and raw-only entropy `EncodeBits` flushes correctly.

Encoder limitations of `ModePolicyLegacy` (under the default
`ModePolicyLibopus` the mode, bandwidth, rate control, DTX and FEC follow
libopus and the packets are byte-identical in the tested configurations; see
the libopus-policy notes under Test Status):

- Under `ModePolicyLegacy`, `application` and `SignalType` drive heuristics
  that select the limited low-bitrate SILK-only path, including stereo and
  24/48 kHz input downsampled to WB SILK, and the original high-bitrate 24/48
  kHz hybrid voice path.
- Under `ModePolicyLegacy`, VBR/CVBR affects CELT target sizing and
  non-redundant hybrid packet sizing, but broader SILK/hybrid rate control
  remains simplified rather than libopus-equivalent full mode/rate control.
- Under `ModePolicyLegacy`, SILK-only and hybrid selection remains the limited
  historical path rather than libopus's mode selection; `ModePolicyLibopus`
  follows libopus.
- Under `ModePolicyLegacy` the packets are not bit-exact with libopus (the
  CELT, SILK and hybrid layers are the ported libopus code, but the Go policy
  chooses different modes, bandwidths and rates).
- Both float32 and float64 PCM encoding APIs are available.

### Decoder

Implemented public entry points:

- `NewDecoder(sampleRate, channels int) (*Decoder, error)`
- `(*Decoder).Decode(data []byte, pcm []int16) (int, error)`
- `(*Decoder).Decode24(data []byte, pcm []int32) (int, error)`
- `(*Decoder).DecodeFloat(data []byte) ([]float64, error)`
- `(*Decoder).DecodeFloat32(data []byte) ([]float32, error)`
- `(*Decoder).DecodePLC(pcm []int16, frameSize int) (int, error)`
- `(*Decoder).DecodePLC24(pcm []int32, frameSize int) (int, error)`
- `(*Decoder).DecodePLCFloat(frameSize int) ([]float64, error)`
- `(*Decoder).DecodePLCFloat32(frameSize int) ([]float32, error)`
- `(*Decoder).DecodeFEC(data []byte, pcm []int16) (int, error)`
- `(*Decoder).DecodeFECWithDuration(data []byte, pcm []int16, frameSize int) (int, error)`
- `(*Decoder).DecodeFEC24(data []byte, pcm []int32, frameSize int) (int, error)`
- `(*Decoder).DecodeFECFloat(data []byte, frameSize int) ([]float64, error)`
- `(*Decoder).DecodeFECFloat32(data []byte, frameSize int) ([]float32, error)`
- `(*Decoder).Reset() error`
- `(*Decoder).GetLastPacketDuration() int`
- `(*Decoder).Bandwidth() int` / `(*Decoder).GetBandwidth() int`
- `(*Decoder).Pitch() int` (output-rate samples) /
  `(*Decoder).Pitch48kHz() int` (`OPUS_GET_PITCH`, 48 kHz samples)
- `(*Decoder).SetPhaseInversionDisabled(bool)` /
  `(*Decoder).PhaseInversionDisabled() bool`

Accepted sample rates are `8000`, `12000`, `16000`, `24000`, and `48000`.
Accepted channel counts are mono and stereo.

The decoder keeps one SILK decoder for each of 8/12/16 kHz and mono/stereo; the
10/20 ms frame duration is switched in place. SILK decoders and CELT decoders
(4 bandwidth groups, 4 frame durations) are created on first use. CELT output below 48 kHz
is decimated inside the CELT decoder, as libopus's `st->downsample` does.

`DecodeFloat` parses the Opus TOC byte. Configs `< 16` go through the SILK or
hybrid path; configs `>= 16` go through the CELT-only path. CELT count codes
`0`, `1`, `2`, and `3` are split into per-frame payloads. SILK 40/60 ms TOC
configs decode multiple 20 ms SILK subframes from each Opus frame stream.
Packets whose decoded duration exceeds 120 ms are rejected as invalid.

Current decoder behavior and limitations:

- All single-stream and multistream int16 decode, PLC, and FEC entry points use
  the floating-point libopus `FLOAT2INT16` conversion order: float32 scaling by
  32768, saturation to the int16 domain, then nearest-even rounding.
- Since 2026-09-30 the single-stream decoder's int16 PCM is sample-exact
  against libopus 1.6.1's plain-C float decoder on all 12 official vectors at
  48 kHz stereo and mono, 24 kHz stereo, 16 kHz mono and 8 kHz stereo output
  (`TestDecoderVectorOracle`, opus_demo's decode loop in the encoder oracle's
  `--dec-bit` mode). This covers the libopus `opus_decode_frame` mode-switch
  logic (CELT reset rule, 5 ms transition concealment and fade, SILK reset
  after CELT, hybrid-to-SILK CELT fade-out, redundancy ordering, per-frame
  `prev_mode`/`prev_redundancy`), CELT `C`/`CC` stream-versus-output channels,
  `st->downsample`, the single SILK decoder state carried across internal
  rate changes (`silk_decoder_set_fs`), `sStereo.sMid`, the side-channel init
  on mono-to-stereo switches, and mid-only PLC.
- `DecodePLC` supports CELT-only, SILK-only, and hybrid streams. Before the
  first successful packet and after reset it returns zero concealment, matching
  libopus. The requested duration may be any positive 2.5 ms multiple; the
  multistream and projection decoders conceal at most 120 ms per call, as
  libopus does. Hybrid concealment sums the independently concealed SILK low band and
  CELT high band through the normal resampler/channel paths. Successful PLC sets
  `FinalRange` to zero. SILK PLC is a port of libopus `silk/PLC.c`,
  `silk/CNG.c`, and the post-loss paths of `silk/decode_frame.c`,
  `silk/decode_parameters.c`, and `silk/decode_core.c`; concealed frames,
  comfort noise, the post-loss bandwidth expansion and LTP smoothing, and the
  glue fade-in are sample-exact against libopus 1.6.1 at the SILK internal rate
  (`TestCGOSILKPLCExact`, `TestCGOSILKFECGapExact`,
  `TestCGOSILKOneBytePayloadExact`). CELT PLC is a port of libopus
  `celt_decode_lost` (pitch-based and noise concealment, `prefilter_and_fold`,
  the loss-duration and background-energy state), and the public PLC output
  for CELT, SILK and hybrid streams with loss masks is sample-exact against
  libopus (`TestDecoderPLCOracle`). Frames of at most one byte (DTX packets,
  libopus's "PLC frames") are concealed in the previous mode, which stays the
  mode later concealment and mode switches continue from, whatever the TOC
  says; streams mixing them with SILK, hybrid and CELT packets decode
  sample-exact (`TestDecoderShortFrameOracle`).
  A SILK payload of at most one byte is treated as a lost frame and concealed,
  reporting a zero final range, exactly as `opus_decode_frame` does; the
  encoder reports zero for such frames too. A SILK-only or hybrid packet ending in trailing
  SILK-to-CELT redundancy marks the next loss for CELT-only concealment,
  matching libopus' independent `prev_redundancy` state; FEC eligibility
  continues to use the last received packet's framing mode.
- `DecodeFECWithDuration` takes the exact missing duration. It decodes LBRR from
  only the first Opus frame in a SILK-only or hybrid carrier, prefixes PLC when
  the loss is longer than that frame, and falls back to PLC when FEC cannot be
  present. Packed count-code 1/2/3 carriers are supported. The original
  `DecodeFEC` remains a compatibility wrapper that infers the missing duration
  from the carrier's total duration and retains its CELT-only error contract.
  FEC decoding is transactional: a returned error leaves decoder state and the
  caller's destination unchanged.
- `PacketHasLBRR` follows libopus helper semantics for packed packets and
  inspects only the first Opus frame, which is the only frame recoverable by the
  FEC API.
- PLC and explicit-duration FEC expose int16, signed-24-bit-in-int32, float32,
  and float64 variants. Multistream exposes the same variants and duration
  contract; surround inherits them from `MultistreamDecoder`.
- Both float32 and float64 PCM decoding APIs are available.
- `GetLastPacketDuration` reports the duration in output samples per channel of
  the last successfully decoded packet; before any decode it reports the default
  20 ms duration for the decoder sample rate.
- `Bandwidth`/`GetBandwidth` reports the bandwidth of the last successfully
  decoded packet and returns `BandwidthAuto` before decode or after reset.
- The decoder passes all 12 official RFC 8251 vectors (RMSE < 0.001). The
  separate cgo/libopus reference comparison (`TestCGORef`, `go test -tags opusref`)
  also passes all 12 vectors against libopus 1.6.1 (overall RMSE < 0.001).

## Internal Packages

### `internal`

`internal/opus_framing.go` contains TOC parsing and generation helpers:

- `ParseTOC`
- `ParseTOCConfig`
- `BandwidthForRate`
- `GenerateTOCExt`
- legacy `GenerateTOC` for CELT-only fullband 20 ms packets

The config mapping follows RFC 6716 Table 2 for SILK-only, hybrid, and
CELT-only modes.

### `internal/entcode`

The entropy coder implements libopus-style range encoder/decoder state:

- ICDF symbol coding
- `DecodeBitLogp` / `EncodeBitLogp`
- `DecodeUint` / `EncodeUint`
- decoder-side raw bits from the end of packet via `DecodeBits`
- Laplace roundtrip helpers

As of the encoder Phase 0 work, `EncodeBits` is a true end-of-packet raw-bit
writer (ported from libopus `ec_enc_bits`/`ec_enc_done`): raw bits accumulate in
an end-window and are flushed LSB-first to the tail of the packet, symmetric with
the decoder's `DecodeBits`. `Bytes()` assembles the forward range bytes, a zeroed
gap, and the raw tail at the absolute end; it still returns the minimal front
buffer when no raw bits are used. `Tell()` now counts raw bits (matching
`ec_tell`'s `nbits_total`). Round-trip guards: `TestEncodeBitsRawRoundtrip`,
`TestEncodeBitsRawOnlyRoundtrip`, and `TestEncodeUintLargeFtRoundtrip` (the
`ec_enc_uint` ftb>UintBits split path).

### `internal/dsp`

DSP support includes:

- complex arithmetic and vector helpers
- radix-2 FFT/IFFT plus `FFTConfig`
- `AnyFFT`/`AnyIFFT` helpers for arbitrary lengths
- real FFT wrappers
- MDCT/IMDCT and overlap-add helpers
- CELT-oriented IMDCT mode in `mdct_celt.go`
- Hann, Hamming, Blackman, sine, and Vorbis windows

### `internal/kernels`

Vectorised inner loops with pure Go references. Each accelerated kernel must
return the same bits as its reference for every input other than NaN
payloads, so packets, final ranges and decoded PCM do not depend on the CPU
or the build. On amd64 (without the `purego` tag):

- `PitchXcorr32` (CELT pitch search, PLC and LPC autocorrelation) gives each
  lag its own SSE or AVX lane, with MULPS/ADDPS and no FMA. AVX is chosen
  at init from CPUID and XCR0.
- `FIR8Interp` (the SILK IIR/FIR resampler's 8-tap interpolation) uses SSE2
  PMADDWD and AVX2 periodic kernels on amd64, and NEON (including periodic
  48 kHz upsampling kernels) on arm64; the int32 sums wrap like the scalar code.
- `WarpedAR4`, `LPC4` and `NSQCand4` (the SILK delayed-decision
  quantizer, two or more states) run the warped AR noise-shaping filter, the
  short-term prediction and the residual/candidate step for all states at
  once, one state per lane, with SSE4.1 and branches as lane masks. Without
  SSE4.1 the quantizer's per-state loop fills the same per-sample candidate
  arrays.
- `FFTRadix3/4/5` (the static-mode KISS FFT stages with m > 1) and
  `IMDCTPreRotate`/`IMDCTPostRotate` (the backward MDCT rotations) run four
  butterflies or rotations per pass with SSE, real and imaginary parts in
  separate registers and the scalar operation order in each lane.
- `CombConst` and `CombOverlap` (the decoder's comb post-filter) filter
  four consecutive samples per pass on a float32 copy of the reachable
  history and the frame; the filter's period of at least 15 keeps each
  block's reads behind it. Builds without SSE keep the scalar filter.
- `Float32ToInt16` (the int16 `Decode` output) scales, clamps with
  MAXPS/MINPS (whose NaN rule matches the scalar clamp) and rounds half to
  even with CVTPS2DQ; it is checked against the reference for all 2^32
  float32 inputs.
- `LPCAnalysisFilter` (silk_LPC_analysis_filter: decoder LTP rewhitening,
  PLC and the encoder's NSQ) computes four outputs per pass with SSE2
  PMADDWD over 16 taps (zero-padded for order 10); the int16 products are
  exact and the int32 sum wraps, so the term order is free.

- CELT encoder: `PVQSearch` (load, greedy pulse search, signed pulses),
  `MDCTPreRotate`/`MDCTPostRotate`, `FFTFirst4`/`FFTRadix2`, `CountBelow`
  (spreading decision), `HalfBand2`/`FIRInPlace32` (pitch downsampling) and
  the tonality analysis (`TonalPhase`, `TonalEnergy`, `GemmAccum`,
  `DownmixClamp`). The pulse search divides instead of cross-multiplying and
  hands every near tie to the scalar step, which decides as libopus does.
- SILK encoder: `NSQDelDec` (AVX2, NEON) runs the whole delayed-decision
  sample loop. Both hand the rest of a subframe back to the Go loop when a
  filter state or `Diff_Q14` nears the range where int32 arithmetic would wrap;
  `NLSFSearch`, `LagProducts`, `LagProducts64`, `LPCResidual32`,
  `LTPResidual32`, `DecimateFold`, `PolyQ16` and `Burg` cover the analysis,
  `InnerProductF32`, `EnergyF32`, `NLSFVQErrors` and `VQWMatScores` its sums
  and codebook searches, and `BiquadMono` the mono input filter.
  `ResamplerAR2`, `LPCInversePredGainQ12`, `ShapeLPC4` and `ShapeWindow4` (the
  shaping filters of four subframes at once) and `Float64sToInt16s` have a
  kernel on arm64 only.
- CELT decoder and output: `Haar`, `StereoMerge`, `Scale`, `ScaleInt32`,
  `TDACWindow`, `Int16ToFloat32`, `InterleaveInt16` and `WithinUnit`.
- PVQ band order and codebook search: `Deinterleave` (amd64 SSE2 and arm64
  NEON) and `Interleave` (amd64 SSE2 for stride 2 and strides divisible
  by 4; generic loop on arm64 and other builds) transpose rows of a block,
  and `CWRSI` (amd64 SSE2 and arm64 NEON) searches a codebook row. The
  `internal/celt` decoder reads `pvqV` from the dense PVQ tables and
  unpacks small quad bands without a kernel call.
- `MaxAbs64` and `EnergyEstimate64` serve the input checks, `DotEstimate32`
  and `StereoAbsEstimate` the CELT encoder's decisions. The last bits of the
  three estimates depend on the build; callers only use them to rule out
  cases that then need no exact sum.
- CELT encoder input (amd64 only): `PreEmphasis`, `PreEmphasisStereo`,
  `DCRejectStereo`, `BiquadStereo`, `StereoEnergies`, `Gain64`, `MDCTFold`
  and `TransientForward`.
- SILK: `ScaleQ16`, `ScaleInt16Q16`, and in the decoder `LPCSynth`,
  `LTPSynth`, `GainToInt16`, `SilkExcitation`, `StereoMSToLR`, `Up2HQ` and
  `Up2HQ2` have both amd64 (AVX/AVX2) and arm64 (NEON / integer assembly)
  versions; `NSQPlain` (the quantizer of complexity 0 and 1) is amd64 only.
- CELT decoder, amd64 only: `Deemphasis2` filters four segments of a stereo
  frame at once and repeats those whose guessed start state was not exact;
  `Exp2s` serves the band energies, `FIR24` and `IIR24` the loss
  concealment.

On arm64 built with Go 1.27 or later (the module's toolchain), the
kernels have NEON versions with the same contract, apart from those marked
amd64 only, `DotEstimate32`, `StereoAbsEstimate`, `DownmixClamp`, `MaxAbs64`, `EnergyEstimate64` and the load and store of
`PVQSearch`; arm64 with Go 1.24 to
1.26, other architectures and `-tags purego` builds use the references. The
SILK decoder's short-term prediction (`silkLPCPredictQ10`) sums its
older taps as a tree and adds the newest last, on every architecture;
the int32 sum wraps, so this is exact. Kernel
tests compare every path (AVX, SSE, fallback) against the reference,
including subnormals, infinities and int16 overflow; `FuzzKernelsFloat` and
`FuzzKernelsFixed` run nightly on amd64 and arm64, and the opusref workflow
compares against a plain-C libopus 1.6.1 build on both architectures. The design and the
remaining candidates are in `.claude/specs/simd-kernels-v2.md`.

### `internal/resampler`

The resampler accepts the five Opus rates and mono/stereo audio. It uses
generated filter coefficients, Kaiser-window helpers, per-channel processing,
and state reset support. Tests cover identity conversion, upsampling,
downsampling, stereo handling, roundtrips for all Opus rates, and all rate
pairs.

### `internal/celt`

The CELT package contains the most active Opus parity work:

- mode and band configuration for 48 kHz CELT bands
- coarse energy quantization/unquantization
- rate allocation using libopus allocation tables
- PVQ/CWRS decoding and related libopus parity tests
- time-frequency decode, dynamic allocation, fine energy, anti-collapse, and
  post-filter paths in the decoder
- transient detection, pitch analysis, stereo helpers, and a simplified encoder

The decoder tracks energy history, log-energy history, overlap state,
post-filter state, preemphasis memory, and `lastFinalRange` for reference
comparison. The public Opus decoder copies CELT state between its
decoder variants so one logical stream can switch frame size, bandwidth, or
channel layout.

The CELT encoder performs MDCT analysis, transient/patch-transient decisions,
TF analysis, band energy computation, coarse energy coding, bit allocation,
dynamic allocation, stereo/intensity decisions, anti-collapse, final fine energy,
and PVQ encoding. It emits standard CELT-only Opus packets, is cross-checked
against libopus decoding, and is byte-identical to the plain-C libopus 1.6.1
encoder in the `ModePolicyLibopus` configurations listed under Test Status.

### `internal/silk`

> The narrative below records the chronological porting history of the
> internal SILK encoder. Statements such as "not yet", "homebrew" or
> "simplified" describe their dated checkpoint; under the default
> `ModePolicyLibopus`, the public encoder follows libopus 1.6.1's SILK and
> hybrid policy as recorded under Test Status.

The SILK package contains:

- SILK decoder state for 8/12/16/24 kHz construction
- 10 ms and 20 ms decoder construction
- NLSF codebooks and NLSF-to-LPC conversion
- gain, pitch, LTP, pulse, shell, and stereo helper tables
- LPC, pitch, NLSF, gain, and VAD helpers
- SILK Encoder slice 1/2/3/4/5 foundation: the internal encoder can create 10 ms or
  20 ms mono range streams with the decoder-compatible SILK ordering (all VAD
  flags, LBRR flag, then per-frame type/gain/NLSF/interp/seed/pulse symbols)
  and can pack multiple SILK frames into one shared range stream. Slice 2
  replaced the zero-excitation placeholder with structurally correct SILK
  pulse coding: rate-level selection, per-shell-block pulse counts, shell split
  symbols, LSB support, and sign coding now round-trip through the decoder
  trace with non-zero decoded excitation. Slice 3 started voiced analysis:
  active frames can be classified as voiced using normalized pitch correlation,
  encode absolute pitch lag, flat pitch contour, LTP codebook gains, and LTP
  scale in the decoder-compatible order, and drive pulse coding from a
  short-term/LTP residual rather than raw samples. Slice 4 replaced the fixed
  NLSF payload with input-adaptive stage-1 selection and bounded stage-2
  residual indices, chosen by decoder-compatible LPC residual energy and
  verified by range encode/decode trace symmetry. Slice 5 adds the first simple
  NSQ/residual-quantization body: gain coding now returns the decoder-visible
  subframe gain indices, and LPC/LTP residual samples are quantized into SILK
  pulses using the same gain scale, quantization offset, seed sign flip, and
  LSB-capable shell path that the decoder consumes. Slice 9 replaces the public
  encode path's residual-only pulse choice with a first closed-loop NSQ-style
  synthesis search: the encoder now carries LPC/LTP synthesis state, mirrors the
  decoder's gain, seed, LPC, LTP, quantization-offset, and gain-adjustment
  semantics while selecting pulses, and feeds output error forward as a simple
  noise-shaping term. This is still not a full libopus delayed-decision NSQ, and
  the analysis remains intentionally simple: no LPC-to-NLSF root solve and no
  full rate-controlled SILK NSQ.
- SILK Encoder slice 6 wires that internal mono encoder into the public Opus
  encoder for low-bitrate VOIP/voice packets at 8/12/16 kHz. It packs one shared
  SILK range stream for 20/40/60 ms single-Opus-frame packets and uses standard
  Opus frame packing for longer supported durations; stereo uses 20 ms streams
  for public durations of 60 ms and above to stay within the Opus per-frame
  payload-size limit. Slice 7 added libopus
  decoder cross-checks for the public mono SILK encode path and fixed the
  packetization so libopus accepts those packets. Slice 11 adds 24/48 kHz voice
  input downsampling to a 16 kHz WB SILK layer, Slice 12 adds conservative
  stereo SILK mid/side packet writing, and Q6 replaces its original zero
  predictors with adaptive low/high-band least-squares predictors. The
  predictors use the libopus SILK quantization table and joint index coding,
  and the side encoder receives the prediction residual. Slice 13 adds the
  first public hybrid mode for high-bitrate 24/48 kHz voice. The public
  integration is still intentionally narrow. Slice 8 adds
  deterministic quality/regression baselines for
  the internal mono SILK encoder and the public SILK-only path, covering silence,
  unvoiced/noise-like input, steady voiced tones, speech-like harmonics, and
  onset frames. The public SILK-only baseline also covers stereo 16 kHz and
  48 kHz voice paths with channel-level SNR, L/R RMS, mid/side RMS, and
  correlation guards. The tests log packet size, decoded energy, peak, clipping
  count, aligned SNR/RMSE, and pitch continuity where useful, while guarding
  against silence regressions, dead output, energy runaway, duration errors,
  side-channel collapse, and severe quality drops. Slice 10 hardens the public
  mode/rate boundary with tests for
  the original 40 kbps mono SILK limit, application and signal hints, pre-Slice-11/12
  channel/input-rate exclusions, forced/max bandwidth interaction, and
  VBR/DTX/padding interaction. The public SILK-only integration now also pads
  undersized CBR streams to the nominal bitrate target while leaving VBR/CVBR
  and DTX-silence streams compact. Q1a of the quality phase has started the
  LPC/NLSF fidelity work: the encoder builds a windowed LPC spectral-envelope
  NLSF target, uses libopus NLSF codebook weights to rank stage-1 candidates,
  seeds encodable residual indices from that target, and then keeps the selected
  candidate on the decoder-compatible reconstruction path with a spectral
  peak-gain guard around the current simple NSQ. This is an incremental quality
  slice, not a full libopus-equivalent `silk_find_LPC_FLP` / `silk_A2NLSF` /
  `silk_NLSF_encode` port, and active NLSF interpolation is still deferred. Q5a
  has started gain/rate-control work for unvoiced SILK frames: the encoder
  snapshots frame synthesis state, tries candidate gain boosts and NSQ
  pulse-rate penalties against a flushed range-byte estimate, and selects the
  first non-collapsing plan that fits or best approaches the 20 ms bitrate
  target. Q5b tightened that loop by removing the over-large gain-boost
  candidate that collapsed unvoiced noise energy, relaxing the activity floor
  enough for compact non-collapsed plans, and rejecting candidates whose
  synthesized frame RMS is far below the input. This bounds the unvoiced-noise
  byte blowup while leaving the voiced path to the Step 4 SNR/gain pipeline. Q5c
  keeps public SILK-only digital-silence streams minimal even in CBR mode by
  emitting the one-byte SILK silence payload instead of padding them to the
  nominal packet size; explicit packet padding still applies when requested.
  Voiced mono SILK-only frames now use the SNR-derived gains as a VBR target:
  the encoder tries the natural trellis NSQ result once, keeps it when it fits
  the per-frame byte ceiling, and only falls back to the budget-search clamp on
  overflow. This natural-size path is enabled only when the public encoder is in
  VBR or constrained-VBR mode. Plain CBR keeps every active mono SILK-only
  stream at the nominal packet size (for example, 61 bytes including the TOC
  for 20 ms at 24 kbps); silence remains minimal. The top-level encoder now
  passes its rate-mode contract explicitly into the SILK encoder instead of
  allowing voiced content to bypass CBR padding. The `silk_control_SNR` table
  is still copied from libopus, but the
  voiced SNR-target VBR path now backs the effective target down at 24 kbps and
  below before `gain_mult`/`process_gains` (22.5 dB for NB, 20 dB for MB/WB)
  because the simplified voiced trellis/NSQ lands well above libopus's
  steady-tone operating point at the raw table values; short-lag voiced frames
  use rate-specific backoff. The former NB-only 30 dB backoff and 64x
  pulse-rate penalty were removed because they reduced the 8 kHz onset target
  to 0 dB and dominated the onset quality loss; NB short-lag frames now use the
  normal 22.5 dB NB backoff and unscaled trellis rate weight.
  `OPUS_SILK_RC_SNR=0` restores the previous
  budget-fitting/padding behaviour for A/B comparisons; unvoiced, silence,
  stereo, and hybrid paths keep their previous rate-control behaviour. Stereo
  voiced SILK-only and hybrid frames now also use delayed-decision trellis NSQ.
  Stereo components retain budget-based rate control and neutral
  component-domain spectral shaping. Flushed stereo trellis streams are not
  zero-extended because those bytes alter libopus's tail-symbol decode; CBR
  fill for multi-frame packets instead uses Opus code-3 packet padding, which
  leaves the entropy stream unchanged. Single-frame packets retain compact
  code-0 framing. A cgo
  final-range regression verifies encoder/libopus entropy-state agreement
  across consecutive stereo and hybrid voiced packets. Hybrid trellis initially
  exposed a decoder-side RMS divergence even though the entropy final range
  matched libopus: the fixed-point NLSF-to-LPC port omitted libopus's final
  inverse-prediction-gain stability check and iterative bandwidth expansion.
  That stabilization is now ported, including the exact chirp update. Q3a/Q4a
  started the shaping/NSQ handoff by computing per-subframe shaping controls
  (feedback, spectral tilt, LF/HF shaping, voiced harmonic shaping, and a
  Lambda-style pulse penalty scale) and feeding them into the delayed-decision
  NSQ. The NSQ now mirrors libopus' fixed-point delayed-decision structure,
  including two candidate levels per state, delayed winner selection, seed
  propagation, cross-subframe delayed writes, NLSF-interpolation LPC-set
  switching, re-whitening at the interpolation boundary, and full-Q16 gain
  scaling for the boundary tail flush. This is still not a complete
  libopus-equivalent `silk_prefilter_FLP` / encoder mode-control port. Q2
  (`internal/silk/pitch_flp.go`) replaces the
  former home-brew single-lag full-frame autocorrelation with a faithful float
  port of `silk_find_pitch_lags_FLP` + `silk_pitch_analysis_core_FLP`: an
  LPC-residual whitening front end feeds a three-stage hierarchical search
  (4 kHz coarse correlation, 8 kHz stage-2 lag codebook, original-rate stage-3
  pitch contour) using the fixed-point `down2`/`down2_3` decimators and the
  stage-2/3 lag codebooks. The voiced path now encodes the real absolute lag
  index and pitch contour index (no longer a flat contour) and reconstructs the
  per-subframe lags from the encoded indices so the NSQ uses the same lags the
  decoder will. This is the pitch slice only; LTP-gain quantization and voiced
  rate control remain simplified, so voiced/onset packets still spend more bytes
  than libopus. `silk_VAD_GetSA_Q8` is now ported for encoder analysis as a
  four-band SILK VAD state feeding speech activity, input tilt, and input
  quality into pitch and noise-shape analysis, while the older homebrew VAD is
  still used for the bitstream VAD flag decision. Its live-onset decision
  bypasses the five-frame majority-vote attack delay for mono and single-frame
  stereo mid/side components, so initial harmonic stereo frames reach pitch
  analysis. The noise-shape FLP path now consumes speech activity and low-band
  input-quality values through the same Q8/Q15 boundaries used by libopus and
  applies the low-activity SNR reduction only in VBR/CVBR mode. Multi-frame
  stereo streams retain smoothed flags to preserve their shared
  conditional-gain entropy context. The homebrew NSQ used by
  inactive/unvoiced frames now hands its reconstructed LPC, LTP, gain, and lag
  state to the delayed-decision trellis before a voiced frame. This keeps
  encoder and decoder synthesis aligned across unvoiced-to-voiced transitions;
  the 8/12 kHz speech-harmonic alignment-scale regression is covered by
  sample-level state and public quality guards. The libopus A/B harness now
  compares constrained VBR on both encoders, forces the matched-bitrate
  libopus run to the same SILK bandwidth as the Go packet, and reports an
  explicit RMS loudness difference in dB. On the speech-harmonic fixture the
  matched loudness differences are within 0.75 dB at 8/12/16 kHz; the former
  approximately 0.57 alignment scale is no longer present.
SILK encoding supports standards-compliant one-packet-delayed LBRR/in-band FEC
when `SetInbandFEC(true)` is combined with a non-zero `SetPacketLossPerc`.
Mono, stereo mid/side, and hybrid SILK layers buffer redundant channel bodies,
write the per-channel 1/2/3-frame flag grammar before regular frames, and keep
normal decode entropy alignment. A digital-silence packet carries compatible
pending LBRR before returning to the minimal silence shortcut, while a duration
change expires pending data that cannot be represented by the new frame-count
grammar. `DecodeFEC` reconstructs SILK-only and hybrid
packets; hybrid recovery uses the redundant SILK low band because LBRR does not
carry a separate CELT high-band copy. Stereo LBRR is written and decoded in the
libopus frame-major order: stereo predictor and optional mid-only flag, then
mid and side redundant bodies for each frame. The normal stereo decode path
also consumes those pending LBRR bodies in frame-major order, so the regular
frame state remains aligned before a later `DecodeFEC` call. The opusref quality
guard now requires at least 20 dB aligned SNR for mono hybrid, stereo SILK, and
stereo hybrid FEC recovery, with per-channel measurements and a subsequent
normal-decode continuity check. The mono 20/40/60 ms Go-vs-libopus FEC floor is
still at least 6 dB; the 60 ms case improved from 1.72 to 8.43 dB after the SILK
PLC fallback began preserving LPC history and using the previous pitch/LTP
history for missing LBRR slots. On the deterministic fixture, stereo SILK
measures 35.95 dB and stereo hybrid measures 28.68 dB. FEC after-state
continuity is guarded at 10 dB for the tested stereo/hybrid cases.

The public Opus decoder instantiates SILK decoders for 8/12/16 kHz packet
rates. Hybrid configs (12-15) are fully reconstructed in `opus.go`: a single
range decoder runs SILK, the hybrid redundancy header, then the CELT high band,
and the two outputs are resampled and time-domain summed. Both redundancy
directions are handled: trailing SILK→CELT frames crossfade the packet tail and
seed subsequent CELT state, while leading CELT→SILK/hybrid frames replace the
first 2.5 ms and crossfade into the new mode over the next 2.5 ms.
SILK-only transition redundancy follows libopus' implicit syntax: if enough
bits remain after SILK, the next bit is the direction rather than a presence
flag, every remaining byte belongs to the 5 ms CELT frame, and its final range
is XORed with the main range. Encoder CBR fill uses RFC code-3 packet padding
outside the SILK frame so padding cannot be misread as transition redundancy.

## Test Status

Release-preparation documentation review on 2026-07-19 used merged `main`
commit `151d707`. Its hosted Test, `opusref`, Bench, and Race workflows all
completed successfully. This records the pre-release-doc baseline; the exact
`v1.4.0` release commit is qualified separately by the release checklist.

Commands checked:

```bash
go vet ./...
go test -count=1 ./...
go test -count=1 -tags opusref ./...
```

Bit-exact convergence verification on 2026-09-15 (encoder): on injected
inputs the SILK VAD (`TestSILKVADOracle`), pitch analysis
(`TestSILKQ2PitchOracle`), LTP correlation and gain quantization
(`TestSILKQ2LTPOracle`), and LPC/NLSF analysis (`TestSILKQ1LPCNLSFOracle`) are
bit-exact against libopus 1.6.1 (`go test -count=1 -tags opusref -run
'TestSILK' -v ./internal/silk/`). Inside the production encoder these stages
are wired like libopus (pitch residual feeds LTP and the quantizer-offset
measure, one LTP quantization per frame, first frame after reset unvoiced),
and the encoder now frames its input like libopus: the SILK encoder codes
each frame from a `ltp_mem | frame | LA_SHAPE_MS` look-ahead buffer (the
coded frame trails the caller's frame by 5 ms) and the Opus layer delays the
CELT input by Fs/250, so `Lookahead()` reports Fs/400 + Fs/250 (312 samples
at 48 kHz, Fs/400 for restricted low delay and restricted CELT), and every
packet's input is
high-pass conditioned first (VOIP: `hp_cutoff` following the SILK
pitch-driven cutoff; otherwise the 3 Hz `dc_reject`; unit-exact against the
libopus float bodies, `TestCGOInputConditioningExact`,
`TestSILKHPVariableCutoffOracle`), and the SILK front end quantises to
int16 and applies the libopus equal-rate resampler delay and `inputBuf + 1`
offset (`internal/silk/front_end.go`). Against the instrumented libopus
1.6.1 encoder (`scripts/oracle/build_encoder.ps1`,
`TestSILKEncoderInputPipelineOracle`) the conditioned input, SILK `x_buf`,
VAD activity, and high-pass state are bit-exact through the first frame on
the 8/12/16/24/48 kHz mono fixtures (the SILK input at 24/48 kHz goes
through the encoder direction of the bit-exact `silk_resampler` port, and
the end-to-end delay equals libopus in every mode). Packet bytes still
differ from the first frame on: the oracle's stage trace shows NLSF, LPC,
and the noise-shape analysis (AR/tilt/LF/harmonic shaping, Lambda — a
float32 port of `noise_shape_analysis_FLP` fed by the libopus target rate)
matching, and in VBR the gains too (`process_gains_FLP` / `silk_gains_quant`
ports). With the frame-counter NSQ seed, int16-scale Burg analysis, the
libopus rate-level tables and payload sizing, **mono SILK-only VBR/CVBR
packets are byte-identical to libopus 1.6.1** for all 12 frames of every
shared-state oracle fixture (steady-voiced, speech-like-harmonic,
unvoiced-noise at 8/12/16/24/48 kHz input); `TestSILKEncoderInputPipelineOracle`
fails on any difference. Digitally silent input still takes the Go one-byte
shortcut (libopus codes such frames), so streams containing silence diverge
from there (see `.claude/specs/encoder-input-pipeline-libopus.md`). In-band
FEC is exact too: `silk_LBRR_encode_FLP`, `silk_LTP_scale_ctrl` and the
Opus-layer `decide_fec` are ported, so the oracle is byte-identical at
24 kbps with 20 % loss and at 32 kbps, and `TestCGOEncodeRefSILKByteExact`
shows the Go encoder producing the same packets as the real libopus 1.6.1
encoder (automatic mode, VOIP, CVBR, complexity 5) for 8–48 kHz input at
16/24/32 kbps with and without FEC wherever libopus stays SILK-only. Stereo
is exact as well: `silk_stereo_LR_to_MS` (fixed point, with its own cgoref
oracle), the stereo packet flow (flag placeholder + patch, per-frame
mid/side rate split, mid-only coding, the partial side reset) and
`compute_silk_rate_for_hybrid` are ported. CBR is exact as well: the
`encode_frame_FLP` quantiser loop (`internal/silk/encode_frame_loop.go`)
re-quantises a frame against `silk_mode.maxBits`, CBR packets are sized to
`cbr_bytes` and padded like `opus_packet_pad`. The rate-dependent stream
channel decision is ported as well: a stereo input below the stereo
threshold is coded as a mono SILK stream (libopus' L/R downmix, the delayed
toMono transition and the mono↔stereo state hand-over), so 84 of the 99
mono+stereo CVBR/FEC/CBR cells are byte-identical, and the automatic
bandwidth decision sets the SILK internal rate before the first packet (NB
at low bitrates through the encoder resampler, `TestCGOEncodeRefSILKAutoBandwidth`),
and every complexity setting 0–10 is byte-identical (the plain `silk_NSQ`
for one delayed-decision state is ported next to the delayed-decision
quantiser, `TestCGOEncodeRefSILKComplexity`).
The remaining cells are policy the Go encoder does not mirror: libopus
picks hybrid for 24/48 kHz mono input and narrows the bandwidth for FEC;
mid-stream SILK internal-rate switching and the hybrid path are not yet
exact. The SILK AB loudness gate passes at 8/12/16 kHz since the shaping port.

The CELT-only encoder is byte-identical to the plain-C libopus 1.6.1 build
as well (2026-09-18): `celt_encode_with_ec` is ported stage by stage in
float32 — pre-emphasis, `clt_mdct_forward` with the float KISS FFT, band
energies and `amp2Log2`, `tone_detect`, `transient_analysis`,
`dynalloc_analysis`, `tf_analysis`, `quant_coarse_energy` (delayed-intra
follower and two-pass search), spreading, the trim, `interp_bits2pulses`'
skip decision, `op_pvq_search_c`, `theta_rdo`, fine energies, the pitch
prefilter (`run_prefilter`), `compute_vbr` with the reservoir bookkeeping,
the stereo width fade and the tonality analysis (`analysis.c` + MLP) at
complexity ≥ 7. `TestCELTEncoderOracle` gates 48 kHz mono (24/64/128 kbps)
and stereo (32/96/192 kbps) × CBR/CVBR × complexity 0–10 (mono) / 0,5,10
(stereo), 20 frames each. The *linked* libopus (SIMD RTCD kernels) sums
floats in a different order, so `TestCGOEncodeRefCELTByteExact` only
reports. Hybrid packets are byte-identical too (`TestHybridEncoderOracle`,
48 kHz mono/stereo × CBR/CVBR × complexity 0/5/10): the SILK/CELT rate
split, `silk_mode.maxBits`, `CELT_SET_SILK_INFO`, the hybrid tf/VBR rules,
the HB gain and stereo width fades follow `opus_encode_native`. The
automatic mode / bandwidth / channel policy of libopus is ported as
`SetModePolicy(ModePolicyLibopus)` (`TestAutoModeOracle`: VOIP/AUDIO ×
voice/music/auto × mono/stereo × 12–128 kbps, 60/60 automatic-mode cells
byte-identical, including a stereo input coded as a mono CELT or hybrid
stream via `CELT_SET_CHANNELS` MDCT averaging and the SILK downmix); it has
been the default since v1.5.0. Mode transitions follow `opus_encode_native`
under that policy (`TestAutoModeTransitionOracle`, 108 bitrate-schedule
cells byte-identical): the deferred switch to CELT-only with a trailing
redundant frame, the leading redundant frame plus SILK re-init and 10 ms
prefill after CELT-only, the CELT reset / 2.5 ms prefill / prediction-off
on every mode change, SILK's `allowBandwidthSwitch`, and the SILK internal
rate transitions (`silk_LP_variable_cutoff`, `silk_control_audio_bandwidth`,
`silk_bw_switch` with the prefill-2 re-init; `8k-24k` and 160-frame
`24k-8k-long` cells), and 40/60 ms packets (native SILK multi-frame
packets, and hybrid / CELT-only packets coded as repacketized 20 ms frames
like `encode_multiframe_packet`, including their transitions), and
8/12/16/24 kHz input (the CELT layer runs the 48 kHz mode on the
zero-stuffed input, `st->upsample`, instead of resampling; fixed bitrates
and mode transitions are byte-identical). `celt_encode_with_ec`'s silence
path (flag, two-byte VBR frame, pretend-filled `tell`, `oldBandE` = −28)
replaces the earlier energy-based shortcut. `decide_fec` runs in
opus_encode_native's position (narrowing the bandwidth above 5 % loss) and
`OPUS_SET_PACKET_LOSS_PERC` reaches the CELT encoder, so packets coded with
in-band FEC (5/20/40 % loss, SILK-only and hybrid) are byte-identical too.
DTX follows libopus under `ModePolicyLibopus`: the generalized DTX
(`decide_dtx_mode`, TOC-only packets after 200 ms without activity) and
SILK's own DTX when the tonality analysis is off (`TestDTXOracle`, 48 cells
byte-identical). Multi-frame packets read the tonality analysis per 20 ms
frame as libopus does. Under `ModePolicyLegacy` DTX keeps the Go encoder's
minimal silent packets. `TestAutoModeOracleSweep` extends the gate to 3252
configurations (all bitrate steps, CBR / CVBR / unconstrained VBR,
complexities 0–10, the auto signal hint, 8–24 kHz input, 40–120 ms packets
in CBR and CVBR, forced and capped bandwidths, forced mono, int16 input, LSB
depths, FEC, and DTX in CBR and VBR) and checks every packet's bytes and the
encoder's and a decoder's final range against libopus, and CI builds the instrumented oracle and runs these
gates on Linux. The encoder's arithmetic is free of fused multiply-adds, so
its output is identical on amd64, arm64 and the other FMA architectures (CI
checks the arm64 build). Packets shorter than 20 ms follow the libopus policy
as well: 2.5/5 ms CELT-only packets, 10 ms SILK and hybrid packets (the SILK
encoder switches between 10 and 20 ms frames in place, as silk_setup_fs
does), their transitions, DTX and FEC, and libopus's TOC-only "PLC frames"
when the budget is too small; the sweep's configurations are all
byte-identical.

libopus 1.6's restricted applications are available:
`ApplicationRestrictedSILK` (SILK-only packets of 10 ms or longer, at most
wideband, without redundancy or the tonality analysis) and
`ApplicationRestrictedCELT` (CELT-only without delay compensation). Both are
fixed at creation and always use the libopus policy; the sweep's
`restricted` group (144 configurations, with restricted low delay) and 18
multistream configurations are byte-identical. `SetBitrate` clamps positive
requests to [500, 750000 x channels] like OPUS_SET_BITRATE (multistream,
surround and projection: per input channel).

The multistream, surround and projection encoders take the libopus policy
too (`SetModePolicy`): `opus_multistream_encode_native`'s rate allocation
(surround or ambisonics), per-stream packet budget and repacketized framing;
mapping family 1's surround analysis and energy mask (VBR target, dynalloc,
trim and SILK rate), the LFE stream (`OPUS_SET_LFE`), the forced CELT-only
coupled / ambisonics streams, and the projection encoder's float32 mixing
with the tonality analysis on the unmixed input.
`TestMultistreamEncoderOracle` compares 171 configurations (generic
multistream, families 0/1/255 with 1-11 channels, families 2/3 with 4-16
channels; VBR/CVBR/CBR, 2.5-60 ms, 16/48 kHz, FEC, DTX, int16 and rate
schedules), all byte-identical.

Bit-exact convergence verification on 2026-09-15: SILK packet-loss
concealment, comfort noise, and post-loss glue are sample-exact against
libopus 1.6.1 for 8/12/16 kHz mono and stereo, 10-60 ms frames, single and
repeated losses, in-band FEC with missing LBRR subframes, and one-byte
payloads (`go test -count=1 -tags opusref -run 'TestCGOSILK' -v .`). The
`opusref` encoder FEC and strict-duration tests now inspect unpadded packets
so CBR padding cannot hide LBRR presence or the frame count.

Bit-exact convergence verification on 2026-09-13: passing (`go vet ./...`,
`go test -count=1 ./...`, `go test -count=1 -tags opusref ./...`, and
`go test -race -count=1 ./...`). The libopus 1.6.1 official-vector oracle
reports zero final-range mismatches for all 12 vectors. The scalar-source CELT
stage oracle is exact across pure-CELT vectors 01, 07, and 11. Correcting the
eighth fine-energy-bit cutoff raised installed-libopus exact int16 coverage to
99.999% on vector 07, 96.404% on mixed-mode vector 09, and 84.982% on
mixed-mode vector 10; the remaining differences retain exact final ranges.

Result on 2026-06-16: passing (`go vet ./...`, `go test -count=1 ./...`,
and `go test -count=1 -tags opusref ./...` exit 0).

Q3a/Q4a verification on 2026-06-17: passing (`go vet ./...`,
`go test -count=1 ./...`,
`go test -count=1 ./internal/silk -run TestSILKInternalQualityBaseline -v`,
and `go test -count=1 -tags opusref -run "TestCGOEncodeRefSILKOnly|TestOpusSILKABAgainstLibopusEncoder" -v .`).
Q5a verification on 2026-06-17: passing (`go vet ./...`,
`go test -count=1 ./...`, and
`go test -count=1 -tags opusref -run TestOpusSILKABAgainstLibopusEncoder -v .`).
Voiced SNR-VBR rate-control verification on 2026-06-18: passing
(`go test ./...` and
`go test -tags opusref -run TestOpusSILKABAgainstLibopusEncoder -v .`).
Mono SILK LBRR/FEC encoding verification on 2026-06-20: passing
(`go vet ./...`, `go test -count=1 ./...`, and
`go test -count=1 -tags opusref ./...`). The libopus sequence tests cover
normal decoding plus `decode_fec=1` recovery for 20/40/60 ms packets.

FEC quality verification on 2026-06-24: targeted normal and opusref tests pass.
The stereo SILK and mono/stereo hybrid Go-vs-libopus FEC floor is 20 dB, channel
metrics are logged for stereo, and normal decoding is continued after FEC in
every tested mode with a 10 dB continuity floor. The mono 20/40/60 ms floor
remains 6 dB. This is not a 60 ms-specific limitation: LBRR is intentionally not
coded for VAD-inactive frames (matching libopus' single-VAD semantics), so a lost
frame that was inactive has no redundant copy and is recovered via SILK PLC
instead. In the deterministic fixture the 3 Hz amplitude-envelope trough makes
exactly one 60 ms frame inactive, so its slot (subframe 0 of the recovered
packet) is PLC-concealed by both Go and libopus rather than reconstructed from
LBRR. Since the 2026-09-15 SILK PLC port, that concealed slot, the LBRR
subframes that follow it, and the normal frames after the recovery are
sample-exact against libopus (`TestCGOSILKFECGapExact`).

find_LPC FLP Phase 2 noise-shape input-boundary verification on 2026-06-29:
passing (`go vet ./...`, `go test -count=1 ./...`,
`go test -count=1 -tags opusref -run TestOpusSILKABAgainstLibopusEncoder -v .`,
and `go test -count=1 -tags opusref ./...`). The mono AB scoreboard remains
15/15 with `gap_SNR_matched <= 0`; the numerical results are unchanged from the
pre-change baseline for the tested fixtures.

find_LPC FLP Phase 3 gains/residual-energy verification on 2026-06-29:
passing (`go vet ./...`, `go test -count=1 ./...`,
`go test -count=1 -tags opusref -run TestOpusSILKABAgainstLibopusEncoder -v .`,
and `go test -count=1 -tags opusref ./...`). The process-gains residual-energy
path now mirrors `silk_residual_energy_FLP`'s stacked `LPC_in_pre` layout,
first-half/last-half LPC coefficient selection, and gain-squared scaling. The
mono AB scoreboard remains 15/15 with `gap_SNR_matched <= 0`.

find_LPC FLP Phase 4 NSQ del-dec boundary verification on 2026-06-29:
passing targeted trellis/state handoff tests and mono opusref AB
(`go test -count=1 ./internal/silk -run
"TestNSQScaleBoundaryXQUsesFullGainPrecision|TestTrellisNSQVoicedRoundTrip|TestHomebrewToTrellisNSQStateHandoff" -v`
and `go test -count=1 -tags opusref -run
TestOpusSILKABAgainstLibopusEncoder -v .`). The boundary tail flush at the
NLSF-interpolation LPC-set switch now uses libopus' full-Q16 gain scaling
instead of the normal delayed-output Q10 gain path, and the mono AB scoreboard
remains 15/15 with `gap_SNR_matched <= 0`.

find_LPC FLP Phase 5 transparent-NLSF adoption has an explicit experiment gate
as of 2026-06-29. Setting `OPUS_SILK_TRANSPARENT_NLSF=1` removes the
burg-domain voiced legacy raw-residual fallback and always transmits the
transparent Burg target path (including last-half targets when interpolation is
selected). The default encoder keeps the Phase 4 guard because the full
fallback-free path is not yet a net win: the targeted 16 kHz opusref probe fails
(`go test -count=1 -tags opusref -run
'TestOpusSILKABAgainstLibopusEncoder/16k/(steady-voiced|speech-like-harmonic|onset)$'
-v .`) with 16 kHz steady-voiced `gap_SNR_matched=3.75 dB`, 16 kHz onset
`gap_SNR_matched=0.59 dB`, and speech-like-harmonic matched loudness
`-1.59 dB` outside the ±1.5 dB guard. The normal guarded path remains passing
for `go test -count=1 ./internal/silk` and
`go test -count=1 -tags opusref -run TestOpusSILKABAgainstLibopusEncoder -v .`.

A decisive measurement on 2026-06-29 settled whether the transparent path is a
real per-bit improvement or just a rate trade-off. Comparing the committed
baseline (transparent NLSF off) against `OPUS_SILK_TRANSPARENT_NLSF=1
OPUS_SILK_RC_SNR=0` (the natural-size SNR path disabled, reverting to the budget
search) across all nine voiced/onset AB cells, the transparent path raises own
SNR in 8/9 cells but spends 60.8%–147.8% more bytes in every cell; `16k/onset`
even loses 0.31 dB of own SNR while using 60.8% more bytes. This is a rate
trade-off, not a per-bit win: transparent NLSF does not improve voiced quality at
a comparable rate even after the Phase 2–4 back-end faithfulisation. The
transparent-NLSF experiment is therefore shelved behind its default-off env gate
rather than adopted; the only remaining theoretical route to a voiced per-bit win
is a full NSQ/gain co-optimisation rewrite, whose expected value is low given
that Phase 2–4 did not move the result. The default encoder ships the neutral
guarded path.

find_LPC FLP Phase 6 has started with the first scope expansion on 2026-06-29:
unvoiced SILK frames now use the delayed-decision trellis NSQ in stereo
components and hybrid low-band streams as well as mono SILK-only streams. The
unvoiced/stereo-component path keeps neutral spectral shaping before NSQ, so the
change expands the delayed-decision rate/distortion search without adopting the
perceptual shaping that previously hurt broadband-noise scoring. This does not
remove the Phase 5 transparent-NLSF experiment gate; voiced transparent NLSF
still remains guarded by default.

Phase 6 unvoiced-scope verification on 2026-06-29: passing
(`go test -count=1 ./internal/silk -run
"TestUnvoicedUsesTrellisGating|TestTrellisNSQVoicedRoundTrip|TestHomebrewToTrellisNSQStateHandoff" -v`,
`go test -count=1 . -run
"TestEncoderSILKOnlyUnvoicedNoiseRateControlBound|TestEncoderHybrid24kUnvoicedNoiseDoesNotCollapse|TestEncoderSILKOnlyStereoQualityBaseline" -v`,
`go test -count=1 -tags opusref -run
"TestOpusSILKStereoABAgainstLibopusEncoder|TestOpusSILKHybridABAgainstLibopusEncoder" -v .`,
and `go test -count=1 -tags opusref -run
"TestCGOEncodeRefSILKFEC|TestCGOEncodeRefSILKOnly|TestCGOEncodeRefHybrid" -v .`).

Phase 3-1 performance-harness verification on 2026-07-17: passing
(`go test -run '^$' -bench '^BenchmarkPerf/' -benchtime=1x -benchmem .`,
`go test -run '^$' -bench '^BenchmarkPerf/' -benchtime=200ms -count=5
-benchmem .`, `go vet ./...`, `go test -count=1 ./...`, and
`go test -count=1 -tags opusref ./...`).

Phase 3-2 NSQ restore-buffer reuse verification on 2026-07-17: passing
targeted SILK/hybrid state, quality, final-range, and opusref tests plus
`go vet ./...`, `go test -count=1 ./...`, and
`go test -count=1 -tags opusref ./...`. The measured 48 kHz / 20 ms public
benchmarks improved the SILK mono/stereo encode medians by approximately 8%
and reduced hybrid stereo encode allocation by approximately 8%.

Phase 3-3 noise-shape scratch reuse verification on 2026-07-17: passing
targeted SILK trellis/quality tests plus `go vet ./...`,
`go test -count=1 ./...`, and `go test -count=1 -tags opusref ./...`.
The same-condition parent-worktree benchmark reduced SILK stereo encode
allocation by approximately 34% and hybrid stereo encode allocation by
approximately 24%.

Phase 3-4 noise-shape input-buffer reuse verification on 2026-07-17: passing
targeted SILK trellis/quality tests plus `go vet ./...`,
`go test -count=1 ./...`, and `go test -count=1 -tags opusref ./...`.
The same-condition parent-worktree benchmark reduced SILK stereo encode
allocation by approximately 12% and hybrid stereo encode allocation by
approximately 8%.

Phase 3-5 warped-autocorrelation stack-scratch verification on 2026-07-17:
passing targeted SILK trellis/quality tests plus `go vet ./...`,
`go test -count=1 ./...`, and `go test -count=1 -tags opusref ./...`.
The same-condition parent-worktree benchmark reduced SILK stereo allocation
count by approximately 8% and kept hybrid stereo effectively neutral.

Post-audit CELT/music Phase 1 verification on 2026-07-17: adopted the
constrained-VBR target damping after `go vet ./...`, `go test -count=1 ./...`,
`go test -count=1 -tags opusref ./...`, and all 12 official vectors passed.
The full real-corpus scoreboard encoded 140/140 cells. Loss-0 own-byte totals
were unchanged in every class, the five speech-oriented classes kept the same
-0.0463 dB aggregate matched gap, the stereo-chords worst fell from +9.69 to
+5.68 dB, and the mixed worst fell from +5.64 to +1.71 dB. The permanent
code-generated reproducer also requires encoder, Go decoder, and libopus
decoder final-range equality on every packet.

Post-audit surround Phase 5 verification on 2026-07-18: adopted the
channel-role energy-mask allocation-trim slice after `go vet ./...`,
`go test -count=1 ./...`, `go test -count=1 -tags opusref ./...`, all 12
official vectors, and the full 140-cell real-corpus scoreboard passed. The
deterministic 5.1/7.1 guard kept every elementary packet length identical to
the no-mask baseline. Weighted SNR improved from 3.337 to 8.368 dB on the 5.1
role-rich fixture and from 2.531 to 6.023 dB on 7.1 role-rich; active-channel
regression stayed below 0.04 dB and LFE was unchanged. Bidirectional libopus
multistream decoding, surround PLC/FEC, expert duration, duplicate/silent
mapping, analyzer Reset, and per-packet encoder/decoder final ranges also pass.

Post-audit Medium verification on 2026-07-18 evaluated ten isolated candidates
against libopus 1.6.1 and retained five:

- packed-packet `PacketHasLBRR` now examines only the recoverable first frame;
- signal CTL request state is independent from application state and defaults
  to Auto;
- high numeric bitrate requests are accepted and clamped at the CTL and
  per-frame payload ceilings;
- CELT allocation trim consumes the already-computed TF estimate; and
- bounded NLSF reconstruction predictor/residual scratch is stack allocated.

Five candidates were measured and fully removed. Numeric requests below
6000 bit/s produced 127-byte packets where libopus produced 1-15 bytes. A
legacy `DecodeFEC` CELT fallback broke the retained v1 error contract. A partial
DTX hangover broke the existing immediate compact-silence contract and did not
implement the matching SILK state machine. Forcing only the LFE stream to CELT
reduced the focused LFE SNR from 9.314 to 1.713 dB without the rest of libopus'
LFE shaping. Finally, surround per-band dynalloc left child bytes and range
interoperability unchanged but reduced weighted SNR in all four fixtures by
0.001-0.013 dB, so the existing allocation-trim-only mask consumer remains.
The retained set passes `go vet ./...`, the full normal and `opusref` suites,
the full race suite, and all 12 official vectors (maximum RMSE 0.000809); the
opt-in real-corpus scoreboard completed 140/140 cells.

Post-audit CELT stereo tonality-slope verification on 2026-07-21: allocation
trim now consumes a bounded frequency slope estimated from active, spectrally
concentrated stereo bands. The full 140-cell corpus kept every class's loss-0
own-byte total unchanged. Against the saved current baseline, stereo-chords
loss-0 gaps moved from 5.61 to 5.55 dB at 24 kbit/s and 5.49 to 5.40 dB at
32 kbit/s; the largest changed loss cell regressed by 0.01 dB. The permanent
code-generated reproducer reports 5.726/4.948 dB at 24/32 kbit/s and retains
packet determinism, libopus cross-decode, and per-packet final-range checks.

Post-audit predictive NLSF destination-scratch verification on 2026-07-21:
the bounded residual search reuses caller-owned maximum-order buffers for
candidate indices, NLSF reconstruction, and LPC conversion. The target stereo
workloads reduced allocation bytes by 7-8% and allocation counts by 34-47% in
same-window measurements. The 64-frame packet/final-range digests and targeted
libopus trellis comparisons remain unchanged; the full normal and `opusref`
suites pass and long-stream retained heap stays bounded.

Post-audit multistream aggregate-CTL verification on 2026-07-21: public
broadcast methods now mirror libopus's common encoder/decoder SET behavior,
while scalar GET methods query the first elementary state. Mixed coupled/mono
tests cover propagation, getters, and rejected-setter state preservation.

P3 phases 1-4 verification on 2026-06-20: signed 24-bit PCM, CELT phase
inversion controls, multistream, and surround tests pass in the normal suite.
`TestCGOMultistreamInteroperability` verifies both Go-encoded packets decoded
by libopus 1.6.1 and libopus-encoded packets decoded by Go.

Passing package-level tests:

- root package `opus` (including `TestOfficialVectors`, 12/12)
- `internal/celt`
- `internal/dsp`
- `internal/entcode`
- `internal/resampler`
- `internal/silk`
- `internal/testing`

Official-vector status (update 2026-06-14): **all 12 RFC 8251 vectors PASS**
with RMSE < 0.001 (`TestOfficialVectors`). testvector01 — previously the last
failure and long mislabelled "heavy SILK" — is in fact CELT-only fullband
stereo; it was fixed by correcting the code-3 multi-byte padding parse in
`splitOpusFrames` (RFC 6716 §3.2.5: each 0xFF count byte = 254 padding-data
bytes plus a continuation).

Notes:

- Official-vector and `.bit`-based diagnostic tests `t.Skip` when `testdata/`
  (git-ignored) is absent; CI downloads `opus_testvectors-rfc8251.tar.gz` into
  `testdata/opus_newvectors/` so they run for real.
- The dedicated Ubuntu `opusref` workflow installs `libopus-dev` and exports
  the header search path reported by `pkg-config --cflags opus` through
  `CGO_CFLAGS`. This is required because distro packages install `opus.h`
  below an `opus/` include directory rather than at the compiler's default
  include root.
- The cgo/libopus reference comparison runs under `go test -tags opusref` and
  needs a C toolchain plus libopus (reported `libopus 1.6.1` locally); it passes
  all 12 vectors. Normal builds use a `!opusref` stub so the codec stays
  CGO-free.
- A constituent-frame oracle for testvector01 packet 0 additionally holds all
  three CELT final ranges exact and requires exact int16 output for all
  1920/1920 samples of every frame in both sequential and reset-state decoding.
  The decoder mirrors the floating libopus build's float32 coarse/fine energy
  and de-emphasis state semantics, including the standard 48 kHz
  `27853/32768` de-emphasis coefficient and the absence of the fixed-point-only
  `-28` coarse-energy clamp. A C oracle compiled directly from the checked-in
  libopus 1.6.1 source proves bit-for-bit float32 equality for all four CELT FFT
  sizes and all four inverse-MDCT sizes, including windowed overlap/carry. The
  production transform uses generated copies of the standard 48 kHz mode's
  static FFT, MDCT, and window bit patterns rather than regenerating the
  twiddles from trigonometric functions. For tv01 frames 0 and 1 the oracle
  proves all 21 normalized PVQ bands, all 21 fine-corrected energy words, and
  both complete 960-value denormalized spectra bit-exact. The transient frame-0
  path also consumes the decoded log energy directly and mirrors float32
  anti-collapse arithmetic. The CWRS decoder now computes `U(N,K)` directly rather than
  reconstructing it from already-saturated `V` values, and the float PVQ fold,
  rotation, recursive gain, Haar, stereo-merge, and denormalization paths follow
  libopus float32 operation order. The decoder also applies both fine-energy
  passes before deriving synthesis amplitudes, uses the libopus eight-bit
  final-fine cutoff, correctly rounds rare `exp2f` midpoint cases, and mirrors
  float32 order in the comb filter and two-sample stereo resynthesis. A
  stateful checked-in scalar C scan now matches every emitted normalized-energy,
  denormalized-spectrum, synthesis, post-filter, and PCM hash across all three
  pure-CELT official vectors (01, 07, and 11). Packet 33 contains the first
  one-LSB int16 difference against the independently installed libopus build,
  so the scalar match identifies that difference as build-specific compiler or
  SIMD float arithmetic rather than a checked-in source-level mismatch. An
  independently installed libopus build can still differ below one
  int16 LSB in float output because its compiler/SIMD transform path is not the
  scalar oracle; int16 output remains exact for this packet.
- The pure-Go **encoder** is also cross-validated against libopus under the same
  tag: `TestCGOEncodeRef` encodes synthetic signals with our encoder and decodes
  the packets with libopus 1.6.1, then measures delay-aligned SNR. libopus
  reconstructs the encoder's output to within ~0.01 dB of our own decoder
  (about 48 dB for 440 Hz, 47 dB for 1 kHz, 39 dB for 4 kHz, and 43 dB for
  stereo 1 kHz after signal-driven bandwidth detection), and
  `TestCGOEncodeRefSilence` confirms silent input decodes to silence in libopus.
  This demonstrates standards interoperability for the covered fixtures rather
  than only self-decoding. Under `ModePolicyLegacy` the packets are not
  bit-exact with libopus's; the default `ModePolicyLibopus` makes them
  byte-identical (the encoder oracle tests above).
- `TestCGOEncodeRefSILKOnly` cross-checks the limited public SILK-only encoder
  path with libopus for 8/12/16 kHz mono, VOIP and explicit voice routing, and
  20/40/60 ms packet durations. It verifies SILK-only TOC configs, decoded
  duration, output length, bounded peaks/energy, and coarse decoder/libopus
  reconstruction similarity. Normal tests now also cover 24/48 kHz downsampled
  voice input and stereo SILK round trips.
- `TestCGOEncodeRefHybrid` cross-checks the initial public hybrid encoder path
  with libopus for 24 kHz SWB mono and 48 kHz FB mono/stereo voice packets using
  broadband fixtures so the signal-driven narrowing still permits hybrid.
- `TestSILKInternalQualityBaseline`, `TestEncoderSILKOnlyQualityBaseline`, and
  `TestEncoderSILKOnlyStereoQualityBaseline` provide the Slice 8 SILK
  quality/regression baseline using deterministic synthetic fixtures. They run
  in normal `go test ./...` and log packet size, RMS/peak/clipping, aligned
  SNR/RMSE, delay/scale, steady-pitch continuity, and stereo L/R correlation plus
  mid/side energy where useful.
- `TestEncoderSILKOnlyModeSelectionMatrix` and
  `TestEncoderSILKOnlyVBRDTXAndPaddingStillSelectSILK` cover the Slice 10 public
  mode/rate selection boundary for supported SILK-only cases and CELT fallbacks,
  including the forced-bandwidth-over-max-bandwidth precedence.
- `TestEncoderHybridSelectionBoundariesStrict` covers the initial hybrid
  selection boundary, including low-bandwidth auto fallback to CELT and forced
  bandwidth overriding a lower max-bandwidth cap.
- The former `cmd_diag` duplicate-`main` build failure is fixed: the TOC
  checker lives at `cmd_diag/toccheck/main.go`, and `cmd_diag/main.go` is the
  only `main` package in `cmd_diag` itself.
- Nightly fuzzing covers int16/float decoding, stateful decoder operation
  sequences, encoder setter/input operation sequences with adversarial PCM
  including non-finite float values, packet extensions, multistream
  self-delimited framing, repacketization/padding, Ogg page/metadata parsing,
  and Ogg Opus Writer-to-Reader stream round trips with chaining, mutation,
  continuation, timing, and seek coverage on amd64 and arm64.

The decoder passes the full official Opus test-vector suite and the libopus
reference comparison.

## Known Gaps

- Projection family 3 encoder setup uses the predefined libopus 1.6.1 matrices;
  arbitrary custom encoder-matrix generation is not exposed.
- The Ogg Opus package handles chained logical streams and provides
  sample-accurate per-link seek metadata, but does not provide multiplexed-stream
  demux.
- Multistream/surround provide core encode/decode, mapping, aggregate bitrate,
  per-stream state access, and libopus's surround analysis and energy mask
  (VBR target, dynalloc, trim and SILK/hybrid rate) with LFE coding; under
  `ModePolicyLibopus` they are byte-identical to libopus in the tested
  configurations. They do not mirror
  every libopus multistream CTL.
- Public PLC covers CELT-only, SILK-only, and hybrid streams for mono, stereo,
  multistream, and surround output.
- Under `ModePolicyLegacy`, top-level SILK/hybrid encoder
  selection is voice-oriented and accounts for rate, channels, bandwidth, CVBR,
  and active FEC, but it is not the libopus mode/rate/quality policy (the
  default `ModePolicyLibopus` is). See
  `docs/MODE_RATE_POLICY_DIFF.md` for the current gap map. The post-audit policy
  phase intentionally retained these gaps after two measured gate candidates
  failed its per-bit adoption criteria.
- SILK-only and hybrid LBRR/FEC encoding and decoding are available for mono,
  stereo, multistream, and surround output. Hybrid FEC reconstructs the
  redundant SILK low band; CELT elementary streams use PLC during multistream
  FEC recovery.
- Under `ModePolicyLegacy`, application/signal mode, VBR/CVBR, and some
  CTL-style constants are not wired to libopus-compatible mode/rate-control
  behavior; `ModePolicyLibopus` wires them as libopus does.
- The post-audit CVBR fix substantially reduces the deterministic CELT/music
  worst case without increasing its byte total. TF-estimate and stereo
  tonality-slope allocation-trim terms further reduce the remaining 24/32 kbps
  stereo-chords cells, but the saved full-corpus gaps are still approximately
  5.55/5.40 dB. Stateful stereo saving and broader dynamic-allocation parity
  remain future measured candidates.
- Decoder conformance and reference validation passes the official vectors and
  the covered libopus comparisons. Parity with a libopus built with SIMD
  kernels is a non-goal; `ModePolicyLegacy` remains available but is not
  libopus-exact.

## libopus Parity Audit (2026-10)

The opt-in audit harnesses (`OPUS_LIBOPUS_AUDIT=1`; decoder:
`internal/audit/decoder` with `scripts/oracle/decoder_audit`, encoder and
API: `libopus_audit_*_opusref_test.go` with
`scripts/oracle/build_encoder_audit.ps1`) compare against plain-C libopus
1.6.1. The API audit and the decoder output-conversion tests call libopus 1.6
functions through cgoref and also need the `opus16` build tag (a linked
libopus 1.6 or later). Results on the fix branch:

- Decoder, every output format and rate: official vectors 216/216 and
  gain/reset/phase-inversion 648/648 cells sample-exact (including pitch),
  Go-encoder packets 232/232, random loss 721/768, odd PLC durations
  329/336, FEC 507/522, spliced vectors 150/160, multistream 183/192.
- Encoder: long real-audio cells 1582/1584, bitrate extremes (2.5-120 ms,
  500 b/s to `BitrateMax`, CBR above 1276 bytes) 1620/1620, prediction
  disabled 16/16; repacketizer, pad/unpad (single and multistream) and
  `PacketHasLBRR` agree with libopus on every audited input.

The decoder and encoder items of the following list were open at the time of
the audit (2026-10) and have been fixed since, through v1.11.0. On 2026-12-31 the
decoder audit ran without a difference (random loss 768/768, odd PLC durations
336/336, FEC 522/522, spliced vectors 160/160, multistream 192/192), and so did
a repeat of the VoIP in-band FEC sweep (120/120 cells). Still
in effect, on purpose, are the decoder's handling of empty float packets and its
getters before the first packet, and the API and projection `Encode24` items.

Residual differences at the audit:

- Decoder: long noise-based CELT concealment drifts by a few LSB after
  about eight consecutive losses; the concealment after a SILK packet with
  trailing redundancy followed by a hybrid packet (malformed streams only)
  differs; the float APIs reject an empty packet (no frame size), where
  libopus conceals; `Bandwidth()` and `GetLastPacketDuration()` keep their
  documented values before the first packet instead of libopus's 0.
- Encoder: rare float-rounding differences in CELT raw bits (fine energy,
  last coded band at 16 kHz, 2.5 ms and 120 ms VBR frames, 2-byte redundancy
  frames); stereo SILK `switchReady` on some per-frame bitrate changes;
  LBRR gain state after toggling `InbandFECNoModeSwitch` on speech; some
  expert-duration and variable-frame-size sequences;
  multistream 60 ms VBR framing near the packet limit; VoIP speech with
  in-band FEC (20-24 kb/s mono and stereo, some stereo 28-48 kb/s cells)
  diverges in mode, bandwidth or SILK content after a few hundred ms (17 of
  120 cells of a 10-64 kb/s, 10/20/40 % loss, CBR/VBR sweep on
  `perfSpeechFrame`, 2026-10-15).
- API: the packet getters, `PacketExtensionsCount`, `NewEncoder` defaults
  (Legacy profile), `Bitrate()`/`EffectiveBitrate()`, mid-stream
  `SetApplication`, the early single-stream `SetExpertFrameDuration`
  validation and `Encoder.Bandwidth()` (a pre-encode prediction under both
  policies, where `OPUS_GET_BANDWIDTH` returns the last coded bandwidth)
  keep their documented Go semantics. Mapping family 2 in
  `NewProjectionEncoder` is a Go extension.
- Projection `Encode24`: `opus_projection_encode24` passes `downmix_int`
  (an int16 reader) for its 24-bit input, so libopus's tonality analysis
  reads the int32 samples as pairs of int16 values. The Go encoder analyses
  the real 24-bit input and does not mirror this libopus bug, so
  complexity >= 7 projection `Encode24` packets can differ from libopus.

Behavior changes from the 2026-10-19 parity hunt fixes (API and
multistream):

- `Encoder.SetMaxPacketSize(1)` codes 60-120 ms packets as a one-byte SILK
  PLC frame and refuses 100 ms packets with `ErrBufferTooSmall`.
- `DecodeFEC*` with an empty packet conceal (single stream, multistream and
  projection) instead of failing; a FEC carrier whose first frame has at
  most one byte leaves `FinalRange` at 0.
- Invalid frame sizes wrap `ErrBadArg` as well as `ErrUnsupportedFrameSize`.
- `SetPacketLossPerc` ignores values outside 0..100 instead of clamping.
- `SetApplication` fails on a RESTRICTED_SILK/CELT encoder even with its own
  value; a RESTRICTED_SILK encoder ignores `SetPhaseInversionDisabled`.
- The multistream encoder's default output buffer is 1500 bytes per stream
  (a CBR packet at `BitrateMax` was 1.95 MB); `MaxPacketSize` reports it.
- `NewProjectionEncoder` layout errors also wrap `ErrAllocFail`.
- The multistream/surround/projection `SetExpertFrameDuration` is kept by the
  multistream encoder without validation or forwarding to the streams (an
  invalid value fails the next encode with `ErrBadArg`), and the streams'
  tonality analysis reads the caller's whole frame.
- Multistream `Encode`/`Encode24` and projection `Encode` give every stream
  the integer analysis downmix (no +6 dBFS cap, `downmix_int` /
  `downmix_int24`); the float entry points keep the capped `downmix_float`.

Behavior changes from the audit fixes that callers can observe:

- `Decode`, `Decode24` and the multistream and projection equivalents with an
  empty packet now conceal `len(pcm)/Channels()` samples (like `opus_decode`
  with no packet) instead of returning an error. The float APIs still reject
  an empty packet.
- `NewProjectionDecoder` returns `ErrBadArg` when `channels` exceeds
  `streams+coupledStreams`, as `opus_projection_decoder_init` does.
- A CELT or hybrid frame that reads past the end of its packet now fails the
  call with `ErrInternalError`, with the decoder state libopus leaves behind.
- The int16 decode APIs soft-clip like libopus; the float and 24-bit APIs do
  not. `Decode24` no longer clamps to the 24-bit range.
- `VBRConstraint` reports the stored constraint also while VBR is off.
- `Encoder.SetMaxPacketSize` only takes effect under `ModePolicyLibopus`.
- A hybrid frame whose SILK part (with the previous packet's LBRR data)
  overruns the frame budget no longer fails the encode with "hybrid frame
  exceeds target": as in libopus, CELT is skipped and the frame is sent as a
  one-byte PLC frame (padded to the CBR size) with a zero final range
  (`TestHybridFECBustOracle`).
- v1.7.1 (PR #34) fixes four encoder differences from plain-C libopus found
  on real audio: the CELT intensity band carried into the next frame is the
  coded one (`clt_compute_allocation`), `stereo_analysis` sums in float32,
  the N=2 stereo side sign rounds its products to float (`bands.c`), and
  the Opus VAD decision and DTX survive the SILK prefill reset. Encoded
  bytes change only on frames that reach these paths; 56 real-audio cells
  (1,006,840 packets, 16-128 kb/s VBR) are byte-identical to plain-C libopus
  1.6.1. Decoding is unchanged.
- v1.8.0 (PR #36) closes the remaining differences from plain-C libopus
  1.6.1 found by an `opus_demo -e/-d` comparison over 5690 real-audio cells
  (14 tracks, 16-bit, 24-bit and float input): v1.7.1 differed in 501
  encoder cells, v1.8.0 in none, and the decoder matches in every cell (79
  cells are restricted-SILK frames under 10 ms that both reject). The
  encoder fixes cover the mid-stream SILK internal rate switch, LBRR,
  stereo/mono transitions and prefills, CELT hybrid decisions, CBR
  multi-frame padding and the analysis downmix; the decoder fixes cover CELT
  background energy, hybrid FEC, redundancy ordering and the comb
  post-filter on hybrid frames. It adds the `...WithProfile` multistream,
  surround and projection constructors, the API changes listed above, a
  1-3% faster CELT decode, and a `toolchain go1.27.3` line (the module
  minimum stays Go 1.24.11). Record:
  `.claude/tasks/investigation/libopus-parity-hunt-2026-10-19.md`.
- v1.8.1 (PRs #39 and #40) is a patch release with no public API change.
  PR #39 applies the 2026-11-22 memory and speed audits without changing
  packet bytes, final ranges or decoded PCM: CELT decoders are created on
  first use, `DecodeFEC` stages into a reused decoder, and CELT, SILK and
  hybrid decode no longer allocate per frame (`NewDecoder(48000, 2)` drops
  from 1.44 MB to 47 KB, the `DecodeFEC` API from 2.77 MB to 119 KB). It
  also makes `oggopus` `SeekPCM` bisection always converge. PR #40 fixes
  five encoder differences from plain-C libopus 1.6.1 found by random
  mid-stream CTL scripts: the equivalent rate of a CELT packet after a
  delayed stereo-to-mono switch, `voice_ratio` across silent frames and
  Reset, the SILK mode outputs after Reset, LBRR with prediction disabled,
  and the multistream per-stream bitrate at `OPUS_BITRATE_MAX`. The module
  pins `toolchain go1.27.4` (minimum Go 1.24.11). Records:
  `.claude/tasks/implementation/perf-audit-fixes-2026-11-22.md` and
  `.claude/tasks/investigation/v1.8.1-chaos-ctl-hunt-2026-11-23.md`.
- v1.9.0 (PRs #42 to #47) is a minor release with no public API change.
  It adds `internal/kernels`: SSE/SSE4.1/AVX (amd64) and NEON (arm64, Go
  1.27+) versions of the pitch cross-correlation, SILK resampler FIR, SILK
  delayed-decision quantizer, CELT FFT/IMDCT rotations, comb post-filter,
  int16 output conversion and SILK LPC analysis filter, plus a two-channel
  CELT de-emphasis loop. Each lane keeps the scalar operation order (no
  FMA), so packets, final ranges and decoded PCM are unchanged on every
  architecture; `-tags purego` selects the pure Go references. On an
  i7-11700 the geometric mean over 25 benchmarks is -13% against v1.8.1,
  decode -15% to -22%. Record: `.claude/specs/simd-kernels-v2.md`.
- v1.9.1 (PR #50) is a patch release with no public API change. Float
  input containing NaN now encodes like plain-C libopus 1.6.1:
  `st->peak_signal_energy` follows `MAX32`, so a NaN frame energy replaces
  the peak and the next frame's energy replaces the NaN. The opt-in libopus
  audits treat the documented differences as expected; two pre-existing
  cells remain open (a multistream hybrid bitrate jump and a 1e-13
  projection float sample), recorded in
  `.claude/tasks/investigation/v1.8.1-chaos-ctl-hunt-2026-11-23.md`.
- v1.10.0 is a minor release with no public API change: many more
  CPU-specific kernels run by default. On an i7-11700 it takes 61% less time
  than v1.9.1 (geometric mean over 22 benchmarks); real-audio figures
  against libopus are in `docs/PERF_BASELINE.md`. It contains the changes
  below, plus fixes for the SILK state owner after a hybrid range overrun
  and for the peak energy of input near float32 overflow. Multistream
  random-CTL seed 183 and one 1e-13 projection float sample were still open
  in that release.
- v1.10.0: a hybrid packet that follows a SILK-only packet at 8 or
  12 kHz now carries the SILK encoder state over to 16 kHz like
  `silk_control_encoder`, instead of starting a fresh encoder. Forcing a
  wider bandwidth mid-stream takes this path, and so does a surround bitrate
  change; it was the multistream bitrate jump listed under v1.9.1. Gate:
  `TestAuditHybridRateSwitch`.
- v1.11.1 is a patch release with no public API change. Decoder: SILK and
  hybrid setup is applied per constituent frame, the decode gain also applies
  inside a mode-switch concealment, FEC after a trailing redundant CELT frame
  no longer fails with `missing CELT decoder history`, the stereo prediction
  ramp wraps to int16 as in libopus, and multistream and projection FEC check
  their arguments in libopus's order. Encoder: the state that a stereo to mono
  switch, a SILK rate or frame duration switch, `Reset` and DTX carry over
  follows libopus. Kernels: edge values match the Go code on amd64 and ARM64,
  and the frame pointer is preserved. `oggopus`: a nonzero initial granule no
  longer shortens the pre-skip, comment headers up to 120 MB and OpusHead
  version 0 are read, and streams that break the header or page rules of RFC
  7845, or use a mapping family other than 0, 1, 2, 3 and 255, are rejected;
  malformed R128 gain tags are rejected only when written. A decoder that has
  used FEC keeps a second set of codec states.
  Performance records are the 2026-12-31 and 2027-01-01 sections of
  `docs/PERF_BASELINE.md`.
- v1.11.0 is a minor release with no public API change: the ARM64 SILK encoder
  and decoder run many more NEON kernels. SILK-only encoding of real audio is
  1.33x to 1.47x as fast as v1.10.0 on Neoverse V2 and N1, and 1.06x to 1.08x
  on Zen 4 (`docs/PERF_BASELINE.md`). It contains the libopus differences of
  the next item and these API and container fixes. `PacketPad`,
  `MultistreamPacketPad`, `MultistreamPacketGetNumSamples`, the projection
  encoder and the frame size arguments return an error for sizes that no
  packet or frame can have, instead of a panic or a huge allocation;
  `Pitch()` follows a packet recovered by FEC; `Encoder.Reset` restores the
  initial SILK rate under `ModePolicyLegacy`. `oggopus`: flushing inside a
  packet no longer marks the next page as continued, the granule survives
  pages that only continue a dropped packet, `SeekPCM` honours a stream that
  does not start at granule 0 and still checks the last page, and a truncated
  chained stream is an error instead of a clean end.
- v1.11.0: the two differences left open in v1.10.0 are
  fixed, together with others found while tracing them. Encoder: a redundant
  frame in a hybrid packet is sized after its flags are coded; the prediction
  gain limit after a SILK reset is rounded to float32; prediction disabled,
  the voice activity decision and DTX survive a SILK re-initialisation inside
  a packet; a CELT transient whose flag does not fit is dropped before the
  band analysis. Decoder: `denormaliseBands` has no lower limit on the gain,
  which was the 1e-13 projection sample. 30,000 single-stream and 4,000
  multistream random-CTL seeds match plain-C libopus 1.6.1. Gates:
  `TestAuditCELTToHybridTightBudget`, `TestChaosEncoderCTLOracle`,
  `TestChaosMultistreamCTLOracle`, `TestLPCMinInvGainFormula` and
  `TestDenormaliseBandsHasNoGainFloor`.
- `oggopus`: `PacketWriter` keeps the granule of a packet completed on a page
  that ends inside the next packet (it wrote -1, which `Reader` rejected);
  `Writer.Close` before any audio packet returns `ErrInvalidOpusStream`;
  `PacketReader` rejects packets over `MaxPacketSize` with
  `ErrPacketTooLarge`; `Head.Validate` rejects family 2 and 3 channel counts
  that are not an Ambisonics layout.
- v1.10.0 performance, without any change of packets, final ranges or
  PCM: on a Linux VM with AVX2, phase 7 reduced encoding time by 26% and
  decoding by 35% over `7d34e5b` (geometric means); phase 8 (`5aaafea`..`4ed4241`)
  adds a further −4.4% encode / −6.6% official-vector decode on amd64, removes
  per-frame SILK/hybrid encoder heap allocations (hybrid stereo 87 → 3
  allocs/op), adds `Up2HQ2` and `CWRSI` kernels, and brings 26 phase-7/8
  kernels to FMA-free ARM64 NEON. Records: phases 7 and 8 in
  `.claude/specs/simd-kernels-v2.md` and `docs/PERF_BASELINE.md`.
- v1.10.0 performance follow-ups after phase 8 (`37a58f3`..`095f2ad`, 2026-12-27):
  `pvqV` checks the dense PVQ codebook-size tables before the recursive
  fallback, `cwrsiRows` unpacks `n == 4` bands with `k <= 8` directly from
  `pvqQuads` without calling the PVQ kernel, and
  `deinterleaveHadamard`/`interleaveHadamard` use
  `kernels.Deinterleave`/`kernels.Interleave` when `hadamard == 0`.
  Packets, final ranges and decoded PCM are unchanged. Kernel benchmarks
  show `Interleave` 5-15x faster than its reference loop; end-to-end A/B on
  the shared Windows host could not resolve the small gains above noise.
  Records: phase 9 in `.claude/specs/simd-kernels-v2.md` and
  `docs/PERF_BASELINE.md`.

## Practical Use Today

The codebase is a Pure Go Opus implementation with a decoder that passes all 12
official RFC 8251 vectors and the libopus 1.6.1 reference comparison. Under the
default `ModePolicyLibopus`, the single-stream encoder follows libopus 1.6.1's
automatic mode, bandwidth, channel, rate-control, DTX and FEC decisions, and
the multistream, surround and projection encoders follow
`opus_multistream_encode_native`. The tested configurations produce packets
byte-identical to libopus 1.6.1; the API semantics that differ on purpose are
listed in the libopus parity audit above. `ModePolicyLegacy` keeps the earlier
Go mode selection and is not bit-exact. Packet extensions and Ogg Opus
containers are available through public Pure Go APIs.
