# CTL and Helper Parity Matrix

Last reviewed: 2026-12-31

Baseline: libopus 1.6.1 public headers:

- `include/opus_defines.h`
- `include/opus.h`
- `include/opus_multistream.h`
- `include/opus_projection.h`

The matrix separates three questions that were previously collapsed into one
status: whether a public Go surface exists, whether its behavior is equivalent,
and what evidence supports that assessment. `Present` does not by itself mean
semantic parity. Extension processing excluded by `docs/LIBOPUS_SCOPE.md` is
marked `Out of scope` rather than treated as core parity.

## Generic CTLs

| libopus CTL | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `OPUS_RESET_STATE` | Present | Equivalent | Encoder/decoder/multistream/surround/projection reset methods; reset and sequence tests cover retained configuration versus cleared history |
| `OPUS_GET_FINAL_RANGE` | Present | Equivalent | `FinalRange` getters; codec, PLC/FEC, multistream, and predictive digest tests |
| `OPUS_GET_SAMPLE_RATE` | Present | Equivalent | `SampleRate` getters; constructor/control tests |
| `OPUS_GET_BANDWIDTH` | Present | Partial | Single-stream, multistream and surround `Bandwidth`/`GetBandwidth`. The decoder getters are equivalent; the encoder getters predict the bandwidth from the settings instead of reporting the last coded one (use `PacketGetBandwidth`); `packet_test.go` and bandwidth tests. `ProjectionEncoder` has `Bandwidth` but no `GetBandwidth`; `ProjectionDecoder` has neither (see Projection CTLs) |
| `OPUS_SET_PHASE_INVERSION_DISABLED` | Present | Equivalent | `SetPhaseInversionDisabled`; `phase_inversion_test.go` |
| `OPUS_GET_PHASE_INVERSION_DISABLED` | Present | Equivalent | `PhaseInversionDisabled`; `phase_inversion_test.go` |
| `OPUS_GET_IN_DTX` | Present | Equivalent | `InDTX`; DTX and silence-carrier tests |

## Encoder CTLs

