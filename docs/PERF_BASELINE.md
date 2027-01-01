# Performance Baseline

Last measured: 2026-12-28 (initial harness baseline 2026-07-18)

This baseline records the Phase 3-1 public benchmark harness. Future Phase 3
optimization iterations should compare against this file with `benchstat` or an
equivalent before/after benchmark table. A claimed performance win needs at
least 5% improvement in time or allocations and must preserve packet bytes or
decoded PCM for representative inputs.

## Benchmark Harness

Command:

```text
go test -run '^$' -bench '^BenchmarkPerf/' -benchtime=200ms -count=5 -benchmem .
```

Short smoke command:

```text
go test -run '^$' -bench '^BenchmarkPerf/' -benchtime=1x -benchmem .
```

Environment:

```text
goos: windows
goarch: amd64
Go: go1.26.5 windows/amd64
OS: Microsoft Windows 11 Home 10.0.22631
CPU: 11th Gen Intel(R) Core(TM) i7-11700 @ 2.50GHz
logical CPUs: 16
package: github.com/darui3018823/opus
source base before Phase 3-1 commit: b0044dd
```

Workloads:

| Workload | Encoder setup | Signal |
|---|---|---|
| `celt/mono/48k/20ms` | `ApplicationAudio`, 96 kbps, `SignalMusic` | broadband music-like harmonic frame |
| `celt/stereo/48k/20ms` | `ApplicationAudio`, 128 kbps, `SignalMusic` | broadband music-like harmonic frame |
| `silk/mono/48k/20ms` | `ApplicationVOIP`, 24 kbps, `SignalVoice` | deterministic speech-like frame |
| `silk/stereo/48k/20ms` | `ApplicationVOIP`, 36 kbps, `SignalVoice` | deterministic speech-like frame |
| `hybrid/mono/48k/20ms` | `ApplicationVOIP`, 64 kbps, `SignalVoice` | speech-like frame plus high-band tone |
| `hybrid/stereo/48k/20ms` | `ApplicationVOIP`, 96 kbps, `SignalVoice` | speech-like frame plus high-band tone |

Each benchmark validates the generated packet's TOC mode and 20 ms duration
before timing starts. Since v1.5.0 made `ModePolicyLibopus` the default, the
harness pins `ModePolicyLegacy` so that the workloads keep their modes and
these numbers stay comparable; `BenchmarkPerfVsLibopus` below times both
policies.

## Median Results

Medians from five runs:

| Benchmark | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| `BenchmarkPerf/encode/celt/mono/48k/20ms-16` | 374810 | 182730 | 245 |
| `BenchmarkPerf/decode/celt/mono/48k/20ms-16` | 226426 | 114833 | 123 |
| `BenchmarkPerf/encode/celt/stereo/48k/20ms-16` | 463695 | 277111 | 352 |
| `BenchmarkPerf/decode/celt/stereo/48k/20ms-16` | 356998 | 213512 | 166 |
| `BenchmarkPerf/encode/silk/mono/48k/20ms-16` | 5594485 | 683858 | 8407 |
| `BenchmarkPerf/decode/silk/mono/48k/20ms-16` | 56689 | 44940 | 51 |
| `BenchmarkPerf/encode/silk/stereo/48k/20ms-16` | 20143800 | 5095172 | 14060 |
| `BenchmarkPerf/decode/silk/stereo/48k/20ms-16` | 116918 | 98306 | 89 |
| `BenchmarkPerf/encode/hybrid/mono/48k/20ms-16` | 3544840 | 670307 | 4517 |
| `BenchmarkPerf/decode/hybrid/mono/48k/20ms-16` | 195856 | 139174 | 94 |
| `BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16` | 12391829 | 3226950 | 10867 |
| `BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16` | 351388 | 276985 | 148 |

## Raw Output

```text
goos: windows
goarch: amd64
pkg: github.com/darui3018823/opus
cpu: 11th Gen Intel(R) Core(TM) i7-11700 @ 2.50GHz
BenchmarkPerf/encode/celt/mono/48k/20ms-16         	     614	    553286 ns/op	  182741 B/op	     245 allocs/op
BenchmarkPerf/encode/celt/mono/48k/20ms-16         	     644	    383187 ns/op	  182726 B/op	     245 allocs/op
BenchmarkPerf/encode/celt/mono/48k/20ms-16         	     618	    374810 ns/op	  182742 B/op	     245 allocs/op
BenchmarkPerf/encode/celt/mono/48k/20ms-16         	     724	    340323 ns/op	  182730 B/op	     245 allocs/op
BenchmarkPerf/encode/celt/mono/48k/20ms-16         	     778	    349270 ns/op	  182728 B/op	     245 allocs/op
BenchmarkPerf/decode/celt/mono/48k/20ms-16         	     996	    257095 ns/op	  114833 B/op	     123 allocs/op
BenchmarkPerf/decode/celt/mono/48k/20ms-16         	    1102	    241880 ns/op	  114840 B/op	     123 allocs/op
BenchmarkPerf/decode/celt/mono/48k/20ms-16         	    1104	    226426 ns/op	  114838 B/op	     123 allocs/op
BenchmarkPerf/decode/celt/mono/48k/20ms-16         	    1135	    219945 ns/op	  114830 B/op	     123 allocs/op
BenchmarkPerf/decode/celt/mono/48k/20ms-16         	    1140	    216153 ns/op	  114825 B/op	     123 allocs/op
BenchmarkPerf/encode/celt/stereo/48k/20ms-16       	     505	    458229 ns/op	  277111 B/op	     352 allocs/op
BenchmarkPerf/encode/celt/stereo/48k/20ms-16       	     518	    492906 ns/op	  277090 B/op	     352 allocs/op
BenchmarkPerf/encode/celt/stereo/48k/20ms-16       	     494	    463695 ns/op	  277122 B/op	     352 allocs/op
BenchmarkPerf/encode/celt/stereo/48k/20ms-16       	     544	    471085 ns/op	  277125 B/op	     352 allocs/op
BenchmarkPerf/encode/celt/stereo/48k/20ms-16       	     505	    440483 ns/op	  277111 B/op	     352 allocs/op
BenchmarkPerf/decode/celt/stereo/48k/20ms-16       	     744	    328846 ns/op	  213531 B/op	     166 allocs/op
BenchmarkPerf/decode/celt/stereo/48k/20ms-16       	     652	    370454 ns/op	  213562 B/op	     166 allocs/op
BenchmarkPerf/decode/celt/stereo/48k/20ms-16       	     698	    356998 ns/op	  213505 B/op	     166 allocs/op
BenchmarkPerf/decode/celt/stereo/48k/20ms-16       	     631	    342089 ns/op	  213512 B/op	     166 allocs/op
BenchmarkPerf/decode/celt/stereo/48k/20ms-16       	     704	    391441 ns/op	  213496 B/op	     166 allocs/op
BenchmarkPerf/encode/silk/mono/48k/20ms-16         	      38	   5684339 ns/op	  683858 B/op	    8407 allocs/op
BenchmarkPerf/encode/silk/mono/48k/20ms-16         	      40	   5493475 ns/op	  688078 B/op	    8464 allocs/op
BenchmarkPerf/encode/silk/mono/48k/20ms-16         	      40	   5594485 ns/op	  688083 B/op	    8464 allocs/op
BenchmarkPerf/encode/silk/mono/48k/20ms-16         	      36	   5558683 ns/op	  678934 B/op	    8339 allocs/op
BenchmarkPerf/encode/silk/mono/48k/20ms-16         	      38	   6116232 ns/op	  683858 B/op	    8407 allocs/op
BenchmarkPerf/decode/silk/mono/48k/20ms-16         	    3945	     58577 ns/op	   44939 B/op	      51 allocs/op
BenchmarkPerf/decode/silk/mono/48k/20ms-16         	    4537	     54145 ns/op	   44940 B/op	      51 allocs/op
BenchmarkPerf/decode/silk/mono/48k/20ms-16         	    4650	     51409 ns/op	   44939 B/op	      51 allocs/op
BenchmarkPerf/decode/silk/mono/48k/20ms-16         	    3976	     57954 ns/op	   44940 B/op	      51 allocs/op
BenchmarkPerf/decode/silk/mono/48k/20ms-16         	    3714	     56689 ns/op	   44940 B/op	      51 allocs/op
BenchmarkPerf/encode/silk/stereo/48k/20ms-16       	      22	  19619423 ns/op	 5095172 B/op	   14060 allocs/op
BenchmarkPerf/encode/silk/stereo/48k/20ms-16       	      25	  20365804 ns/op	 5178321 B/op	   14318 allocs/op
BenchmarkPerf/encode/silk/stereo/48k/20ms-16       	      19	  20143800 ns/op	 4988754 B/op	   13749 allocs/op
BenchmarkPerf/encode/silk/stereo/48k/20ms-16       	      22	  21526895 ns/op	 5095155 B/op	   14060 allocs/op
BenchmarkPerf/encode/silk/stereo/48k/20ms-16       	      22	  19513936 ns/op	 5095150 B/op	   14060 allocs/op
BenchmarkPerf/decode/silk/stereo/48k/20ms-16       	    2258	    126948 ns/op	   98305 B/op	      89 allocs/op
BenchmarkPerf/decode/silk/stereo/48k/20ms-16       	    2328	    116918 ns/op	   98306 B/op	      89 allocs/op
BenchmarkPerf/decode/silk/stereo/48k/20ms-16       	    2074	    125415 ns/op	   98307 B/op	      89 allocs/op
BenchmarkPerf/decode/silk/stereo/48k/20ms-16       	    2149	    106664 ns/op	   98308 B/op	      89 allocs/op
BenchmarkPerf/decode/silk/stereo/48k/20ms-16       	    2185	    104203 ns/op	   98305 B/op	      89 allocs/op
BenchmarkPerf/encode/hybrid/mono/48k/20ms-16       	      69	   3533735 ns/op	  674826 B/op	    4577 allocs/op
BenchmarkPerf/encode/hybrid/mono/48k/20ms-16       	      58	   3507891 ns/op	  668613 B/op	    4494 allocs/op
BenchmarkPerf/encode/hybrid/mono/48k/20ms-16       	      58	   3716669 ns/op	  668613 B/op	    4494 allocs/op
BenchmarkPerf/encode/hybrid/mono/48k/20ms-16       	      64	   3630075 ns/op	  672635 B/op	    4549 allocs/op
BenchmarkPerf/encode/hybrid/mono/48k/20ms-16       	      60	   3544840 ns/op	  670307 B/op	    4517 allocs/op
BenchmarkPerf/decode/hybrid/mono/48k/20ms-16       	    1303	    198104 ns/op	  139174 B/op	      94 allocs/op
BenchmarkPerf/decode/hybrid/mono/48k/20ms-16       	    1386	    167967 ns/op	  139167 B/op	      94 allocs/op
BenchmarkPerf/decode/hybrid/mono/48k/20ms-16       	    1461	    172437 ns/op	  139163 B/op	      94 allocs/op
BenchmarkPerf/decode/hybrid/mono/48k/20ms-16       	    1302	    195856 ns/op	  139175 B/op	      94 allocs/op
BenchmarkPerf/decode/hybrid/mono/48k/20ms-16       	    1411	    208802 ns/op	  139177 B/op	      94 allocs/op
BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16     	      21	  12814533 ns/op	 3226950 B/op	   10867 allocs/op
BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16     	      21	  12181419 ns/op	 3226946 B/op	   10867 allocs/op
BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16     	      21	  12391829 ns/op	 3226952 B/op	   10867 allocs/op
BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16     	      22	  12395818 ns/op	 3211733 B/op	   10795 allocs/op
BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16     	      21	  12138771 ns/op	 3226952 B/op	   10867 allocs/op
BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16     	     714	    408285 ns/op	  276990 B/op	     148 allocs/op
BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16     	     727	    316587 ns/op	  276971 B/op	     148 allocs/op
BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16     	     656	    371267 ns/op	  276985 B/op	     148 allocs/op
BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16     	     733	    351388 ns/op	  276965 B/op	     148 allocs/op
BenchmarkPerf/decode/hybrid/stereo/48k/20ms-16     	     646	    322342 ns/op	  276993 B/op	     148 allocs/op
PASS
ok  	github.com/darui3018823/opus	69.906s
```

