# SILK/Hybrid Mode-Rate-Quality Policy Diff

Last reviewed: 2026-07-17

> **Status (2026-09-30):** this document describes the Go policy, which is
> now `ModePolicyLegacy` (the default before v1.5.0). `ModePolicyLibopus`,
> the default since v1.5.0, ports libopus's decisions listed below (mode
> thresholds and hysteresis, bandwidth switching, SILK internal rate, hybrid
> allocation, stereo width, DTX, FEC) and is byte-identical to libopus
> 1.6.1 in its tested configurations; see `docs/CURRENT_IMPLEMENTATION.md`.
>
> The "Current Go" cells below are the 2026-07-17 legacy-policy comparison
> and do not include later additions under the libopus policy (for example
> `ApplicationRestrictedSILK` and `ApplicationRestrictedCELT`, or the later
> packet-duration work). Treat this table as the legacy-policy history, not
> as current default status.

Scope: Phase D-1 only. This document compares libopus 1.6.1 mode decision and
rate-control policy against the current Go implementation. It deliberately does
not change any mode gate; Phase D-2 must use the real-corpus scoreboard before
changing policy.

Reference files used:

- libopus `src/opus_encoder.c`
- libopus `silk/control_codec.c`
- libopus `silk/control_SNR.c`
- libopus `silk/float/process_gains_FLP.c`
- libopus `silk/float/noise_shape_analysis_FLP.c`
- current Go `opus.go`, `bandwidth_detect.go`, and `internal/silk/*`

## Summary

The current Go encoder has standards-compliant CELT, limited SILK-only, and
initial hybrid output, but its top-level policy is hand-gated. libopus makes the
same decisions through a coupled policy: analysis-derived voice/music estimates,
bitrate-equivalent thresholds with hysteresis, bandwidth switching, LBRR and DTX
state, SILK internal-rate control, hybrid SILK/CELT allocation, and stereo-width
reduction all feed one decision loop.

The most important current gap is not a missing bitstream primitive. It is that
Go selects SILK/hybrid only inside conservative voice gates, then relies on
simpler rate allocation once inside those gates.

## Mode Decision Diff

| Area | libopus 1.6.1 | Current Go | Status |
|---|---|---|---|
| Analysis input | Uses analysis state, `voice_ratio`, tonality/music heuristics, application, signal CTL, previous mode, and detected bandwidth. | Uses `ApplicationVOIP` or explicit `SignalVoice` for predictive-mode intent. `SignalMusic` keeps the packet on CELT. FFT bandwidth/sparsity only narrows bandwidth and protects sparse hybrid tones. | Partial |
| Forced mode | Has internal force-mode controls and restricted SILK/CELT applications. | Public `ApplicationRestrictedLowDelay` blocks predictive modes; no public force SILK/CELT mode. | Partial |
| SILK entry | Uses mode threshold tables for voice/music, bitrate, bandwidth, channel count, previous mode hysteresis, and FEC pressure. | Enters SILK-only only for voice intent, non-low-delay, non-disabled prediction, native SILK bandwidth compatibility, and bitrate <= 40 kbps mono / 48 kbps stereo, plus 8 kbps per channel with active FEC. | Partial |
| Hybrid entry | Uses the same mode decision loop and chooses hybrid when predictive mode and SWB/FB bandwidth are appropriate. | Enters hybrid only for voice intent, 20 ms base frames, 24/48 kHz SWB/FB bandwidth, bitrate above SILK-only and <= 112 kbps mono / 192 kbps stereo, plus 16 kbps per channel with active FEC. | Partial |
| Music predictive mode | libopus still has music-side thresholds and can use mode decisions based on analysis, not only caller intent. | `SignalMusic` explicitly prevents SILK/hybrid routing. | Unsupported |
| Hysteresis | Uses threshold/hysteresis tables and previous mode state. | Keeps previous mode only for CELT/SILK/hybrid transition redundancy and one-frame hybrid deferral; mode thresholds themselves have no hysteresis table. | Partial |
| Frame duration | `OPUS_SET_EXPERT_FRAME_DURATION` and `frame_size_select()` can alter the chosen analysis/encode frame duration. | `SetExpertFrameDuration` selects 2.5 through 120 ms or argument-derived duration for single-stream, multistream, surround, and projection encoders. Fixed mode consumes the selected prefix of the caller's available frame. | Supported |