| libopus CTL | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `OPUS_SET_APPLICATION` / `OPUS_GET_APPLICATION` | Present | Full | `SetApplication`, `Application`; VOIP, AUDIO, RESTRICTED_LOWDELAY, and libopus 1.6's RESTRICTED_SILK / RESTRICTED_CELT (fixed at creation, as in libopus). The mode policy follows libopus under `ModePolicyLibopus`, the default since v1.5.0 (the restricted SILK / CELT applications always use it); `ModePolicyLegacy` keeps the earlier Go decisions. Unlike libopus, the three original applications may still be changed after the first packet |
| `OPUS_SET_BITRATE` / `OPUS_GET_BITRATE` | Present | Full | `SetBitrate`, `Bitrate`, `EffectiveBitrate`; positive requests are clamped to [500, 750000 x channels] and non-positive ones rejected, as libopus does (multistream/surround/projection: [500, 750000] per input channel) |
| `OPUS_SET_MAX_BANDWIDTH` / `OPUS_GET_MAX_BANDWIDTH` | Present | Equivalent | `SetMaxBandwidth`, `MaxBandwidth`; bandwidth selection and round-trip tests |
| `OPUS_SET_BANDWIDTH` / `OPUS_GET_BANDWIDTH` | Present | Partial | `SetBandwidth` is equivalent; `Bandwidth` and `GetBandwidth` predict the bandwidth from the settings instead of reporting the last coded one; bandwidth selection and libopus reference tests |
| `OPUS_SET_COMPLEXITY` / `OPUS_GET_COMPLEXITY` | Present | Equivalent | `SetComplexity`, `Complexity`; control tests cover accepted range and getter state |
| `OPUS_SET_INBAND_FEC` / `OPUS_GET_INBAND_FEC` | Present | Equivalent | `SetInbandFECMode`, `InbandFECMode` take 0, 1 and 2 (2 keeps music out of SILK for FEC); `SetInbandFEC`, `InbandFEC` select 0 or 1. Changing the settings keeps the pending LBRR frames as libopus does; libopus parity audit (`fec-loss`) |
| `OPUS_SET_PACKET_LOSS_PERC` / `OPUS_GET_PACKET_LOSS_PERC` | Present | Partial | `SetPacketLossPerc`, `PacketLossPerc`; codec tuning is wired, and values outside 0..100 are ignored (leaving the previous setting) as libopus leaves it unchanged, but the void Go setter cannot return libopus's `OPUS_BAD_ARG` |
| `OPUS_SET_DTX` / `OPUS_GET_DTX` | Present | Equivalent | `SetDTX`, `DTX`; DTX, digital-silence, and pending-LBRR tests |
| `OPUS_SET_VBR` / `OPUS_GET_VBR` | Present | Equivalent | `SetVBR`, `VBR`; byte-identical to libopus under `ModePolicyLibopus` in the audited cells (residuals: see `docs/CURRENT_IMPLEMENTATION.md`) |
| `OPUS_SET_VBR_CONSTRAINT` / `OPUS_GET_VBR_CONSTRAINT` | Present | Equivalent | `SetVBRConstraint`, `VBRConstraint`; independent of the VBR setting as in libopus (kept while in CBR, reported in CBR) |
| `OPUS_SET_FORCE_CHANNELS` / `OPUS_GET_FORCE_CHANNELS` | Present | Equivalent | `SetForceChannels`, `ForceChannels`; forced-mono packet and state-propagation tests |
| `OPUS_SET_SIGNAL` / `OPUS_GET_SIGNAL` | Present | Equivalent | `SetSignalType`, `SignalType`; request state is independent from Application. Under `ModePolicyLibopus` the hint sets the voice estimate as in libopus; under `ModePolicyLegacy` it only steers the Go mode and bandwidth rules |
| `OPUS_GET_LOOKAHEAD` | Present | Full | `Lookahead` returns Fs/400 + Fs/250 (the Opus-layer delay compensation), or Fs/400 for RESTRICTED_LOWDELAY / RESTRICTED_CELT, as libopus |
| `OPUS_SET_LSB_DEPTH` / `OPUS_GET_LSB_DEPTH` | Present | Full | `SetLSBDepth`, `LSBDepth`; min(call depth, setting) drives the CELT silence test and dynalloc noise floor, the tonality analysis and (libopus policy) the digital-silence / DTX decisions; the sweep covers it |
| `OPUS_SET_EXPERT_FRAME_DURATION` / `OPUS_GET_EXPERT_FRAME_DURATION` | Present | Equivalent | `SetExpertFrameDuration`, `ExpertFrameDuration`; all-rate/PCM/multistream tests and `opusref` semantic comparisons |
| `OPUS_SET_PREDICTION_DISABLED` / `OPUS_GET_PREDICTION_DISABLED` | Present | Equivalent | `SetPredictionDisabled`, `PredictionDisabled`; under `ModePolicyLibopus` SILK reduced dependency and CELT prediction 0 as libopus (audit `pred` 16/16); under `ModePolicyLegacy` it steers the mode away from SILK/hybrid |
| `OPUS_SET_DRED_DURATION` / `OPUS_GET_DRED_DURATION` | Absent | Out of scope | DRED payload transport is opaque; neural recovery is outside the compatibility claim |
| `OPUS_SET_DNN_BLOB` | Absent | Out of scope | DNN blob loading is outside the compatibility claim |
| `OPUS_SET_OSCE_BWE` / `OPUS_GET_OSCE_BWE` | Absent | Out of scope | OSCE bandwidth-extension DSP is outside the compatibility claim |
| `OPUS_SET_QEXT` / `OPUS_GET_QEXT` | Absent | Out of scope | QEXT payloads are transported opaquely; codec/DSP processing is outside scope |
| `OPUS_SET_IGNORE_EXTENSIONS` / `OPUS_GET_IGNORE_EXTENSIONS` | Absent | Out of scope | Packet extensions are parsed/generated explicitly; decoder extension-policy CTLs are outside scope |

## Decoder CTLs

| libopus CTL | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `OPUS_SET_GAIN` / `OPUS_GET_GAIN` | Present | Equivalent | `SetGain`, `Gain` on single-stream, multistream and projection decoders; the gain is applied in float32 with libopus's celt_exp2 (audit 648/648) |
| `OPUS_GET_LAST_PACKET_DURATION` | Present | Equivalent | `GetLastPacketDuration`; packet/reset tests |
| `OPUS_GET_PITCH` | Present | Equivalent | `Pitch48kHz` reports libopus's value (48 kHz samples; CELT post-filter period or the voiced SILK lag, kept over a reset); `Pitch` scales it to the output rate |
| `OPUS_GET_FINAL_RANGE` | Present | Equivalent | `FinalRange`; PLC, SILK/hybrid FEC, multistream XOR, and entropy-range tests |
| `OPUS_GET_BANDWIDTH` | Present | Equivalent | `Bandwidth`, `GetBandwidth`; getter tests include pre-decode and reset `BandwidthAuto` |
| `OPUS_SET_PHASE_INVERSION_DISABLED` / `OPUS_GET_PHASE_INVERSION_DISABLED` | Present | Equivalent | Setter/getter and stereo round-trip tests |
| DRED decoder CTLs | Absent | Out of scope | DRED neural PLC/FEC is outside the compatibility claim |

