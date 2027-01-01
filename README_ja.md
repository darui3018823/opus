# Pure Go Opus コーデック

[![Go Reference](https://pkg.go.dev/badge/github.com/darui3018823/opus.svg)](https://pkg.go.dev/github.com/darui3018823/opus)
[![Test](https://github.com/darui3018823/opus/actions/workflows/test.yml/badge.svg)](https://github.com/darui3018823/opus/actions/workflows/test.yml)
[![Race](https://github.com/darui3018823/opus/actions/workflows/race.yml/badge.svg)](https://github.com/darui3018823/opus/actions/workflows/race.yml)
[![Fuzz](https://github.com/darui3018823/opus/actions/workflows/fuzz.yml/badge.svg)](https://github.com/darui3018823/opus/actions/workflows/fuzz.yml)
[![License](https://img.shields.io/badge/license-BSD--2--Clause-blue.svg)](LICENSE)
[![DOI](https://zenodo.org/badge/github/1126666151.svg)](https://doi.org/10.5281/zenodo.24783049)

日本語 | [English](README.md)

`github.com/darui3018823/opus` は、runtime CGO 依存のない、状態を持つ Pure Go
Opus コーデックライブラリです。single-stream、multistream、surround、
projection/Ambisonics、packet 変換、Ogg Opus API を提供します。

デコーダーの PCM は公式 RFC 8251 ベクター 12 本すべてで libopus 1.6.1 の
plain-C float デコーダーとサンプル単位で一致します (packet loss concealment
を含む)。エンコーダーは標準準拠の CELT、SILK-only、hybrid packet を生成し、
v1.5.0 からは自動判断が libopus 1.6.1 に従います (`ModePolicyLibopus`、既定)。
検証済みの構成 (自動 mode、mode 遷移、8〜48 kHz 入力、CBR/VBR、in-band FEC、
DTX) では 2.5〜120 ms の packet が libopus の plain-C float build と byte 単位で
一致します。以前の判断は `SetModePolicy(ModePolicyLegacy)` で使えます。libopus
parity 監査で見つかった差分は v1.11.0 までに修正済みで、意図的に libopus と異なる
API の動作は実装スナップショットに記載しています。実装状況の正本は
[docs/CURRENT_IMPLEMENTATION.md](docs/CURRENT_IMPLEMENTATION.md) です。

互換性の対象は標準 Opus と core libopus の挙動です。DRED、QEXT、OSCE/DNN 処理、
Opus Custom、libopus の C ABI は対象外で、`ModePolicyLibopus` の検証済み構成を
超える bit-exact なエンコーダー出力も対象外です。詳細は
[docs/LIBOPUS_SCOPE.md](docs/LIBOPUS_SCOPE.md) を参照してください。

## インストール

```bash
go get github.com/darui3018823/opus
```

現在の [`go.mod`](go.mod) は最低バージョンとして Go 1.24.11 を指定しています。
`toolchain go1.27.4` の行はこのリポジトリのビルドとテスト (CI を含む) で使う
Go を選ぶだけで、依存モジュールとして使われるときは無視されます。

## 最小の encode/decode 例

```go
package main

import (
	"fmt"
	"log"

	"github.com/darui3018823/opus"
)

func main() {
	const channels = 2
	encoder, err := opus.NewEncoder(
		opus.SampleRate48kHz,
		channels,
		opus.ApplicationAudio,
	)
	if err != nil {
		log.Fatal(err)
	}

	// frameSize は 1 channel 当たりの sample 数。PCM は interleaved。
	pcm := make([]int16, opus.FrameSize20ms*channels)
	packet, err := encoder.Encode(pcm, opus.FrameSize20ms)
	if err != nil {
		log.Fatal(err)
	}

	decoder, err := opus.NewDecoder(opus.SampleRate48kHz, channels)
	if err != nil {
		log.Fatal(err)
	}
	decoded := make([]int16, opus.MaxFrameSize*channels)
	samplesPerChannel, err := decoder.Decode(packet, decoded)
	if err != nil {
		log.Fatal(err)
	}
	decoded = decoded[:samplesPerChannel*channels]
	fmt.Println(samplesPerChannel, len(decoded)) // 960 1920
}
```

実行可能な例は [root package documentation](https://pkg.go.dev/github.com/darui3018823/opus)
と [Ogg Opus package documentation](https://pkg.go.dev/github.com/darui3018823/opus/oggopus)
に含まれます。

## 対応表

| 領域 | 対応状況 |
|---|---|
| サンプルレート | 8、12、16、24、48 kHz |
| single-stream channel | mono / stereo |
| PCM API | interleaved int16、signed 24-bit-in-int32、float32、float64 |
| encoder packet duration | 2.5/5 ms (CELT)、10 ms (全 mode。`ModePolicyLegacy` では CELT のみ)、20 ms の整数倍で 120 ms まで |
| decoder packet duration | 有効な Opus packet を 120 ms まで |
| coding mode | CELT、SILK-only、hybrid の encode/decode。自動選択は libopus に従う |
| loss 対応 | duration を明示する CELT/SILK/hybrid PLC と SILK LBRR in-band FEC。int16、signed 24-bit-in-int32、float32、float64 に対応 |
| multistream/surround | RFC self-delimited framing、family 0/1（7.1 まで）/2/255、同じ PCM variant の PLC/FEC |
| projection/Ambisonics | RFC 8486 family 2/3、family 3 の 1st〜5th order 定義済み matrix |
| packet 操作 | 検証付き検査、repacketize、padding、soft clip、LBRR 検出、extension |
| Ogg Opus | CRC/lacing、header/tag (mapping family 0〜3 と 255)、timing trim、chain 読取り、link 単位 seek、検証付き single-link 書込み |
| runtime 依存 | Pure Go。CGO/libopus は `opusref` の任意テストのみ |

`MaxFrameSize` は 48 kHz で 1 channel 当たり 5760 sample（120 ms）です。
`MaxFrameBytes` は圧縮済み frame の 1275-byte 上限です。`MaxPacketSize` は
padding なし single-stream packet の保守的な上限であり、明示的な padding では
超える場合があります。

## loss recovery

`DecodePLC`、`DecodePLC24`、`DecodePLCFloat32`、`DecodePLCFloat` は、明示した
欠損 duration を補間します。duration には 2.5 ms の正の整数倍を指定できます
(multistream と projection の decoder は libopus と同じく 1 回の呼び出しで最大
120 ms まで)。最初の packet を正常に decode する前と `Reset` 後は、PLC は zero
concealment を返します。

in-band FEC では、int16 用の `DecodeFECWithDuration`、または duration を明示する
`DecodeFEC24`、`DecodeFECFloat32`、`DecodeFECFloat` を推奨します。carrier の先頭
Opus frame から LBRR を復元し、復元できない prefix または FEC がない場合は PLC を
使います。従来の `DecodeFEC` は互換 wrapper として残り、carrier から欠損 duration
を推定し、CELT-only に対する従来の error 動作も維持します。`MultistreamDecoder` は
同じ PCM variant と duration 契約を提供し、`SurroundDecoder` はそれらを継承します。
FEC が error を返した場合、途中までの decoder state は commit されません。

## 状態とメモリの正しい扱い

encoder、decoder、multistream、surround、projection、repacketizer、Ogg
reader/writer は状態を保持し、同一 instance の並行利用はできません。論理 stream
ごとに instance を用意し、packet 順序を維持し、getter、control、child stream
access、seek、`Reset` を含む全操作を直列化してください。別 instance は並行利用
できます。初回利用後に instance を値コピーしないでください。

codec method は呼出しごとの PCM、packet、destination slice を method が戻るまで
だけ借用します。constructor は mapping と matrix を copy します。返された packet、
PCM、mapping、matrix slice は呼出し側が所有する copy です。Ogg reader/writer は
instance の lifetime 中 `io.Reader` / `io.Writer` を借用しますが、close はしません。

codec type が `Reset` を公開している場合、codec 履歴と直近 packet の観測値を
消去し、bitrate、application、output gain、phase-inversion などの設定は保持します。
同じ設定の新しい stream に再利用するか、必要な control を明示的に再設定してください。

## 準拠性と参照テスト

CI は未改変の RFC 8251 vector archive を取得し、公式 decoder vector 12 本を
すべて実行します。vector data は commit されないため、ローカルの
`testdata/opus_newvectors/` がなければ該当テストは skip します。

```bash
go test -count=1 ./...
go test -count=1 -run TestOfficialVectors .
```

任意の `opusref` テストには C toolchain と libopus が必要です。decoder output、
相互運用、final range、FEC/PLC、multistream、projection、選択した encoder quality
を libopus 1.6.1 と比較します。これは参照テストであり runtime 依存ではありません。

```bash
go test -count=1 -tags opusref ./...
```

現在の CELT constrained-VBR / TF allocation 修正は、opt-in の 140-cell corpus
scoreboard で回帰を監視しています。測定した 1 秒間の byte total を変えず、対象の
music/mixed worst case が改善しました。surround の channel-role masking は、各
elementary packet の長さを変えずに、決定的な 5.1 / 7.1 fixture の weighted SNR を
改善しました。SILK の scratch 再利用は packet/final-range digest で挙動を固定し、
記録済み Windows amd64 benchmark では allocation を削減しました。v1.7.0 は v1.6.0
に比べて encode / decode 時間をおよそ半分にし、確保バイト数を約 97% 減らしました。
デコード PCM、final range、エンコード byte 列は変わりません。v1.7.1 は実音声で
見つかった plain-C libopus とのエンコーダ差分 4 件を修正したため、該当フレームの
エンコード byte 列が変わります。デコードは変わりません。v1.8.0 は 5690 cell の
実音声比較で見つかった plain-C libopus 1.6.1 とのエンコーダ・デコーダ差分を
すべて解消しました。v1.8.1 は出力を変えずにデコーダ生成と FEC のメモリを 95% 以上
削減し、フレームごとのデコード確保をなくしました。あわせて、ストリーム途中で
制御設定を変えたときだけ現れる plain-C libopus とのエンコーダ差分 5 件を修正しました。v1.9.0 は
最も重いループに bit-exact な SSE/AVX (amd64) と NEON (arm64) kernel を追加し、記録済み
amd64 benchmark で平均約 13%、デコードは最大 22% 速くなりました。packet、final range、
デコード PCM は変わりません。`-tags purego` で pure Go の経路を使えます。v1.9.1 は NaN を含む
float 入力のエンコード結果を plain-C libopus と一致させました。v1.10.0 は記録済み amd64
benchmark で v1.9.1 の約 2.5 倍速く、実音源 4 曲の測定では SIMD 版 libopus 1.6.1 を
上回りました。SILK-only から別レートの hybrid へ移るときの SILK 状態の引き継ぎも
修正しました。v1.11.0 は ARM64 の 2 機種で SILK-only 音声のエンコードが v1.10.0 の
1.3〜1.5 倍速くなり、plain-C libopus との既知の差分をすべて解消し、Ogg Opus の
読み書きとシークの不具合も修正しました。v1.11.1 はパケットの欠落・破損やモード切り替えの
後にデコード結果が libopus とずれる不具合、まれなエンコード結果の差分、Ogg Opus の
シーク後の pre-skip を修正し、ARM64 の 2 機種で実音源のエンコードが v1.11.0 より
2〜8% 速くなりました。これらは回帰用
fixture とローカル測定であり、一般的な品質・性能保証ではありません。条件と数値は
[real-corpus scoreboard](docs/REAL_CORPUS_SCOREBOARD.md) と
[performance baseline](docs/PERF_BASELINE.md) を参照してください。

## 入力安全性と fuzzing

公開 decoder と packet/container parser は、不正入力で panic せず error を返す設計
です。状態を持つ decoder sequence、PLC/FEC の混在、encoder control と極端な PCM
（浮動小数点の edge case を含む）、packet extension、multistream framing、
repacketizer、Ogg Reader/Writer round trip に専用 fuzz target があります。CI は
Linux amd64 / arm64 で全 target を nightly 実行します。

これは境界付き API の保証であり、fuzzing が正しさを証明するという意味では
ありません。呼出し側は packet、stream、CPU、memory の application-level budget
を制限してください。fuzz coverage は音質、timing の可用性、あらゆる DoS pattern
への耐性を保証しません。security issue は public issue ではなく
[SECURITY.md](SECURITY.md) の手順で報告してください。

ローカル実行例:

```bash
go test -run='^$' -fuzz='^FuzzDecoderSequence$' -fuzztime=60s .
go test -run='^$' -fuzz='^FuzzOggOpusReaderWriter$' -fuzztime=60s ./oggopus
```

## 現在の制限

- `ModePolicyLibopus` (既定) は、single-stream の全 duration と multistream /
  surround (mapping family 0、1、255) / projection / Ambisonics (family 2、3) の
  encoder で libopus の自動判断に従います。検証済み構成の packet は libopus 1.6.1 と
  byte 単位で一致します。意図的に異なる API の動作は
  [実装スナップショット](docs/CURRENT_IMPLEMENTATION.md) に記載しています。
  `ModePolicyLegacy` (v1.5.0 より前の既定) は libopus と異なる判断をし、
  約 40 kbit/s 未満では speech を 8 kHz、tonal な music を最低 4 kHz の帯域で
  符号化します。
- byte 一致の基準は SIMD kernel なしでビルドした libopus です。SIMD kernel 付きの
  libopus とは float の加算順序が異なるため CELT の packet は一致しません。
- DRED/QEXT packet extension は opaque に搬送するだけで、codec/DSP は未実装です。
- projection family 3 は libopus 1.6.1 の定義済み matrix を使い、任意の custom
  encoder matrix 生成は提供しません。
- Ogg Opus reader は chained logical stream に対応しますが multiplexed physical
  stream の demux はしません。各 Writer は 1 logical stream を出力します。
- libopus のすべての single-stream / multistream CTL に公開 equivalent があるわけ
  ではありません。

## 開発

```bash
go generate ./...
git diff --exit-code
go fmt ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go test -run='^$' -bench '^BenchmarkPerf/' -benchmem .
```

通常 CI は Linux、macOS、Windows の amd64 / arm64 で native test を実行します。
Windows arm64 runner は現在 GitHub の public-preview image です。生成物 drift と
vet は独立した Ubuntu job、公式 vector は Linux amd64/arm64 と macOS arm64、
`opusref` workflow は libopus を利用する Ubuntu (amd64/arm64) で実行します。正確な現行 matrix は workflow file を参照してください。

## ドキュメント

- [Go API reference](https://pkg.go.dev/github.com/darui3018823/opus)
- [Ogg Opus API reference](https://pkg.go.dev/github.com/darui3018823/opus/oggopus)
- [実装状況の正本](docs/CURRENT_IMPLEMENTATION.md)
- [CTL / helper 対応表](docs/CTL_PARITY.md)
- [performance baseline と benchmark 方法](docs/PERF_BASELINE.md)
- [historical architecture / design background](docs/ARCHITECTURE.md)
- [mode/rate policy 差分](docs/MODE_RATE_POLICY_DIFF.md)
- [real-corpus scoreboard](docs/REAL_CORPUS_SCOREBOARD.md)
- [developer guide](docs/DEVELOPER.md)
- [release checklist](docs/RELEASE_CHECKLIST.md)
- [v2 API 変更候補](docs/V2_API_CANDIDATES.md)
- [security policy](SECURITY.md)
- [contribution guide](CONTRIBUTING.md)

## ライセンス

BSD 2-Clause License。詳細は [LICENSE](LICENSE) を参照してください。