## Bandwidth Policy Diff

| Area | libopus 1.6.1 | Current Go | Status |
|---|---|---|---|
| Automatic bandwidth | Uses mono/stereo voice/music threshold tables, equivalent bitrate, previous auto bandwidth, max bandwidth, user bandwidth, and detected bandwidth. | Uses Nyquist cap, forced/max bandwidth, coarse bitrate thresholds, and signal FFT narrowing. | Partial |
| SILK internal rate | `silk_control_audio_bandwidth()` and control state can switch NB/MB/WB with bitrate and bandwidth constraints. | SILK internal rate is fixed from input: 8/12/16 kHz native, 24/48 kHz downsampled to 16 kHz WB. | Partial |
| Hybrid bandwidth | Hybrid is tied to SWB/FB mode decision and available rate. | Hybrid uses 24 kHz SWB or 48 kHz FB/SWB after `selectHybridBandwidth`; sparse low-band tones can keep hybrid from being narrowed away. | Partial |
| Stereo width | libopus reduces stereo width at low bitrates, including hybrid/SILK width state. | Top-level stereo width reduction is not ported; stereo SILK uses mid/side coding but not libopus' full width policy. | Unsupported |

## Rate-Control Diff

| Area | libopus 1.6.1 | Current Go | Status |
|---|---|---|---|
| User bitrate conversion | `user_bitrate_to_bitrate()` accounts for frame size, overhead, and max packet limits. | `SetBitrate` supports auto/max and numeric rates; auto follows a simpler frame-size/sample-rate/channel formula. | Partial |
| SILK target rate | `silk_control_encoder()` sets SILK target rate, LBRR state, packet loss, DTX, complexity, internal sample rate, and SNR. | Top-level pushes bitrate/rate mode/FEC/loss to the internal SILK encoder; several SILK analysis components are ported, but not the full control loop. | Partial |
| Hybrid split | libopus subtracts SILK rate from total rate, lets CELT choose the hybrid VBR size after its header analysis, calls `ec_enc_shrink`, then performs allocation. | Hybrid writes SILK first into one shared range stream. For non-redundant VBR/CVBR, CELT derives its share from the actual SILK prefix rate, applies the existing high-band activity calibration, clamps against the post-header `min_allowed`, shrinks, and only then allocates pulses. Final range and libopus cross-decode regressions cover hard-onset nominal overshoot. CBR and redundancy remain fixed-size. The broader SILK target-rate policy is still simplified. | Partial |
| CVBR/VBR | libopus defaults to constrained VBR and uses reservoir/constraint behavior across modes. | CELT has VBR/CVBR; SILK/hybrid use simplified target sizing and natural-size paths in selected cases. | Partial |
| DTX | libopus DTX decision is integrated with SILK and top-level mode state. | Public DTX exists; digital silence emits minimal packets and is handled specially, but broader libopus DTX mode decision is not fully equivalent. | Partial |
| LBRR/FEC | libopus LBRR setup adjusts gain increases based on previous LBRR and packet loss. | LBRR/FEC encode/decode is implemented for mono/stereo SILK-only and hybrid; gain-increase scheduling is ported in the internal SILK layer. | Mostly supported |

## SILK Quality-Control Diff