## Phase 3-2 Comparison: NSQ Restore Buffer Reuse

Change: `restoreFrameState` now restores saved SILK NSQ history into existing
encoder buffers when possible, while `snapshotFrameState` remains a deep copy.

Command:

```text
go test -run '^$' -bench '^BenchmarkPerf/' -benchtime=200ms -count=5 -benchmem .
```

Median comparison:

| Benchmark | Baseline ns/op | New ns/op | Time | Baseline B/op | New B/op | Allocation |
|---|---:|---:|---:|---:|---:|---:|
| `BenchmarkPerf/encode/silk/mono/48k/20ms-16` | 5594485 | 5118559 | -8.5% | 683858 | 686536 | +0.4% |
| `BenchmarkPerf/encode/silk/stereo/48k/20ms-16` | 20143800 | 18465131 | -8.3% | 5095172 | 4663431 | -8.4% |
| `BenchmarkPerf/encode/hybrid/mono/48k/20ms-16` | 3544840 | 3413251 | -3.7% | 670307 | 657077 | -2.0% |
| `BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16` | 12391829 | 12004582 | -3.1% | 3226950 | 2962475 | -8.2% |

The change is confined to SILK encoder speculative state rollback, so CELT-only
and decode workloads are outside the expected effect surface.

## Phase 3-3 Comparison: Noise-Shape Scratch Reuse

Change: `analyzeNoiseShapeFLP` now reuses per-subframe scratch slices within
one analysis call for windowing, autocorrelation, Schur reflection
coefficients, and AR coefficients.

The parent commit `aef1481` was measured in a detached temporary worktree with
the same command used for the new result:

```text
go test -run '^$' -bench '^BenchmarkPerf/encode/(silk|hybrid)/stereo/48k/20ms$' -benchtime=1s -count=5 -benchmem .
```

Median comparison against parent `aef1481`:

| Benchmark | Parent ns/op | New ns/op | Time | Parent B/op | New B/op | Allocation |
|---|---:|---:|---:|---:|---:|---:|
| `BenchmarkPerf/encode/silk/stereo/48k/20ms-16` | 21135259 | 20171730 | -4.6% | 4766144 | 3156567 | -33.8% |
| `BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16` | 13511848 | 13134365 | -2.8% | 2978435 | 2262515 | -24.1% |

## Phase 3-4 Comparison: Noise-Shape Input Buffer Reuse

Change: `noiseShapeAnalysisBuffer` now reuses an internal SILK encoder scratch
buffer across analysis calls and explicitly clears the prefix that was
previously zero-filled by `make`.

The parent commit `7f0456f` was measured in a detached temporary worktree with
the same command used for the new result:

```text
go test -run '^$' -bench '^BenchmarkPerf/encode/(silk|hybrid)/stereo/48k/20ms$' -benchtime=1s -count=5 -benchmem .
```

Median comparison against parent `7f0456f`:

| Benchmark | Parent ns/op | New ns/op | Time | Parent B/op | New B/op | Allocation |
|---|---:|---:|---:|---:|---:|---:|
| `BenchmarkPerf/encode/silk/stereo/48k/20ms-16` | 18640968 | 18501940 | -0.7% | 3156568 | 2776086 | -12.1% |
| `BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16` | 12137100 | 12289418 | +1.3% | 2262512 | 2093297 | -7.5% |

## Phase 3-5 Comparison: Warped-Autocorrelation Stack Scratch

Change: `silkWarpedAutocorrelationFLP` now uses fixed local arrays for its
small state and accumulator scratch instead of allocating slices per call.

The parent commit `bbd2cb7` was measured in a detached temporary worktree with
the same command used for the new result:

```text
go test -run '^$' -bench '^BenchmarkPerf/encode/(silk|hybrid)/stereo/48k/20ms$' -benchtime=1s -count=5 -benchmem .
```

Median comparison against parent `bbd2cb7`:

| Benchmark | Parent ns/op | New ns/op | Time | Parent B/op | New B/op | Alloc count |
|---|---:|---:|---:|---:|---:|---:|
| `BenchmarkPerf/encode/silk/stereo/48k/20ms-16` | 18943641 | 18238496 | -3.7% | 2776087 | 2639102 | -7.6% |
| `BenchmarkPerf/encode/hybrid/stereo/48k/20ms-16` | 11984445 | 11935686 | -0.4% | 2093298 | 2032371 | -4.2% |

## Post-Audit Phase 4: SILK/Hybrid Allocation and Runtime

The post-audit phase used the same public workloads with a stricter top-level
benchmark match:

```text
go test -run '^$' -bench '^BenchmarkPerf$/encode/(silk|hybrid)/(mono|stereo)/48k/20ms$' -benchtime=1s -count=5 -benchmem .
```

An exact regression test hashes packet lengths, all packet bytes, and encoder
final ranges across 64 deterministic frames for every predictive workload.
All three adopted iterations preserve those four digests.

### Fresh Phase Baseline and Final Allocation

Time measurements varied with machine load, so adoption used same-window
immediate-parent comparisons. Allocation measurements were stable enough for a
cumulative phase comparison:

| Workload | Baseline B/op | Final B/op | Change | Baseline allocs/op | Final allocs/op | Change |
|---|---:|---:|---:|---:|---:|---:|
| `encode/silk/mono/48k/20ms` | 672231 | 285942 | -57.5% | 8541 | 2239 | -73.8% |
| `encode/silk/stereo/48k/20ms` | 2102575 | 1413062 | -32.8% | 10973 | 5416 | -50.6% |
| `encode/hybrid/mono/48k/20ms` | 585975 | 388481 | -33.7% | 4409 | 1290 | -70.7% |
| `encode/hybrid/stereo/48k/20ms` | 1793724 | 1311290 | -26.9% | 9457 | 4035 | -57.3% |

### Adopted Iterations

1. `silkLPCInversePredGainQ12` now uses fixed maximum-order scratch. Against
   the fresh phase baseline, SILK mono improved 8.7% in time and 40.5% in
   bytes/op; hybrid mono improved 22.8% in bytes/op. All four allocation counts
   fell by 29-50%.
2. `nlsfToLPCLibopus` now uses fixed scratch for its cosine, polynomial, and
   coefficient workspaces. Against its immediate parent, bytes/op fell by
   6.8-28.8% and allocation counts by 29-48% across all four workloads.
3. Each SILK encoder now reuses its maximum four delayed-decision NSQ candidate
   states. In a detached-parent same-window comparison, SILK stereo bytes/op
   fell 20.3% and hybrid stereo 10.7%; target time improved 2.7% and 0.4%.
   Mono time stayed within 3.1% of the parent.

### Post-Audit Medium NLSF Scratch (2026-07-18)

`reconstructNLSFQ15` now keeps its maximum-order predictor and residual
workspaces on the stack while preserving a separately owned output slice. The
four 64-frame packet/final-range digests are unchanged by this allocation-only
change. Under the same short-run comparison window, SILK mono fell from about
282,492 B/op and 2,221 allocs/op to about 249,518 B/op and 1,706 allocs/op
(11.7% and 23.2% reductions).

The final five-run, one-second measurement used:

```text
go test -run '^$' -bench '^BenchmarkPerf$/^encode$/^(silk|hybrid)$' -benchtime=1s -count=5 -benchmem .
```

| Workload | median ns/op | median B/op | median allocs/op |
|---|---:|---:|---:|
| `encode/silk/mono/48k/20ms` | 4,843,162 | 251,941 | 1,711 |
| `encode/silk/stereo/48k/20ms` | 16,609,720 | 1,376,153 | 4,839 |
| `encode/hybrid/mono/48k/20ms` | 3,009,211 | 372,065 | 1,033 |
| `encode/hybrid/stereo/48k/20ms` | 11,149,658 | 1,274,750 | 3,464 |

### Long-Running Stream Benchmark

`BenchmarkPerfLongStream` continuously encodes 256 frames (5.12 seconds of
audio) per operation and reports throughput, packet bytes, and live-heap growth
after a warm-up frame and forced GC.

```text
go test -run '^$' -bench '^BenchmarkPerfLongStream$/encode/(silk|hybrid)/(mono|stereo)/48k/20ms$' -benchtime=1x -count=5 -benchmem .
```

Final medians:

| Workload | ns/op | frames/s | packet B/frame | B/op | allocs/op | retained B |
|---|---:|---:|---:|---:|---:|---:|
| `encode/silk/mono/48k/20ms` | 1214496700 | 210.8 | 96.16 | 72940048 | 570119 | 432 |
| `encode/silk/stereo/48k/20ms` | 4278088000 | 59.84 | 171.8 | 367526120 | 1407096 | 4608 |
| `encode/hybrid/mono/48k/20ms` | 744996600 | 343.6 | 161.0 | 99566128 | 330784 | 384 |
| `encode/hybrid/stereo/48k/20ms` | 2825355700 | 90.61 | 241.0 | 337954136 | 1044052 | 4992 |

The retained live heap remains bounded after the stream; it does not scale
with the 256 encoded frames. Residual profiles rank NLSF reconstruction/LPC
result buffers first for allocation count, with delayed-decision quantizer and
CELT transform working storage remaining significant for stereo and hybrid.

### NLSF Destination Scratch (2026-07-21)

The encoder's bounded NLSF residual search now reuses stack-backed trial,
reconstruction, and LPC destination buffers. Existing allocating wrappers
remain available internally for results that escape the search. All four
64-frame packet/final-range digests are unchanged.

Same-window three-run medians for the target stereo workloads:

| workload | before B/op | after B/op | before allocs/op | after allocs/op |
|---|---:|---:|---:|---:|
| `encode/silk/stereo/48k/20ms` | 1,376,152 | 1,273,821 | 4,839 | 3,179 |
| `encode/hybrid/stereo/48k/20ms` | 1,274,752 | 1,173,521 | 3,464 | 1,821 |

The final SILK/hybrid mono medians were 161,256 B/op with 231 allocs/op and
327,171 B/op with 298 allocs/op. The 256-frame benchmark retained only
384-4,880 median live bytes, with unchanged packet bytes/frame, so the reduced
temporary allocation did not become retained stream state.

## Comparison With libopus (2026-09-30)

`BenchmarkPerfVsLibopus` (opusref build tag) runs the workloads above through
this library under both mode policies and through the linked system libopus
(MSYS2 build, with its SIMD kernels). The encoders get the same float32 input;
both decoders get the same libopus-encoded packets. The workload name is the
Legacy policy's mode, and the libopus policy can pick another mode for the
same settings, so the encode ratio compares Go with the libopus policy
against libopus. The times are per 20 ms frame, medians of three
300 ms runs on the machine above:

```text
go test -tags opusref -run '^$' -bench '^BenchmarkPerfVsLibopus/' -benchtime=300ms -count=3 .
```

| Workload | Go Legacy enc | Go Libopus enc | libopus enc | ratio | Go dec | libopus dec | ratio |
|---|---:|---:|---:|---:|---:|---:|---:|
| `celt/mono/48k/20ms` | 316 µs | 209 µs | 66 µs | 3.2x | 135 µs | 20 µs | 6.7x |
| `celt/stereo/48k/20ms` | 429 µs | 317 µs | 94 µs | 3.4x | 199 µs | 35 µs | 5.7x |
| `hybrid/mono/48k/20ms` | 571 µs | 449 µs | 161 µs | 2.8x | 94 µs | 26 µs | 3.6x |
| `hybrid/stereo/48k/20ms` | 941 µs | 313 µs | 108 µs | 2.9x | 157 µs | 32 µs | 4.9x |
| `silk/mono/48k/20ms` | 793 µs | 419 µs | 170 µs | 2.5x | 94 µs | 24 µs | 3.9x |
| `silk/stereo/48k/20ms` | 1230 µs | 1133 µs | 304 µs | 3.7x | 170 µs | 48 µs | 3.5x |

Go runs the libopus float path in scalar float32 (without FMA, for
cross-architecture determinism), and libopus uses SSE/AVX kernels, so it is
2.5 to 3.7 times slower to encode and 3.5 to 6.7 times slower to decode. Even
the slowest case is about 6 % of real time (1.2 ms per 20 ms frame). The CELT
decoder has the largest gap and is the first optimisation target.

## Allocation and Hot-Path Pass (2026-10-15)

Branch `perf/decoder-encoder-optimization`, from v1.6.0 (`2edb1c2`). Every
change keeps decoded PCM, final range and encoded packets bit-identical:
`TestOfficialVectorDecodeDigests` pins the decode of all 12 RFC 8251 vectors
at six output configurations against v1.6.0, and
`TestPerfPredictivePacketRegression` / `TestPerfDefaultPolicyPacketRegression`
pin the encoder under both mode policies. The full `opusref` suite passes.

New harnesses:

- `BenchmarkDecodeOfficialVectors` decodes each official vector from a fresh
  decoder at 48 kHz stereo int16 and reports `x-realtime`.
- `BenchmarkPerfDefault` runs the default `ModePolicyLibopus` encoder;
  `BenchmarkPerf` keeps pinning `ModePolicyLegacy`.

```text
go test -run '^$' -bench 'BenchmarkDecodeOfficialVectors|BenchmarkPerfDefault' -benchmem -benchtime 2s -count 6 .
```

Main changes:

- CELT `U(n,k)` from a dense precomputed table instead of a `sync.Map`
  lookup (17 % of decode CPU).
- Decoder-owned buffers for the backward MDCT and FFT, CELT synthesis and
  band decoding, the packet PCM, the int16 soft clip and SILK resampling and
  synthesis. `celt.Decoder.Decode` and the internal decode paths return
  buffers valid until the next call; the public `DecodeFloat` still returns
  a new slice.
- The SILK encoder no longer runs the float64 noise-shape analysis whose
  results the float32 libopus port overrides.
- `pitchXcorr32` computes four lags per pass, each still summed in order.
- Encoder input conditioning, forward MDCT, SILK pulse blocks, NSQ and
  pitch-analysis buffers are reused.

Official vectors, 48 kHz stereo int16, medians of six 2 s runs:

| Vector | v1.6.0 | now | change | alloc v1.6.0 | alloc now |
|---|---:|---:|---:|---:|---:|
| tv01 | 328.2 ms | 174.9 ms | -47 % | 282.9 MiB | 6.8 MiB |
| tv02 | 53.9 ms | 42.4 ms | -21 % | 84.7 MiB | 12.2 MiB |
| tv03 | 53.4 ms | 42.8 ms | -20 % | 82.8 MiB | 15.4 MiB |
| tv04 | 77.7 ms | 63.4 ms | -18 % | 113.2 MiB | 23.1 MiB |
| tv05 | 180.9 ms | 123.3 ms | -32 % | 297.3 MiB | 23.3 MiB |
| tv06 | 181.4 ms | 121.7 ms | -33 % | 278.1 MiB | 21.5 MiB |
| tv07 | 155.8 ms | 95.3 ms | -39 % | 182.5 MiB | 5.5 MiB |
| tv08 | 166.2 ms | 94.8 ms | -43 % | 261.5 MiB | 3.8 MiB |
| tv09 | 342.7 ms | 143.6 ms | -58 % | 274.4 MiB | 3.7 MiB |
| tv10 | 383.9 ms | 185.1 ms | -52 % | 348.1 MiB | 14.3 MiB |
| tv11 | 271.5 ms | 127.4 ms | -53 % | 283.3 MiB | 3.2 MiB |
| tv12 | 70.3 ms | 51.5 ms | -27 % | 123.1 MiB | 10.8 MiB |

Default-policy encoder, per 20 ms frame:

| Workload | v1.6.0 | now | change | alloc v1.6.0 | alloc now |
|---|---:|---:|---:|---:|---:|
| `celt/mono/96k` | 202 µs | 128 µs | -37 % | 63 KiB | 23 KiB |
| `celt/stereo/128k` | 312 µs | 206 µs | -34 % | 109 KiB | 35 KiB |
| `silk/mono/12k` | 738 µs | 496 µs | -33 % | 245 KiB | 118 KiB |
| `silk/stereo/12k` | 793 µs | 532 µs | -33 % | 274 KiB | 129 KiB |
| `hybrid/mono/24k` | 426 µs | 300 µs | -30 % | 179 KiB | 89 KiB |
| `hybrid/stereo/36k` | 1151 µs | 801 µs | -30 % | 424 KiB | 212 KiB |

For reference, pion/opus (commit `44637de`) decodes the 12 vectors in 0.90 s
on the same machine, against 1.30 s now and 2.54 s for v1.6.0; both decoders
match the reference output to within 1 LSB.

Against libopus (`BenchmarkPerfVsLibopus`, same command and machine as the
2026-09-30 table, medians of three 300 ms runs):

| Workload | Go Legacy enc | Go Libopus enc | libopus enc | ratio | Go dec | libopus dec | ratio |
|---|---:|---:|---:|---:|---:|---:|---:|
| `celt/mono/48k/20ms` | 237 µs | 130 µs | 64 µs | 2.0x | 49 µs | 19 µs | 2.5x |
| `celt/stereo/48k/20ms` | 320 µs | 212 µs | 88 µs | 2.4x | 82 µs | 34 µs | 2.4x |
| `hybrid/mono/48k/20ms` | 404 µs | 292 µs | 153 µs | 1.9x | 61 µs | 25 µs | 2.5x |
| `hybrid/stereo/48k/20ms` | 707 µs | 212 µs | 104 µs | 2.0x | 73 µs | 31 µs | 2.4x |
| `silk/mono/48k/20ms` | 526 µs | 304 µs | 159 µs | 1.9x | 58 µs | 24 µs | 2.5x |
| `silk/stereo/48k/20ms` | 821 µs | 792 µs | 294 µs | 2.7x | 117 µs | 45 µs | 2.6x |

The encode ratio fell from 2.5-3.7x to 1.9-2.7x and the decode ratio from
3.5-6.7x to 2.4-2.6x. Remaining candidates are recorded in
`.claude/tasks/implementation/performance-optimization-2026-10-15.md`.

## Real-Audio Comparison With ffmpeg's libopus (2026-10-16)

A 280 s stereo music track from YouTube (its own Opus stream, ~130 kb/s)
was decoded and re-encoded at 32/64/128 kb/s (VBR, complexity 10) by this
codec and by the SIMD libopus inside ffmpeg 8.1.2, on commit `af80912`.
Full tables, method and caveats:
[real-audio comparison](../.claude/tasks/investigation/real-audio-libopus-comparison-2026-10-16.md).

| | libopus (ffmpeg) | this codec |
|---|---:|---:|
| Decoder agreement with libopus | - | 99.925% identical samples, max 1 LSB |
| Encoder SNR 32k / 64k / 128k (Go in constrained VBR, see note) | 10.87 / 14.14 / 22.14 dB | 10.99 / 14.19 / 21.55 dB |
| Same mode (TOC) as libopus | - | 100% of packets |
| Decode, x realtime | 361 | 225 |
| Encode 64k, x realtime | 164 | 76 |
| Peak working set | ~20 MB (incl. ffmpeg) | 15-17 MB |

Per 20 ms frame the Go decoder takes about 89 µs and the 64k encoder about
264 µs (0.4% and 1.3% of one core in real time).

Correction (same day): ffmpeg's `-vbr on` is unconstrained VBR and this
encoder defaults to constrained VBR, so the SNR row above compares
different modes. With matched unconstrained VBR over nine genres and four
bitrates (36 cells), the Go encoder is within -0.03 to +0.25 dB of libopus,
uses 0% to 1.5% more bits, picks the same mode for every packet and emits
byte-identical packets for a median 76.7% of frames. Against pion/opus on
the same machine the decoder now takes 1.06x as long over the 12 vectors.
Details in the investigation note linked above.

## Final Comparison With v1.6.0 (2026-10-17)