## Decoder Loss-Recovery Calls

| libopus behavior | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| PLC with explicit missing duration | Present | Equivalent | PCM-typed `DecodePLC` variants; duration grid, initial zero, mode transition, and transactional tests |
| FEC with explicit missing duration | Present | Equivalent | PCM-typed FEC variants; packed first-frame, PLC-prefix, unavailable-FEC, and libopus LBRR tests |
| Multistream/surround PLC and FEC | Present | Equivalent | Matching multistream methods inherited by surround; atomic multi-decoder recovery tests |
| Legacy inferred-duration FEC | Present | Partial | `DecodeFEC` preserves the v1 inferred-duration and CELT-only error contract; explicit-duration methods provide the libopus-like contract |

## Packet, Repacketizer, and PCM Helpers

| libopus function | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `opus_packet_get_bandwidth` | Present | Partial | `PacketGetBandwidth`; validates complete framing and can reject input that libopus's shallow helper accepts |
| `opus_packet_get_samples_per_frame` | Present | Partial | `PacketGetSamplesPerFrame`; complete-framing validation is intentionally stricter |
| `opus_packet_get_nb_channels` | Present | Partial | `PacketGetNumChannels`; complete-framing validation is intentionally stricter |
| `opus_packet_get_nb_frames` | Present | Partial | `PacketGetNumFrames`; complete-framing validation is intentionally stricter |
| `opus_packet_get_nb_samples` / `opus_decoder_get_nb_samples` | Present | Partial | `PacketGetNumSamples`; full framing and 120 ms duration validation are stricter |
| `opus_packet_parse` | Present | Equivalent | `PacketParse`; frames alias the packet; libopus comparison on the official vectors and random/malformed packets |
| Complete packet inspection | Present | Equivalent within Go API | `InspectPacket` validates once and returns all TOC-derived packet metadata at a requested output rate |
| `opus_packet_has_lbrr` | Present | Equivalent | `PacketHasLBRR`; packed-packet tests inspect the recoverable first frame |
| `opus_pcm_soft_clip` | Present | Equivalent | `SoftClipFloat32`; argument, continuity, and bounded-output tests |
| `opus_repacketizer_*` | Present | Equivalent | Repacketizer API; round-trip, mismatch, padding, and 120 ms limit tests |
| `opus_packet_pad` / `opus_packet_unpad` | Present | Equivalent | Packet padding round-trip and canonical unpadding tests |
| `opus_multistream_packet_pad` / `opus_multistream_packet_unpad` | Present | Equivalent | Multistream padding/unpadding tests |

## Multistream CTLs

| libopus CTL | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `OPUS_MULTISTREAM_GET_ENCODER_STATE` | Present | Equivalent | `StreamEncoder`; child-state and interoperability tests |
| `OPUS_MULTISTREAM_GET_DECODER_STATE` | Present | Equivalent | `StreamDecoder`; child-state and transactional recovery tests |
| Generic encoder/decoder CTLs on multistream states | Present | Partial | Encoder broadcasts cover application, signal, bitrate, VBR/CVBR, complexity, DTX/FEC/loss, LSB depth, prediction/phase controls, bandwidth, and expert duration. Decoder broadcasts cover gain and phase controls; scalar GETs query the first stream, bitrate is aggregate, and final range is XORed. Per-stream access covers remaining controls, but convenience is not exhaustive |

## Projection CTLs

| libopus CTL | Surface | Semantics | Evidence / note |
|---|---:|---:|---|
| `OPUS_PROJECTION_GET_DEMIXING_MATRIX_GAIN` | Present | Equivalent | `MappingMatrix.Gain`; matrix validation and projection interoperability tests |
| `OPUS_PROJECTION_GET_DEMIXING_MATRIX_SIZE` | Present | Equivalent | Matrix dimensions and serialized byte size; construction/serialization tests |
| `OPUS_PROJECTION_GET_DEMIXING_MATRIX` | Present | Equivalent | `MappingMatrix.Bytes` and projection decoder construction; round-trip and libopus tests |
| Generic/multistream CTLs on projection states | Present | Partial | `ProjectionEncoder` forwards most encoder controls to its inner multistream encoder but lacks the `GetBandwidth` alias (`Bandwidth` exists). `ProjectionDecoder` provides `FinalRange`, `StreamDecoder`, gain, PLC and explicit-duration FEC, but lacks the aggregate `Bandwidth`/`GetBandwidth`, `Mapping`, `GetLastPacketDuration`, legacy `DecodeFEC`, and phase-inversion controls. Per-stream access through `StreamDecoder` covers the remaining controls |