| Area | libopus 1.6.1 | Current Go | Status |
|---|---|---|---|
| SNR target | `silk_control_SNR()` maps target rate to residual quantizer SNR tables. | Table mapping is ported and feeds noise-shape/process-gains paths. | Supported |
| Noise shape | `noise_shape_analysis_FLP` uses speech activity, input quality, coding quality, LTPCorr, tilt, harmonic shaping, and bandwidth expansion. | Large parts are ported; several staging guards remain around stereo/hybrid/transparent NLSF paths. | Partial |
| Pitch/LTP | libopus uses full pitch analysis, LTP coding, and delayed-decision NSQ integration. | Pitch search and delayed-decision NSQ have been substantially ported, but not every mode-control and co-optimization path is equivalent. | Partial |
| Stereo SILK | libopus has mature stereo prediction, width, and bitrate allocation policy. | Stereo mid/side encode/decode and LBRR exist; stereo policy remains narrower and less fully psychoacoustic. | Partial |

## Transition/Redundancy Diff

| Area | libopus 1.6.1 | Current Go | Status |
|---|---|---|---|
| CELT <-> SILK/hybrid transition | Uses 5 ms redundant CELT frames, celt-to-silk flags, redundancy byte limits, and previous-mode state. | Both directions are implemented for SILK-only and hybrid, including one-frame hybrid deferral and decoder crossfades. | Mostly supported |
| PLC/FEC continuity | libopus has integrated PLC/FEC state update through decoder control. | Public PLC and FEC are implemented for CELT-only, SILK-only, and hybrid; SILK PLC is not bit-exact but continuity is guarded. | Mostly supported |

## D-2 Candidate Gates To Measure First

Do not change these gates without a real-corpus scoreboard cell showing a
per-bit improvement or an interoperability necessity.

| Candidate | Current gate | Measurement needed |
|---|---|---|
| Music/auto predictive entry | `SignalMusic` blocks SILK/hybrid. | Compare music and mixed corpus at 16/24/32/48/64 kbps; require `gap_snr_matched_db` and `ratio_bytes_matched` to improve. |
| SILK-only upper bound | 40 kbps mono / 48 kbps stereo, plus FEC extension. | Speech/noisy/onset corpus at 32/48/64 kbps, with and without loss. |
| Hybrid lower/upper bounds | Above SILK-only, up to 112 kbps mono / 192 kbps stereo. | 24/48 kHz speech and mixed corpus; D-2 Iteration 0 removed the baseline encode-size errors, so future bound changes can be judged on gap and byte deltas. |
| Automatic bandwidth narrowing | Coarse Go thresholds plus FFT narrowing. | Compare forced bandwidth vs auto cells; track first TOC config and matched SNR. |
| Stereo width policy | No libopus-equivalent top-level width reduction. | Stereo speech and mixed corpus; track L/R SNR, correlation, clipping, and bytes. |

## Post-Audit Phase 3 Closeout (2026-07-17)

Phase 3 adopted no additional production gate. The libopus-style unified
predictive threshold candidate was rejected because target clean/noisy speech
did not improve and stereo-speech bytes increased by 63.3%. A narrower
active-broadband exit from low-rate SILK to CELT was also rejected: targeted
onset/source average matched gaps regressed by 0.11/0.09 dB while loss-0 bytes
increased by 2%/1%.

These are two consecutive failures under the plan's stopping rule. The
remaining partial/unsupported rows above continue to describe real known gaps;
they are intentionally not hidden behind a policy gate without a measured
per-bit win. Full evidence is in
`.claude/memory/iterations/silk-hybrid-policy-phase3-2026-07-17.md`.

## Legacy vs Libopus Policy on the Real Corpus (2026-09-30)

The real-corpus scoreboard (`TestOpusRealCorpusMatchedBitrateScoreboard`,
complexity 5, CVBR, 16–64 kbps, 0/5/10/20 % loss) was run once per policy
(`OPUS_REAL_CORPUS_POLICY=legacy|libopus`). The reference is the system
libopus with the same settings.

- **Libopus policy:** its byte totals equal libopus's in every cell (ratio
  1.000, one cell at 0.998), and its SNR is within 0.1 dB of libopus in every
  class. The modes and bandwidths match libopus: fullband hybrid for speech
  and fullband CELT for music.