Same machine, same hour, `go test -bench 'BenchmarkDecodeOfficialVectors|BenchmarkPerfDefault' -benchmem -benchtime 2s -count 6`:
v1.6.0 (`2edb1c2`, with this branch's benchmark files copied in) against
this branch at `e00a575`. All differences have p = 0.002 (n = 6). Output is
unchanged: decoded PCM, final range and encoded bytes match v1.6.0 (the
digest tests, which were recorded from v1.6.0, and the opusref suite; real
audio: five tracks at 16/64/128 kb/s encode to the same bytes with v1.6.0
and this branch, and a YouTube Opus stream decodes to the same PCM).

| Benchmark | v1.6.0 | now | time | alloc v1.6.0 | alloc now | allocs v1.6.0 | allocs now |
|---|---:|---:|---:|---:|---:|---:|---:|
| tv01 (CELT) | 333.2 ms | 138.9 ms | -58% | 282.9 MiB | 6.1 MiB | 341k | 26k |
| tv02 (SILK) | 54.4 ms | 34.3 ms | -37% | 84.7 MiB | 1.7 MiB | 78k | 4.5k |
| tv05 (hybrid) | 182.6 ms | 92.1 ms | -50% | 297.3 MiB | 3.0 MiB | 186k | 11k |
| tv09 | 347.1 ms | 114.7 ms | -67% | 274.4 MiB | 3.3 MiB | 382k | 12k |
| tv10 | 385.6 ms | 145.6 ms | -62% | 348.1 MiB | 6.3 MiB | 427k | 25k |
| tv12 (SILK) | 70.9 ms | 39.8 ms | -44% | 123.1 MiB | 2.6 MiB | 71k | 6.8k |
| encode celt/mono/96k | 207.7 µs | 104.7 µs | -50% | 63.4 KiB | 1.8 KiB | 193 | 16 |
| encode celt/stereo/128k | 302.8 µs | 165.1 µs | -45% | 109.4 KiB | 2.8 KiB | 320 | 17 |
| encode silk/mono/12k | 754.8 µs | 394.5 µs | -48% | 245.0 KiB | 28.4 KiB | 1041 | 141 |
| encode silk/stereo/12k | 798.9 µs | 422.6 µs | -47% | 273.7 KiB | 47.3 KiB | 1044 | 131 |
| encode hybrid/mono/24k | 423.8 µs | 235.8 µs | -44% | 179.3 KiB | 13.3 KiB | 405 | 81 |
| encode hybrid/stereo/36k | 1149.1 µs | 624.1 µs | -46% | 424.0 KiB | 47.9 KiB | 1223 | 196 |
| decode FEC voip/mono/32k | 107.5 µs | 50.0 µs | -53% | 126.0 KiB | 0.6 KiB | 74 | 4 |

Geometric mean over all 21 benchmarks: time -50.1%, bytes allocated
-97.6%, allocations -93.1%. All 12 vectors: -37% to -67%.

Against pion/opus (`44637de`) on the same machine (2026-10-16), the decoder
takes 1.06x as long over the 12 vectors (2.8x before this branch) and is
faster on tv02 to tv06 and tv12. Against plain-C libopus 1.6.1 (gcc -O2, no
intrinsics) it takes 1.6x for decode and 1.6x to 1.7x for encode; the
profile comparison that explains the remaining gap is in
`.claude/tasks/investigation/plainc-parity-and-profile-2026-10-16.md`
(branch `fix/encoder-plainc-parity`).

## v1.7.0 Release Measurement (2026-10-17)

One session on the machine above (Intel Core i7-11700, Windows 11, Go
1.26.5), each tool run in turn so they do not compete for the CPU: v1.6.0
(`2edb1c2`) and v1.7.0 (`ea88c1b`, the merge of PR #32). Output is identical
between the two: a 600-cell random matrix (2.5 to 60 ms frames, CBR, CVBR
and VBR, in-band FEC with loss, PLC, DTX, complexity 0 to 10, 8 to 48 kHz,
mono and stereo, both encoder profiles) gives the same packets, final ranges
and decoded PCM for about 330,000 packets.

![RFC 8251 vector decode time](images/perf-v1.7.0-vectors.png)

RFC 8251 vectors, int16 `Decode` into a new decoder per run, against
pion/opus (`44637de`) in the same benchmark (medians of five 1 s runs):

| Vector | v1.6.0 | v1.7.0 | pion/opus | v1.7.0 / pion | alloc v1.6.0 | alloc v1.7.0 | alloc pion |
|---|---:|---:|---:|---:|---:|---:|---:|
| tv01 | 416.7 ms | 130.7 ms | 114.5 ms | 1.14x | 282.9 MiB | 6.1 MiB | 307.3 KiB |
| tv02 | 83.7 ms | 32.8 ms | 40.4 ms | 0.81x | 84.7 MiB | 1.7 MiB | 153.5 KiB |
| tv03 | 72.8 ms | 31.8 ms | 40.2 ms | 0.79x | 82.8 MiB | 1.7 MiB | 162.1 KiB |
| tv04 | 101.4 ms | 44.5 ms | 58.7 ms | 0.76x | 113.1 MiB | 1.7 MiB | 170.4 KiB |
| tv05 | 230.1 ms | 89.4 ms | 99.3 ms | 0.90x | 297.3 MiB | 3.0 MiB | 290.5 KiB |
| tv06 | 219.4 ms | 88.2 ms | 97.0 ms | 0.91x | 278.1 MiB | 2.9 MiB | 302.7 KiB |
| tv07 | 168.8 ms | 71.9 ms | 60.3 ms | 1.19x | 182.5 MiB | 4.6 MiB | 251.8 KiB |
| tv08 | 192.0 ms | 71.8 ms | 62.9 ms | 1.14x | 261.5 MiB | 3.4 MiB | 333.5 KiB |
| tv09 | 356.3 ms | 109.4 ms | 101.9 ms | 1.07x | 274.4 MiB | 3.3 MiB | 315.2 KiB |
| tv10 | 392.2 ms | 139.1 ms | 132.3 ms | 1.05x | 348.1 MiB | 6.2 MiB | 741.0 KiB |
| tv11 | 283.8 ms | 95.8 ms | 89.6 ms | 1.07x | 283.3 MiB | 3.0 MiB | 354.6 KiB |
| tv12 | 82.2 ms | 38.0 ms | 44.6 ms | 0.85x | 123.1 MiB | 2.6 MiB | 289.3 KiB |

All twelve: 2599 ms (v1.6.0), 943 ms (v1.7.0), 942 ms (pion/opus). The
allocations counted here include creating the decoder, so v1.7.0's are
mostly its preallocated scratch; pion/opus allocates less.

![Encoder time and allocation](images/perf-v1.7.0-encode.png)

`BenchmarkPerfDefault` and `BenchmarkPerfDefaultDecodeFEC` (default
profile, per 20 ms frame, `-benchtime 2s -count 6`, interleaved; every
difference has p = 0.002):

| Benchmark | v1.6.0 | v1.7.0 | time | alloc v1.6.0 | alloc v1.7.0 | allocs v1.6.0 | allocs v1.7.0 |
|---|---:|---:|---:|---:|---:|---:|---:|
| encode celt/mono/96k | 206.9 µs | 103.5 µs | -50% | 63.4 KiB | 1.8 KiB | 193 | 16 |
| encode celt/stereo/128k | 312.7 µs | 163.9 µs | -48% | 109.4 KiB | 2.8 KiB | 320 | 17 |
| encode silk/mono/12k | 746.3 µs | 379.9 µs | -49% | 245.1 KiB | 6.8 KiB | 1042 | 111 |
| encode silk/stereo/12k | 795.6 µs | 401.5 µs | -50% | 273.7 KiB | 6.6 KiB | 1044 | 107 |
| encode hybrid/mono/24k | 424.7 µs | 228.9 µs | -46% | 179.2 KiB | 6.3 KiB | 405 | 75 |
| encode hybrid/stereo/36k | 1132.0 µs | 613.1 µs | -46% | 424.2 KiB | 29.8 KiB | 1224 | 178 |
| decode FEC voip/mono/20k | 49.0 µs | 24.2 µs | -51% | 50.7 KiB | 1.4 KiB | 62 | 4 |
| decode FEC voip/stereo/24k | 77.0 µs | 38.4 µs | -50% | 100.6 KiB | 2.4 KiB | 84 | 1 |
| decode FEC voip/mono/32k | 108.3 µs | 48.8 µs | -55% | 126.0 KiB | 0.6 KiB | 74 | 4 |

Geometric mean over these nine: time -49%, bytes allocated -97%.

![Real audio against libopus](images/perf-v1.7.0-libopus.png)

Real audio: four 48 kHz stereo tracks (J-POP, speech, two lossless music
tracks; 19 minutes in all) encoded at complexity 10 and decoded at 64 kb/s,
whole process including file I/O, median of three runs. libopus 1.6.1 is
`opus_demo` built with gcc 16.1 -O2, once without intrinsics (plain C, the
build the oracle tests compare against) and once with its SSE/AVX kernels:

| Task (times real time) | v1.6.0 | v1.7.0 | libopus plain-C | libopus SIMD |
|---|---:|---:|---:|---:|
| encode 16 kb/s | 54x | 85x | 138x | 179x |
| encode 64 kb/s | 54x | 84x | 130x | 165x |
| encode 128 kb/s | 43x | 68x | 104x | 135x |
| decode 64 kb/s | 130x | 308x | 489x | 508x |

v1.7.0 takes 1.5x to 1.6x plain-C libopus's time for both encode and
decode (2.5x to 3.8x for v1.6.0). A 20 ms frame costs it about 0.2 to 0.3 ms
to encode and 0.07 ms to decode.

## SIMD Kernels, Phase 1 (2026-11-23)

Branch `perf/simd-pitch-xcorr` adds `internal/kernels` with amd64 SSE/AVX
versions of the CELT pitch cross-correlation, the SILK IIR/FIR resampler's
8-tap interpolation and the float-to-int16 PCM conversion. Output is
bit-identical (official-vector and packet digests, a 600-cell random codec
matrix against `main` and `-tags purego`). Interleaved A/B against `main`
(`8f3b430`), 8 rounds, `-cpu=1`, on a 2-vCPU Intel Xeon (2.3 GHz) Linux VM
with Go 1.27.4:

| Benchmark | main | branch | change |
|---|---:|---:|---:|
| encode celt/mono/96k | 90.8 µs | 83.7 µs | −7.7% |
| encode celt/stereo/128k | 143.2 µs | 137.4 µs | −4.1% |
| decode FEC voip/stereo/24k | 43.3 µs | 33.9 µs | −21.7% |
| tv02 | 31.8 ms | 21.6 ms | −32.2% |
| tv03 | 30.0 ms | 22.1 ms | −26.3% |
| tv04 | 42.3 ms | 31.2 ms | −26.1% |
| tv12 | 34.4 ms | 27.6 ms | −19.9% |

Geometric mean over the 21 benchmarks: −10.4%; SILK/hybrid encode is
unchanged. Method, all rows and the next phases:
[SIMD kernels spec](../.claude/specs/simd-kernels-v2.md).

## SIMD Kernels, Phase 2a (2026-11-24)

Branch `perf/simd-nsq-deldec` (on phase 1) runs the SILK delayed-decision
quantizer's warped AR noise-shaping filter and short-term prediction for
all decision states at once (SSE4.1). Packets are unchanged (digests and
an 800-cell SILK matrix against `main` and `-tags purego`). Same VM as
phase 1, min of 25 interleaved runs pinned to one CPU, against phase 1:

| Workload | complexity 5 (default) | complexity 10 |
|---|---:|---:|
| silk/mono/12k | −5.3% | −18.8% |
| silk/stereo/12k | −4.4% | −21.3% |
| hybrid/mono/24k | −3.0% | −14.2% |
| hybrid/stereo/36k | −4.1% | −16.3% |

The gain grows with the state count (2 at complexity 2–5, 4 at 8–10).
Details: [SIMD kernels spec](../.claude/specs/simd-kernels-v2.md).

## SIMD Kernels, Phase 2b (2026-11-24)

The same branch also runs the rest of each state's quantizer sample
(residual, the two candidates and their state) in lanes. Cumulative
against phase 1, min of 25 interleaved runs pinned to one CPU:

| Workload | complexity 5 (default) | complexity 10 |
|---|---:|---:|
| silk/mono/12k | −8.5% | −37.7% |
| silk/stereo/12k | +2.3% | −34.6% |
| hybrid/mono/24k | +0.3% | −15.7% |
| hybrid/stereo/36k | −4.3% | −17.0% |

Complexity 5 results are within this VM's noise. Packets are unchanged on
amd64 and arm64 (qemu).

## SIMD Kernels, Phase 3a (2026-11-24)

Branch `perf/simd-celt-fft` (on phase 2) adds SSE kernels for the CELT
FFT's radix-3/4/5 stages and the backward MDCT rotations, and reassociates
the SILK decoder's short-term prediction sum (pure Go). Output unchanged
(digests, matrices on amd64 and arm64 under qemu). Min of 15 interleaved
runs pinned to one CPU, against phase 2:

| Benchmark | change |
|---|---:|
| 12 RFC 8251 vectors, total decode time | −8.2% |
| tv01 / tv06 / tv11 (CELT-heavy) | −14.3% / −17.4% / −14.1% |
| encode celt/mono/96k, celt/stereo/128k | −6.8%, −5.1% |

Details: [SIMD kernels spec](../.claude/specs/simd-kernels-v2.md).

## SIMD Kernels, Phase 3b (2026-11-24)

Branch `perf/simd-combfilter` (on phase 3a) runs the decoder's comb
post-filter four samples at a time on SSE builds. Output unchanged. CPU
profiles of tv01/tv09/tv10/tv11 show `PostFilter.Apply` falling from 7.0%
to 3.8% of decode time; timed runs on this VM could not resolve the
change (an unchanged build varied by ±2–3% in total against itself).

## SIMD Kernels, Phase 4 (2026-11-24)

Branch `perf/simd-neon` (on phase 3b) adds NEON versions of every kernel
for arm64 with Go 1.27+. Output is identical to amd64 (digests and both
random matrices under qemu). No arm64 timings are recorded: the only
arm64 available was qemu user-mode emulation. The CI `bench (arm64)` job
will give the first hardware numbers.

## SIMD Kernels, Phase 6 (2026-12-24)

Branch `claude/happy-curie-vvk427` (on `cef922d`) vectorises the rest of the
encoder's analysis and quantizers, and keeps the CELT decoder's synthesis in
float32. Packets, final ranges and PCM are unchanged (2500 random codec
cells, default and `purego`; 300 cells for arm64 under qemu).

Total time of a fixed workload (300 encoded frames of 20 ms, 150 for the
stereo rows of hybrid and SILK; whole official vectors decoded), 48 kHz,
minimum of 12 interleaved runs pinned to one CPU of a shared Linux VM with
AVX2, Go 1.27.5. The names give channels, bitrate and complexity:

| Workload | base | branch | change |
|---|---:|---:|---:|
| encode celt/stereo/128k/c10 | 75.9 ms | 37.2 ms | −51.1% |
| encode celt/stereo/64k/c10 | 54.4 ms | 26.0 ms | −52.2% |
| encode celt/mono/64k/c10 | 42.8 ms | 18.2 ms | −57.6% |
| encode celt/stereo/128k/c5 | 49.5 ms | 24.5 ms | −50.5% |
| encode hybrid/mono/24k/c10 | 83.7 ms | 46.7 ms | −44.3% |
| encode hybrid/stereo/36k/c10 | 52.2 ms | 29.9 ms | −42.7% |
| encode silk/mono/12k/c10 | 72.7 ms | 40.5 ms | −44.3% |
| encode silk/mono/12k/c5 | 45.1 ms | 28.3 ms | −37.2% |
| encode silk/mono/12k/c1 | 21.9 ms | 14.9 ms | −31.8% |
| encode silk/stereo/20k/c10 | 55.1 ms | 28.3 ms | −48.6% |
| decode tv01 | 122.3 ms | 77.3 ms | −36.8% |
| decode tv02 | 21.4 ms | 18.0 ms | −15.7% |
| decode tv03 | 22.3 ms | 18.9 ms | −15.6% |
| decode tv04 | 33.4 ms | 28.5 ms | −14.7% |
| decode tv05 | 67.6 ms | 50.1 ms | −25.8% |
| decode tv06 | 69.2 ms | 51.0 ms | −26.3% |
| decode tv07 | 61.4 ms | 39.1 ms | −36.4% |
| decode tv08 | 61.0 ms | 37.9 ms | −37.8% |
| decode tv09 | 100.1 ms | 73.9 ms | −26.2% |
| decode tv10 | 124.1 ms | 90.4 ms | −27.2% |
| decode tv11 | 78.5 ms | 49.9 ms | −36.4% |
| decode tv12 | 27.2 ms | 19.9 ms | −27.1% |

Geometric mean: −36.9%. With `-tags purego`, CELT encoding takes about 20%
and decoding about 38% less time than before; SILK and hybrid encoding are
within noise.

The same workloads in libopus 1.6.1 on the same VM (gcc, CMake build;
minimum of 24 runs, interleaved with 8 of the branch), as branch time over
libopus time:

| | C without SIMD | C with SIMD |
|---|---:|---:|
| encode, geometric mean | 0.65 | 0.86 |
| encode silk/mono/12k/c1 | 1.37 | 1.59 |
| decode, geometric mean | 0.80 | 0.81 |

SILK at complexity 1 is the one workload where libopus is faster. Run to
run, results on this VM vary by about ±3–6%.

## SIMD Kernels, Phase 7 (2026-12-25)

Branch `claude/lucid-turing-wyhqw8` (on `7d34e5b`) covers what phase 6 left:
the CELT analysis and band coding, SILK at low complexity and in the rate
loop, and the synthesis of all decoder modes. Packets, final ranges and PCM
are unchanged (3000 random codec cells, default and `purego`; 300 cells for
arm64 under qemu).

Total time of a fixed workload, 48 kHz, minimum of 5 interleaved runs pinned
to one CPU of a shared Linux VM (Xeon of the Cascade Lake family, AVX2), Go
1.27.5. The names are those of phase 6; the times are from another VM and
workload, so compare only within a row:

| Workload | base | branch | change |
|---|---:|---:|---:|
| encode celt/stereo/128k/c10 | 46.1 ms | 38.2 ms | −17.2% |
| encode celt/stereo/64k/c10 | 33.8 ms | 28.1 ms | −16.9% |
| encode celt/mono/64k/c10 | 23.9 ms | 19.5 ms | −18.5% |
| encode celt/stereo/128k/c5 | 32.0 ms | 25.2 ms | −21.5% |
| encode hybrid/mono/24k/c10 | 40.9 ms | 29.7 ms | −27.3% |
| encode hybrid/stereo/36k/c10 | 37.6 ms | 27.8 ms | −26.1% |
| encode silk/mono/12k/c10 | 64.4 ms | 39.9 ms | −38.0% |
| encode silk/mono/12k/c5 | 46.5 ms | 34.3 ms | −26.2% |
| encode silk/mono/12k/c1 | 31.8 ms | 20.2 ms | −36.5% |
| encode silk/stereo/20k/c10 | 38.1 ms | 27.7 ms | −27.2% |
| decode tv01 | 91.5 ms | 72.9 ms | −20.4% |
| decode tv02 | 20.9 ms | 12.3 ms | −41.3% |
| decode tv03 | 22.1 ms | 12.4 ms | −43.7% |
| decode tv04 | 33.0 ms | 16.9 ms | −48.8% |
| decode tv05 | 59.9 ms | 34.8 ms | −41.9% |
| decode tv06 | 59.5 ms | 35.4 ms | −40.5% |
| decode tv07 | 46.5 ms | 36.2 ms | −22.1% |
| decode tv08 | 46.2 ms | 33.3 ms | −27.9% |
| decode tv09 | 84.8 ms | 61.9 ms | −27.0% |
| decode tv10 | 106.2 ms | 74.3 ms | −30.0% |
| decode tv11 | 58.1 ms | 45.4 ms | −21.9% |
| decode tv12 | 24.0 ms | 12.9 ms | −46.0% |

Geometric mean: −25.9% for encoding, −35.0% for decoding, −31.0% over all.

With `-tags purego` (4 runs) encoding takes 10% less time (CELT −5%, hybrid
−9%, SILK −15%) and decoding 20% less; no row is slower. Allocations per
operation are the same or lower in every `BenchmarkPerf*` workload.

The comparison with libopus was not repeated. No arm64 timings are recorded;
most kernels of this phase have no NEON version, so arm64 gains what the Go
code gains.

## SIMD Kernels & Allocation Cleanup, Phase 8 (2026-12-26)

Commits `5aaafea`..`4ed4241` on `dev` (base `0ae1e94`, the merge of PR #57)
target the remaining post-phase-7 hotspots on amd64, eliminate per-frame heap
allocations in the SILK/hybrid encoder, and bring 26 phase-7/8 kernels to
FMA-free ARM64 NEON. Packets, final ranges, and decoded PCM are bit-identical
to `0ae1e94` across default amd64, `-tags purego`, and arm64 (verified under
`qemu-aarch64`).

Median of 5 interleaved runs (`-cpu=1`, `-benchtime=400ms` for encode with
`-benchmem`, `-benchtime=300ms` for official vectors) on a shared Linux VM
(`Intel(R) Xeon(R) CPU @ 2.00GHz`, AVX2), Go 1.27.4, comparing `0ae1e94`
(`base`) against `4ed4241` (`dev`):

### Encode (`BenchmarkPerfDefault` and `BenchmarkPerfDefaultComplexity10`)

| Workload | base | dev | time Δ | allocs (base → dev) |
|---|---:|---:|---:|---:|
| `encode/celt/mono/96k` | 86.0 µs | 84.6 µs | −1.62% | 1088 B / 8 → 1088 B / 8 |
| `encode/celt/stereo/128k` | 118.6 µs | 118.7 µs | +0.11% | 1592 B / 9 → 1593 B / 9 |
| `encode/hybrid/mono/24k` | 191.5 µs | 183.7 µs | −4.08% | 2587 B / 32 → 128 B / 3 |
| `encode/hybrid/stereo/36k` | 550.9 µs | 505.2 µs | −8.30% | 22434 B / 87 → 418 B / 3 |
| `encode/silk/mono/12k` | 323.8 µs | 315.2 µs | −2.67% | 3684 B / 58 → 194 B / 4 |
| `encode/silk/stereo/12k` | 349.1 µs | 337.4 µs | −3.36% | 3656 B / 57 → 210 B / 4 |
| `c10 encode/hybrid/mono/24k` | 239.9 µs | 225.5 µs | −6.00% | 2623 B / 32 → 167 B / 3 |
| `c10 encode/hybrid/stereo/36k` | 627.4 µs | 594.1 µs | −5.30% | 22581 B / 88 → 533 B / 3 |
| `c10 encode/silk/mono/12k` | 384.8 µs | 354.4 µs | −7.90% | 3648 B / 56 → 231 B / 4 |
| `c10 encode/silk/stereo/12k` | 430.9 µs | 409.5 µs | −4.95% | 3777 B / 58 → 272 B / 4 |

### Decode (`BenchmarkDecodeOfficialVectors`)

| Vector | base | dev | change |
|---|---:|---:|---:|
| `tv01` | 130.9 ms | 122.3 ms | −6.53% |
| `tv02` | 21.7 ms | 17.7 ms | −18.42% |
| `tv03` | 20.8 ms | 18.0 ms | −13.39% |
| `tv04` | 28.1 ms | 24.5 ms | −12.66% |
| `tv05` | 59.2 ms | 53.1 ms | −10.30% |
| `tv06` | 59.2 ms | 55.5 ms | −6.24% |
| `tv07` | 61.0 ms | 60.7 ms | −0.35% |
| `tv08` | 57.9 ms | 57.2 ms | −1.15% |
| `tv09` | 106.7 ms | 111.2 ms | +4.26%* |
| `tv10` | 128.4 ms | 124.6 ms | −2.94% |
| `tv11` | 78.7 ms | 76.6 ms | −2.70% |
| `tv12` | 22.1 ms | 20.7 ms | −6.32% |

\* Shared-VM jitter: an 8-round interleaved follow-up on `tv07`–`tv09` measured
`tv09` min 106.3 ms → 105.3 ms (−0.91%, median +1.58%), `tv08` min −2.56%, and
`tv07` min −1.57%.

Geometric mean over `0ae1e94`: −3.36% for `BenchmarkPerfDefault`, −6.05% for
`BenchmarkPerfDefaultComplexity10` (−4.44% across all 10 encode rows), −6.60%
for `BenchmarkDecodeOfficialVectors`, and −5.62% overall (22 rows). No native
arm64 hardware timings are recorded; all 26 new NEON kernels were verified
bit-exact under `qemu-aarch64`.

## SIMD Kernels, Phase 9 (2026-12-27)

Three follow-up commits on `dev` (`37a58f3`..`095f2ad`, base `ce99508`)
target CELT PVQ decode and block ordering without changing packets, final
ranges or decoded PCM:

- `37a58f3`: `pvqV` reads the dense PVQ codebook-size tables
  (`pvqURows`, `pvqUWide`, `pvqUTable`) before the recursive fallback.
- `797fe12`: `cwrsiRows` unpacks `n == 4, k <= 8` bands directly from
  `pvqQuads` and skips the `kernels.CWRSI` call for small bands.
- `095f2ad`: adds `kernels.Interleave` (SSE2 on amd64 for stride 2 and
  strides divisible by 4; generic loop elsewhere) and uses it with
  `kernels.Deinterleave` in `deinterleaveHadamard`/`interleaveHadamard`
  when `hadamard == 0`.

Kernel benchmark (`BenchmarkInterleave`/`BenchmarkDeinterleave`, min of 3
runs, `-cpu=1`, 960 samples, i7-11700):

| stride | Interleave SSE2 | Interleave generic | Deinterleave SSE2 | Deinterleave generic |
|---:|---:|---:|---:|---:|
| 2 | 105.2 ns | 1532 ns | 134.2 ns | 563.6 ns |
| 4 | 143.4 ns | 1103 ns | 145.1 ns | 607.1 ns |
| 8 | 176.5 ns | 1024 ns | 127.9 ns | 1207 ns |

End-to-end interleaved A/B of `BenchmarkPerfDefault` and
`BenchmarkDecodeOfficialVectors` on the shared Windows host could not
resolve the small expected gains: identical binaries differed by 1-5%
across runs, so no end-to-end percentage is claimed. Verification:
`go test -count=1 ./...`, `-tags purego`, race subset, 10 s fuzzing of
`FuzzKernelsFloat`/`FuzzKernelsFixed`, `go vet` (default/`purego`,
amd64/arm64), Go 1.24.11 builds, and the FMA scans all pass. No
`qemu-aarch64` was available; the arm64 path of the new code is the
generic-Go fallback.

## v1.10.0 Against v1.9.1 and libopus (2026-12-27)

i7-11700, Windows 11, Go 1.27.5, code at `e2a1dc7`.

Real audio: a 60 s excerpt from the middle of four 48 kHz stereo tracks (a
J-POP song and a talk, both decoded from Opus, and two lossless rock tracks),
unconstrained VBR, complexity 10, 20 ms frames, int16 input. Whole-process
wall time including file I/O, median of five runs in rotating order, geometric
mean over the tracks. libopus 1.6.1 is `opus_demo` built with gcc 16.1 -O2,
as plain C and with its SSE to AVX2 kernels:

| Task (times real time) | v1.9.1 | v1.10.0 | libopus plain C | libopus SIMD | v1.10.0 / v1.9.1 |
|---|---:|---:|---:|---:|---:|
| encode 16 kb/s | 94x | 275x | 130x | 167x | 2.92 |
| encode 64 kb/s | 91x | 250x | 120x | 153x | 2.76 |
| encode 128 kb/s | 72x | 187x | 96x | 126x | 2.58 |
| decode 64 kb/s | 385x | 684x | 439x | 464x | 1.78 |

Every v1.10.0 packet matched v1.9.1 and plain-C libopus (12 cells of about
3,000 packets), and the decoded PCM matched v1.9.1. All tracks are CELT at 64 and
128 kb/s; at 16 kb/s the talk is all hybrid. No packet was SILK-only;
the low-bitrate speech runs below cover that mode.

Single runs varied by 4% to 15% in most cells and by up to 80% in a few, so
small differences mean little. On two of the tracks, `GOMAXPROCS=1` gave the
same speed, this codec used 31% to 39% fewer CPU cycles than the SIMD
libopus, and building libopus with `-O3` made it at most 6% faster. Other
CPUs, compilers and libopus builds can rank differently.

Low-bitrate speech: two mono recordings (a 24 s test clip and 60 s of the talk
above) at 8 and 12 kb/s, VOIP application, otherwise the same settings and
method. Each source was repeated to 16 to 23 minutes of audio per run. All
packets were SILK-only. Geometric mean over the two sources and two bitrates:

| SILK-only task (times real time) | v1.9.1 | v1.10.0 | libopus plain C | libopus SIMD | v1.10.0 / v1.9.1 | v1.10.0 / SIMD |
|---|---:|---:|---:|---:|---:|---:|
| encode, complexity 5 | 137x | 313x | 225x | 239x | 2.28 | 1.31 |
| encode, complexity 10 | 85x | 244x | 121x | 163x | 2.85 | 1.49 |
| decode the complexity 5 stream | 1407x | 2986x | 1252x | 1293x | 2.12 | 2.31 |
| decode the complexity 10 stream | 1422x | 2995x | 1289x | 1315x | 2.11 | 2.28 |

The smallest encode lead over the SIMD libopus is at 8 kb/s and complexity 5,
about 1.2x. Six of these eight conditions are second measurements: other load
on the PC disturbed the first pass, in which one 8 kb/s, complexity 5 encode
was level with the SIMD libopus (0.98x). Median spread over the final runs was
7%, with a maximum of 50%.

Mono at 16 kb/s and stereo at 16 and 20 kb/s came out 92% to 100% hybrid.
There v1.10.0 encoded 1.40x (complexity 5) and 1.57x (complexity 10) as fast
as the SIMD libopus. In all 16 conditions, SILK-only and hybrid, every packet
matched v1.9.1 and plain-C libopus.

Synthetic benchmarks (`go test -bench`, per 20 ms frame, eight interleaved
rounds against v1.9.1): time -61% in the geometric mean over 22 rows, each
with p <= 0.01.

| Benchmark | v1.9.1 | v1.10.0 | time | allocs/op |
|---|---:|---:|---:|---:|
| encode celt/stereo/128k | 180.0 µs | 67.8 µs | -62% | 13 to 9 |
| encode silk/mono/12k | 405.1 µs | 182.4 µs | -55% | 88 to 4 |
| encode hybrid/stereo/36k | 750.2 µs | 287.1 µs | -62% | 137 to 3 |
| encode silk/stereo/12k, complexity 10 | 772.1 µs | 221.5 µs | -71% | 93 to 4 |
| encode 5.1 | 680.9 µs | 282.7 µs | -58% | 53 to 49 |
| decode celt/stereo | 53.6 µs | 26.9 µs | -50% | 0 |
| decode silk/stereo | 44.8 µs | 15.6 µs | -65% | 0 |
| decode hybrid/stereo | 77.6 µs | 32.7 µs | -58% | 0 |
| decode 5.1 | 117.4 µs | 54.2 µs | -54% | 8 |
| DecodePLC | 218.5 µs | 79.3 µs | -64% | 1 to 4 |

ARM64 is measured in the next section.

## ARM64: v1.10.0 Against v1.9.1 and libopus (2026-12-27)

Google Axion (Neoverse V2, 4 full cores, `c4a-standard-4`), Ubuntu 24.04,
Go 1.27.5. Same method as above with two 60 s tracks (the J-POP song and the
talk) and the talk as mono for SILK-only at 8 and 12 kb/s. Median of seven
runs in rotating order. libopus 1.6.1 is built by its `configure` with gcc 13.3
`-O2`, as plain C and with its default NEON kernels. The median spread was
0.3% and the largest 3.9%.

| Task (times real time) | v1.9.1 | v1.10.0 | libopus plain C | libopus NEON | v1.10.0 / v1.9.1 | v1.10.0 / NEON |
|---|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 90x | 194x | 136x | 161x | 2.17 | 1.21 |
| encode 64 kb/s | 103x | 234x | 143x | 157x | 2.28 | 1.50 |
| encode 128 kb/s | 82x | 175x | 117x | 127x | 2.13 | 1.38 |
| encode SILK-only, complexity 5 | 140x | 227x | 259x | 286x | 1.62 | 0.79 |
| encode SILK-only, complexity 10 | 88x | 163x | 138x | 173x | 1.86 | 0.94 |
| decode 64 kb/s | 461x | 771x | 659x | 677x | 1.67 | 1.14 |
| decode SILK-only, complexity 5 | 1537x | 2435x | 1790x | 1804x | 1.58 | 1.35 |
| decode SILK-only, complexity 10 | 1541x | 2460x | 1803x | 1826x | 1.60 | 1.35 |

SILK-only encoding is the one task where libopus is faster (see the next
section for a later kernel): at complexity 5
also as plain C, at complexity 10 only with NEON. On amd64 this codec leads
there. In a CPU profile of `BenchmarkPerfDefault*/encode/silk/mono`, 73% of the
time is in the noise-shaping quantizer.

Synthetic benchmarks (22 rows, seven interleaved rounds, each p = 0.001): time
-44.5% against v1.9.1 in the geometric mean. The `purego` build is -18.7%, so
the NEON kernels account for about a third of the remaining time. The parity
fixes made after v1.10.0 changed the mean by 0.1%.

Every packet of the ten cells (3,000 each) matched v1.9.1. It also matched a
plain-C libopus built on the VM with `-ffp-contract=off`, except for four
packets of the song at 128 kb/s. Those four come from libopus's `FLOAT_APPROX`,
which its `configure` turns on for x86 and ARM: with `--disable-float-approx`
that cell matches too, on ARM64 and on amd64 (checked on 2026-12-28; this
section first blamed the ARM64 build). gcc's default on ARM64 fuses multiply and add, so a
default libopus build codes many packets differently.

Other ARM64 CPUs (Apple, Cortex-A) can rank differently.

## ARM64: Whole-Loop NSQ Kernel (2026-12-27)

After the section above, `NSQDelDec` also got a NEON version, which runs the
delayed-decision sample loop in one call. With two states (complexity 4 and 5)
its warped noise-shaping filter uses integer instructions: each row needs the
one before, and the chain takes 4 cycles a row instead of 8.

Same machine type, tracks and libopus builds, a new VM, median of five runs of
100 s of audio; median spread 0.2%, largest 3.4%. "Before" is the branch
without the kernel.

| Task (times real time) | v1.9.1 | before | with the kernel | libopus plain C | libopus NEON | gain | against NEON |
|---|---:|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 91x | 198x | 214x | 137x | 162x | 1.08 | 1.32 |
| encode 64 kb/s | 103x | 238x | 237x | 144x | 157x | 1.00 | 1.51 |
| encode 128 kb/s | 83x | 178x | 177x | 118x | 128x | 1.00 | 1.39 |
| encode SILK-only, complexity 5 | 142x | 230x | 279x | 261x | 289x | 1.21 | 0.97 |
| encode SILK-only, complexity 10 | 89x | 164x | 192x | 139x | 175x | 1.17 | 1.10 |

In the synthetic benchmarks (five interleaved rounds) SILK encoding takes 29 to
35% less time than before and hybrid encoding 17 to 28% less; against v1.9.1
the geometric mean of all 22 rows is -50.5%. All packets of the ten cells
(5,000 each) equal those of v1.9.1.

The kernel takes about 185, 300 and 341 cycles per sample with 2, 3 and 4
states (`BenchmarkNSQDelDec`, 3.0 GHz). Tried for two states without gain: the
choice of the state to replace without branches, all of the quantizer in
integer instructions (195 cycles; the instruction count is the limit, as
cutting the dependencies between samples changed nothing), an unrolled filter
loop, and independent work moved before the filter.

## ARM64: SILK Analysis and Decoder Kernels (2026-12-27)

After the section above, the rest of the SILK encoder's analysis and the SILK
decoder got NEON kernels. Same machine type, tracks and libopus builds, a new
VM. "Encoder" and "decoder" are two branches measured separately against the
code of the section above ("before"); this tree contains both, and the sum was
not measured.

Encoder, SILK-only, seven rounds, median spread 0.2%, largest 0.4%. "Before"
is 278x (complexity 5) and 192x (complexity 10) real time, libopus with NEON
288x and 174x, both from a five-round run on the same VM.

| Build | complexity 5 | complexity 10 |
|---|---:|---:|
| all encoder kernels, against before | +4.1% | +2.9% |
| time lost without `VQWMatScores` | 1.0% | 0.9% |
| without `Burg` | 0.8% | 0.8% |
| without `ScaleQ16` and `ScaleInt16Q16` | 0.5% | 0.6% |
| without `NLSFVQErrors` | 0.4% | 0.5% |
| without `ResamplerAR2` | 0.4% | 0.2% |
| without `LPCInversePredGainQ12` | 0.3% | 0.2% |
| without `InnerProductF32` and `EnergyF32` | 0.1% | 0.2% |
| without `BiquadMono` | 0.0% | 0.2% |

That puts complexity 5 level with libopus NEON (about 1.00) and complexity 10
at about 1.13. In the synthetic benchmarks SILK and hybrid encoding take 0.7
to 2.2% less time (six rounds, each p = 0.002).

Decoder: SILK-only decoding of the tracks is 1.2 to 1.5% faster (five rounds)
and 1.4 times the speed of libopus NEON; synthetic SILK decoding takes 1.6 to
2.8% less time, hybrid decoding 0.8 to 0.9% (four rounds). CELT is unchanged.

All packets of the cells equal those of v1.9.1. Tried without gain and left
out: a separate `NSQDelDec` kernel for two states, which changed the tracks by
0.2% and made the synthetic SILK rows of complexity 5 about 2.4% slower.

## ARM64: SILK Encoder at Complexity 5 and 10 (2026-12-27)

A further pass over the ARM64 SILK encoder, measured against `2d37852`, which
has everything of the section above. This one ran on GitHub's
`ubuntu-24.04-arm` runners (Neoverse N2), not on the Neoverse V2 of the
sections above, so the times do not compare with those; the V2 was not
measured. Mono downmixes of official vectors 02 and 03, VOIP, unconstrained
VBR, 20 ms frames, minimum of five interleaved runs. All packets are SILK-only,
and packets and final ranges equal those of `2d37852`. libopus 1.6.1 is
`opus_demo -e` from its `configure` with NEON, timed as a whole process.

Microseconds per frame, mean of the two vectors:

| Encode | before | after | gain | libopus NEON | before / NEON | after / NEON |
|---|---:|---:|---:|---:|---:|---:|
| complexity 5, 8 kb/s | 51.6 | 46.5 | +10.8% | 53.0 | 1.03 | 1.14 |
| complexity 5, 12 kb/s | 83.7 | 75.4 | +11.0% | 93.1 | 1.11 | 1.24 |
| complexity 10, 8 kb/s | 79.1 | 69.4 | +13.9% | 89.2 | 1.13 | 1.29 |
| complexity 10, 12 kb/s | 127.3 | 112.0 | +13.6% | 152.0 | 1.19 | 1.36 |

("NEON" ratios are speeds, above 1 where this codec is faster.) The runners
differ: on another one, where the code before took 88.6 µs at complexity 5 and
12 kb/s, complexity 5 gained 13.6 to 14.2% and complexity 10 14.0 to 14.1%.
That build still had an `NLSFSearch` variant that was then dropped, as it
changed the encoder by no more than 0.7% either way.

Kernels on that runner, nanoseconds per call:

| Benchmark | before | after |
|---|---:|---:|
| `NSQDelDec`, 2 states | 5547 | 4518 |
| `NSQDelDec`, 3 states | 8161 | 7126 |
| `NSQDelDec`, 4 states | 9066 | 7866 |
| `WarpedAutocorr4`, order 16 | 8599 | 7588 |
| `WarpedAutocorr4`, order 24 | 12825 | 11253 |
| `LagProducts64` | 446 | 259 |
| `BurgModifiedF32` | 4130 | 3307 |
| `A2NLSF` | 5668 | 4775 |

## Three Cloud Machines, AMD and ARM64 (2026-12-28)

The section above, repeated on machines that others can rent: AMD EPYC Genoa
(Zen 4, `c3d-standard-4`), Arm Neoverse V2 (`c4a-standard-4`) and Arm Neoverse
N1 (`t2a-standard-4`). Same tracks and method as the ARM64 sections: 100 s of
audio, median of five rounds, one process at a time, Go 1.27.5. libopus 1.6.1
is its `configure` default with gcc 13.3 `-O2`: SIMD with run-time detection
and float approximations. (The libopus builds of the i7-11700 sections had no
float approximations.) "Now" is `5586344`, the code of the section above, and
"before" is `2d37852`. Numbers are times real time.

AMD EPYC Genoa (Zen 4):

| Task | v1.9.1 | v1.10.0 | before | now | libopus plain C | libopus SIMD | now / before | now / SIMD |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 79x | 263x | 264x | 270x | 111x | 148x | 1.02 | 1.82 |
| encode 64 kb/s | 83x | 252x | 251x | 254x | 122x | 155x | 1.01 | 1.63 |
| encode 128 kb/s | 67x | 185x | 184x | 186x | 99x | 128x | 1.01 | 1.46 |
| encode SILK-only, complexity 5 | 143x | 329x | 339x | 354x | 203x | 219x | 1.04 | 1.61 |
| encode SILK-only, complexity 10 | 84x | 262x | 268x | 279x | 108x | 150x | 1.04 | 1.85 |
| decode 64 kb/s | 409x | 814x | 821x | 815x | 531x | 554x | 0.99 | 1.47 |
| decode SILK-only, complexity 5 | 1184x | 2419x | 2455x | 2418x | 1169x | 1171x | 0.98 | 2.07 |
| decode SILK-only, complexity 10 | 1188x | 2459x | 2533x | 2451x | 1180x | 1179x | 0.97 | 2.08 |

Median spread 0.7%, largest 5.8%.

Arm Neoverse V2:

| Task | v1.9.1 | v1.10.0 | before | now | libopus plain C | libopus SIMD | now / before | now / SIMD |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 91x | 197x | 215x | 233x | 137x | 162x | 1.08 | 1.44 |
| encode 64 kb/s | 103x | 237x | 236x | 236x | 144x | 157x | 1.00 | 1.51 |
| encode 128 kb/s | 83x | 177x | 177x | 177x | 118x | 127x | 1.00 | 1.39 |
| encode SILK-only, complexity 5 | 142x | 229x | 289x | 336x | 260x | 288x | 1.16 | 1.17 |
| encode SILK-only, complexity 10 | 88x | 164x | 197x | 237x | 139x | 174x | 1.20 | 1.36 |
| decode 64 kb/s | 467x | 786x | 784x | 799x | 663x | 682x | 1.02 | 1.17 |
| decode SILK-only, complexity 5 | 1557x | 2486x | 2517x | 2601x | 1803x | 1828x | 1.03 | 1.42 |
| decode SILK-only, complexity 10 | 1564x | 2521x | 2557x | 2630x | 1819x | 1840x | 1.03 | 1.43 |

Median spread 0.4%, largest 2.6%.

Arm Neoverse N1:

| Task | v1.9.1 | v1.10.0 | before | now | libopus plain C | libopus SIMD | now / before | now / SIMD |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 57x | 118x | 129x | 133x | 98x | 111x | 1.03 | 1.20 |
| encode 64 kb/s | 67x | 145x | 144x | 145x | 110x | 118x | 1.01 | 1.22 |
| encode 128 kb/s | 54x | 111x | 110x | 111x | 90x | 96x | 1.00 | 1.15 |
| encode SILK-only, complexity 5 | 88x | 150x | 187x | 217x | 173x | 188x | 1.16 | 1.16 |
| encode SILK-only, complexity 10 | 57x | 110x | 134x | 146x | 95x | 113x | 1.09 | 1.29 |
| decode 64 kb/s | 280x | 498x | 502x | 500x | 425x | 430x | 0.99 | 1.16 |
| decode SILK-only, complexity 5 | 819x | 1506x | 1532x | 1522x | 1007x | 1042x | 0.99 | 1.46 |
| decode SILK-only, complexity 10 | 824x | 1527x | 1538x | 1541x | 1011x | 1049x | 1.00 | 1.47 |

Median spread 1.0%, largest 2.8%.

On all three machines the packets of the ten cells (5,000 each) equal those of
v1.9.1. The decoder did not change between "before" and "now"; the differences
of up to 3% in the decode rows are probably due to code placement.

## v1.11.0 Release Charts (2026-12-28)

Measured on the three machines of the section above (rented VMs, Ubuntu 24.04,
Go 1.27.5), one process at a time, versions interleaved, median of five rounds
of 300 ms per benchmark. Spread between rounds: median up to 2.8% on Zen 4 and
0.9% on the ARM64 machines; largest 10.4% (v1.9.1 encoding on Zen 4), 4.4%
without v1.9.1. v1.11.0 is the release candidate `a760882`.

![Real audio against libopus](images/perf-v1.11.0-libopus.png)

The numbers of this chart are in the tables of the section above.

![RFC 8251 vector decode time](images/perf-v1.11.0-vectors.png)

RFC 8251 vectors, int16 `Decode` into a new decoder per run, all twelve
together, against pion/opus v0.2.0 in the same benchmark:

| Machine | v1.9.1 | v1.10.0 | v1.11.0 | pion/opus | pion / v1.11.0 |
|---|---:|---:|---:|---:|---:|
| Neoverse V2 | 646 ms | 356 ms | 354 ms | 721 ms | 2.04 |
| Neoverse N1 | 1112 ms | 567 ms | 559 ms | 1260 ms | 2.26 |
| Zen 4 | 764 ms | 343 ms | 343 ms | 1005 ms | 2.93 |

pion/opus allocates less: 3.7 MiB for the twelve vectors against 6.9 MiB here,
most of it when the decoder is created.

![Encode time per frame](images/perf-v1.11.0-encode.png)

`BenchmarkPerfDefault` and `BenchmarkPerfDefaultComplexity10` (default profile,
µs per 20 ms frame, v1.9.1 / v1.10.0 / v1.11.0; the percentage is v1.11.0
against v1.10.0):

| Encode | Neoverse V2 | | Neoverse N1 | | Zen 4 | |
|---|---:|---:|---:|---:|---:|---:|
| celt/mono/96k | 81 / 44 / 44 | 0% | 134 / 73 / 73 | 0% | 94 / 40 / 41 | +2% |
| celt/stereo/128k | 129 / 63 / 63 | 0% | 215 / 104 / 103 | -1% | 156 / 54 / 55 | +1% |
| silk/mono/12k | 383 / 279 / 153 | -45% | 587 / 425 / 235 | -45% | 355 / 149 / 143 | -4% |
| silk/stereo/12k | 404 / 287 / 163 | -43% | 629 / 446 / 253 | -43% | 373 / 156 / 151 | -3% |
| hybrid/mono/24k | 218 / 121 / 84 | -31% | 356 / 192 / 134 | -30% | 225 / 83 / 78 | -6% |
| hybrid/stereo/36k | 585 / 371 / 234 | -37% | 955 / 599 / 378 | -37% | 585 / 235 / 225 | -4% |
| silk/mono/12k, complexity 10 | 581 / 387 / 218 | -44% | 865 / 558 / 365 | -34% | 549 / 165 / 160 | -3% |
| silk/stereo/12k, complexity 10 | 663 / 442 / 249 | -44% | 1006 / 640 / 424 | -34% | 614 / 187 / 183 | -2% |
| hybrid/mono/24k, complexity 10 | 323 / 168 / 114 | -32% | 515 / 259 / 193 | -25% | 340 / 102 / 95 | -7% |
| hybrid/stereo/36k, complexity 10 | 879 / 541 / 330 | -39% | 1377 / 818 / 569 | -30% | 873 / 275 / 265 | -4% |

Decoding with FEC (`BenchmarkPerfDefaultDecodeFEC`) takes 2 to 9% less time on
the ARM64 machines and the same on Zen 4. Allocations per frame are those of
v1.10.0.

## CELT Encoder Pass (2026-12-31)

Eight commits on top of `e15a662` (v1.11.0) remove work from the CELT
encoder: recording traces that nobody asked for, copies of the packet and the
range coder, folding state that only a reconstruction needs, exact float sums
where a bounded estimate already decides, and hard-to-predict branches.
Packets and final ranges do not change.

48 kHz float input, two music clips, `ApplicationRestrictedLowDelay`, VBR at
64 kbit/s per channel, i7-11700, one thread. Both versions are in one binary
and take turns on 40 ms pieces; each piece counts with the median of 21
rounds. The values are thread cycles at 2.496 GHz, in microseconds per frame.
In a run of the old version against itself the geometric mean was off by
0.09%. Other programs were running, so compare within a row's cell only.

| complexity | channels | 2.5 ms | 5 ms | 10 ms | 20 ms |
|---:|---:|---:|---:|---:|---:|
| 0 | 1 | 9.24 → 8.02 (-13.2%) | 10.88 → 9.35 (-14.0%) | 14.92 → 13.27 (-11.1%) | 24.50 → 22.41 (-8.6%) |
| 0 | 2 | 14.03 → 12.22 (-12.9%) | 17.97 → 16.04 (-10.7%) | 25.44 → 23.05 (-9.4%) | 42.98 → 39.66 (-7.7%) |
| 5 | 1 | 18.99 → 16.17 (-14.9%) | 31.64 → 28.10 (-11.2%) | 37.18 → 33.20 (-10.7%) | 56.72 → 52.30 (-7.8%) |
| 5 | 2 | 29.77 → 25.89 (-13.0%) | 32.14 → 28.93 (-10.0%) | 41.80 → 38.18 (-8.7%) | 69.12 → 64.68 (-6.4%) |
| 10 | 1 | 16.44 → 14.03 (-14.7%) | 26.68 → 23.81 (-10.7%) | 41.01 → 37.38 (-8.8%) | 53.11 → 49.72 (-6.4%) |
| 10 | 2 | 35.49 → 32.20 (-9.3%) | 51.07 → 48.22 (-5.6%) | 58.61 → 54.61 (-6.8%) | 118.79 → 113.25 (-4.7%) |

The geometric mean is -9.9%; at 24 and 128 kbit/s per channel (9 rounds) it is
-9.7% and -8.9%. ARM64 speed was not measured; the NEON kernels
only ran in the emulator.

Tried and dropped, because the encoder did not get faster:

- a `pvqPlace` that finds the two largest scores in one pass (AVX2, NEON);
- a vectorized first pass of `PVQSearch.Search` (0.4-0.6% slower);
- estimated energies in `remove_doubling` (0.3% slower);
- rotating the two halves of a split band side by side (0.5% slower);
- skipping the tf estimates in narrow bands, branch-free maxima in the
  dynalloc analysis, and no `math.Floor` in the fine energy (within noise).

## Decoder Construction and Loss Recovery (2026-12-31)

`NewDecoder` creates the SILK decoders on first use, as it already did for the
CELT ones. `DecodeFEC` works on a copy of the decoder, so that a failure leaves
the state alone; it now keeps that copy for the next call instead of building
one each time. The int16 and 24-bit PLC and FEC methods, and the SILK
concealment below them, reuse their buffers. A decoder that has used FEC
therefore holds a second set of codec states.

i7-11700, Windows, medians of 7 alternating runs on a shared machine
(`NewDecoder` from 2,000 calls):

| Benchmark | v1.11.0 | Now | Bytes per call | Allocations |
|---|---:|---:|---:|---:|
| `NewDecoder(48000, 2)` | 13 to 16 µs | about 0.5 µs or less | 47,456 → 704 | 43 → 1 |
| `BenchmarkPerfDecodeFECAPI` (one packet and one FEC call) | 61.0 µs | 16.8 µs | 83,392 → 1,211 | 91 → 0 |
| `BenchmarkPerfDecodePLC` (one packet and one lost frame) | 67.0 µs | 62.9 µs | 12,336 → 47 | 4 → 0 |

Decoding without loss did not change measurably (official vectors: −0.1% to
−1.4% in three runs). The time of a SILK decoder's creation moves to the first
SILK or hybrid packet.

PCM, final ranges, pitch and errors matched v1.11.0 over 800,000 random decoder
calls (rate, mode and channel switches, damaged packets, PLC, FEC, `Reset`), and
the libopus decoder audit passed all 3,239 cases.

## Multistream, Surround and Projection Layers (2026-12-31)

i7-11700, Go 1.27.5, `BenchmarkPerfMultichannel`, v1.11.0 against the change,
alternating binaries, medians. 20 ms packets, µs per packet; the surround
decode rows are from a separate 25-round run, the others from 9 rounds.

| Path | Layout | Before | After | Allocations |
|---|---|---:|---:|---|
| decode int16 | 5.1 | 47.2 | 43.0 | 8 to 0 |
| decode int16 | 7.1 | 60.1 | 53.6 | 10 to 0 |
| decode int16 | ambisonics, 16 channels | 198 | 148 | 32 to 0 |
| decode int16 | projection, 4 channels | 87.2 | 56.5 | 4 to 0 |
| decode int16 | projection, 16 channels | 689 | 289 | 16 to 0 |
| decode int16 | projection, 38 channels | 3013 | 943 | 38 to 0 |
| encode int16 | projection, 4 channels | 211 | 179 | 26 to 17 |
| encode int16 | projection, 16 channels | 1127 | 764 | 102 to 63 |
| encode int16 | projection, 38 channels | 3590 | 1776 | 202 to 119 |
| FEC call | 5.1 | 647 | 193 | 507 to 20 |
| FEC call | projection, 38 channels | 6920 | 2551 | 2473 to 95 |

- The projection matrices run on planar 256-sample blocks through the existing
  vector kernels, in the column order of libopus.
- Decoders split the packet once, into reused buffers, and write each stream
  straight to the output format. Float output allocates only the result.
- FEC copies the state of only the streams that read SILK recovery data. The
  benchmark's streams are CELT, so its FEC calls only conceal.
- Surround encoding is not measurably faster (1-4%, within the noise); its
  allocations fall from 44 to 26 per 5.1 packet.
- Replacing the division by 32768 with a multiplication changed nothing and
  was dropped.

## ARM64: The 2026-12-31 Passes (2027-01-01)

The three sections above on rented ARM64 machines: `1a16e65` ("now") against
v1.11.0 (`e15a662`). Tracks, libopus builds and method are those of "Three
Cloud Machines", with eight rounds. Numbers are times real time.

Arm Neoverse V2 (`c4a-standard-4`), median spread 0.7%, largest 2.8%:

| Task | v1.11.0 | now | libopus plain C | libopus SIMD | now / v1.11.0 | now / SIMD |
|---|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 234x | 248x | 137x | 162x | 1.06 | 1.53 |
| encode 64 kb/s | 237x | 244x | 144x | 157x | 1.03 | 1.55 |
| encode 128 kb/s | 177x | 181x | 118x | 127x | 1.02 | 1.42 |
| encode SILK-only, complexity 5 | 337x | 364x | 260x | 288x | 1.08 | 1.26 |
| encode SILK-only, complexity 10 | 237x | 252x | 139x | 174x | 1.06 | 1.44 |
| decode 64 kb/s | 783x | 783x | 662x | 680x | 1.00 | 1.15 |
| decode SILK-only, complexity 5 | 2523x | 2522x | 1801x | 1821x | 1.00 | 1.39 |
| decode SILK-only, complexity 10 | 2560x | 2560x | 1822x | 1840x | 1.00 | 1.39 |

Arm Neoverse N1 (`t2a-standard-4`), median spread 1.0%, largest 2.5%:

| Task | v1.11.0 | now | libopus plain C | libopus SIMD | now / v1.11.0 | now / SIMD |
|---|---:|---:|---:|---:|---:|---:|
| encode 16 kb/s | 133x | 144x | 98x | 111x | 1.08 | 1.30 |
| encode 64 kb/s | 144x | 150x | 110x | 119x | 1.04 | 1.27 |
| encode 128 kb/s | 111x | 114x | 90x | 96x | 1.03 | 1.19 |
| encode SILK-only, complexity 5 | 216x | 234x | 173x | 187x | 1.08 | 1.25 |
| encode SILK-only, complexity 10 | 146x | 155x | 95x | 113x | 1.06 | 1.38 |
| decode 64 kb/s | 496x | 496x | 422x | 427x | 1.00 | 1.16 |
| decode SILK-only, complexity 5 | 1527x | 1523x | 1003x | 1039x | 1.00 | 1.47 |
| decode SILK-only, complexity 10 | 1538x | 1538x | 1011x | 1043x | 1.00 | 1.48 |

Go benchmarks, medians of six alternating rounds:

| Benchmark | Neoverse V2, µs | change | Neoverse N1, µs | change |
|---|---:|---:|---:|---:|
| `NewDecoder(48000, 2)` | 8.8 → 0.1 | −98.5% | 14.3 → 0.2 | −98.8% |
| one packet and one FEC call | 35.7 → 16.9 | −52.5% | 64.3 → 30.8 | −52.1% |
| one packet and one lost frame | 66.7 → 62.9 | −5.7% | 107.0 → 97.9 | −8.5% |
| 5.1 encode | 152.9 → 147.6 | −3.5% | 258.0 → 242.0 | −6.2% |
| 5.1 decode | 43.0 → 40.1 | −6.7% | 78.4 → 68.4 | −12.7% |
| first-order projection encode | 146.3 → 128.5 | −12.2% | 267.6 → 220.9 | −17.5% |
| first-order projection decode | 70.7 → 53.6 | −24.1% | 134.0 → 89.9 | −32.9% |

- All 50,000 packets of the ten cells equal those of v1.11.0 and of plain-C
  libopus without fused multiply-adds, on both machines.
- 12,000 random encoder runs gave the same hashes as on amd64. Of 8,000 random
  decoder runs (loss, FEC, damaged packets, gain), 46 differed from amd64, the
  same ones on both machines. v1.11.0 differs too in the four of them that were
  traced. There were two causes, and with both removed all 46 agree in the
  ARM64 emulator:
  - The test's own input signal was computed with fused multiply-adds, so a
    few projection encoders got different input.
  - `Decode24` does not clamp. A sample beyond the int32 range (more than 256
    times full scale, from damaged packets) becomes the CPU's own overflow
    value: the minimum on amd64, and the nearest limit on ARM64. libopus does
    the same through `float2int`.