- **Legacy policy at 16–32 kbps:** it codes speech as wideband SILK
  (8 kHz audio), where libopus uses fullband hybrid. It also undershoots the
  requested bitrate on speech (0.42–0.73× libopus's bytes on the clean and
  stereo speech clips). It codes the music clip as narrowband CELT (4 kHz
  audio) at every bitrate up to 64 kbps, and the mixed speech+tone clip as
  narrowband in about half of its frames.
- Waveform SNR hides this: narrowband coding puts every bit below 4 kHz, so
  Legacy's matched-byte SNR looks 1.6–4.2 dB better on music. The high-band
  measurement below (channel 0, 1024-point Hann frames, fraction of the
  input's energy above 4 kHz present in the decoded output, and the mean
  log-spectral distance over 0–20 kHz) shows what is lost:

| Clip | kbps | Legacy >4 kHz kept | Legacy LSD | Libopus >4 kHz kept | Libopus LSD |
|---|---:|---:|---:|---:|---:|
| clean speech | 16 / 32 | 0.06 / 0.03 | 12.3 / 13.1 dB | 0.46 / 0.77 | 6.9 / 6.1 dB |
| noisy speech | 16 / 32 | 0.11 / 0.08 | 37.1 / 36.8 dB | 0.51 / 0.68 | 5.8 / 5.3 dB |
| speech (6 s) | 16 / 32 | 0.16 / 0.15 | 21.6 / 21.5 dB | 0.62 / 0.71 | 6.5 / 5.8 dB |
| mixed | 16 / 32 / 64 | 0.01 / 0.02 / 0.35 | 37.8 / 31.1 / 16.5 dB | 0.80 / 0.73 / 0.74 | 6.1 / 5.2 / 3.8 dB |
| music | 16 / 32 / 64 | 0.00 / 0.00 / 0.00 | 35.1 / 34.4 / 33.8 dB | 0.44 / 0.95 / 0.83 | 6.5 / 5.8 / 5.1 dB |

At 64 kbps both policies code speech as fullband hybrid and their results are
nearly identical.

A trial run of the test suite with Libopus as the default found four bugs,
all fixed on 2026-09-30, and extended the oracle sweep to catch them:

- Libopus policy, CBR packets over 20 ms (40–120 ms): the repacketizer took
  each padded frame packet's padding header as frame data. The resulting
  packets were misparsed by every decoder, including libopus (84 of 240 new
  sweep cells differed; `71452b7`).
- Libopus policy, 2.5–10 ms CELT frames with `SetPacketPadding`: a panic
  (`c9a5a78`).
- `FinalRange` after SILK packets (the SILK encoder's range was read instead
  of the packet's range coder's) and after transition packets (the redundant
  frame's range was never XORed in): 1,090 of the 3,204 sweep cells reported
  a wrong range (`d9b6fbd`).
- The decoder decoded 0/1-byte CELT and hybrid frames (DTX packets) as data
  and kept the previous final range, where libopus conceals them in the
  previous mode and reports zero (`fdf5772`).

The sweep now checks both the encoder's and a decoder's final range against
libopus for every packet. Making Libopus the default broke 30 tests of
Legacy-specific behaviour (mode and bandwidth choices, CBR padding of
silence, immediate DTX); they now pin `ModePolicyLegacy`. The flip also
exposed two gaps, both fixed: `SetPacketPadding` was only honoured for CELT
packets under the libopus policy, and Legacy's forced-mono helper encoder
took the default policy instead of its parent's.

**Decision (2026-09-30):** `ModePolicyLibopus` is the default of every
encoder from v1.5.0; `ModePolicyLegacy` stays selectable.

## Guardrails

- Keep range-coder changes out of Phase D unless a failing bitstream requires
  them.
- Treat higher SNR with materially higher `own_bytes` as a rate trade-off, not a
  quality win.
- Use `docs/REAL_CORPUS_SCOREBOARD.md` before any D-2 branch and keep one
  policy gate per branch.
