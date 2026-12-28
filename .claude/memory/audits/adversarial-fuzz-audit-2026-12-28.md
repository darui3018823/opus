# Opus ライブラリ 敵対的テスト・Fuzz レポート

Date: 2026-12-28
Author: DeepSeek V4.1 Flash 1214 (High)
対象: `2d37852` 時点の `dev`

> **追記 (2026-12-28、Claude Opus 5.6):** 3 章と 4 章の所見は再現を確認し、同じブランチで修正した (`huge_arguments_test.go`)。
> 3 章は panic だけでなく、`streams` が約 21 億 (`math.MaxInt32`) だと約 48 GB を確保しようとして、
> `recover` できない out of memory でプロセスごと終了する。以下の本文は、パス表記を除いて実施時のまま。

既存テストを壊さず、リポジトリのコードは一切変更せずに、境界値・異常引数・不正バイト列・状態遷移・並行利用・コンテナ破損・libopus 差分・Fuzz を実施した。

## 結論

- **確認された不具合は 1 件**（公開 API の不正引数で panic）
- それ以外の敵対的テスト、既存テスト、race テスト、opusref 全テスト、全 Fuzz ターゲットは PASS
- リポジトリの追跡ファイルに変更なし（`git status --short` は空）
- テストコードはリポジトリ外の一時モジュールに配置
  - `%TEMP%\opencode\opus_adv`

---

## 1. ベースライン

| 実行内容 | 結果 |
|---|---|
| `go vet ./...` | PASS |
| `go test -count=1 ./...` | PASS（全パッケージ） |
| `go test -race -count=1 ./...` | PASS（データレースなし） |
| `go test -tags opusref -count=1 -run 'TestCGORef' .` | PASS |
| `go test -tags opusref -count=1 ./...` | PASS（ルート 500.1s、全サブパッケージ PASS） |

---

## 2. 外部モジュールによる敵対的テスト（29 テスト）

`opus_adv` モジュールから公開 API を攻撃的に検証した。

対象:
- コンストラクタ全組み合わせ（不正な rate/channels/application/profile/レイアウト）
- Encoder の全 Setter（範囲外値、原子的更新、クランプ、トランザクション性）
- 不正 PCM 長・不正 frameSize・出力バッファ不足時の状態保持
- 全 TOC バイト列と不正フレーミングに対する PacketParse / InspectPacket / PacketExtensions / Repacketizer
- ランダムバイト列・構造化ランダム Encode/Decode
- コーデック全マトリクス（8/12/16/24/48 kHz、mono/stereo、2.5〜120 ms、全 application、policy、bitrate）
- Decoder のバッファ境界・エラー時非破壊性・FEC/PLC/Reset 決定性・返却スライスの所有権
- Multistream / Surround / Projection / Ambisonics / MappingMatrix
- Ogg ページ破損・ヘッダ/タグ境界・ストリーム切断・チェーン・シーク境界
- 並行利用（`-race` でも PASS）

結果: **28 PASS / 1 FAIL**（FAIL は下記の確認不具合のみ）

開発中にテスト側の誤前提も判明したため修正している。いずれもライブラリ不具合ではない。
- Ambisonics のチャンネル数 3・100 は libopus の `validate_ambisonics` 上、正当
- family 3 は 4/6/9/11/16/18/25/27/36/38 が正当
- family 0 では `StreamCount`/`CoupledCount` は表現されない
- `bytes.Reader` は `io.ReadSeeker` を実装する
- `Reset()` 後の `Bandwidth()` は動的内部状態に由来して変化し得る（fresh 値に一致）
- 8k/12k Hz・2.5 ms・自動 bitrate の stereo が mono になる挙動は、C の libopus で直接検証した結果と一致

---

## 3. 確認された不具合

### [中〜低] `MultistreamPacketGetNumSamples` が巨大な `streams` で panic する

対象箇所: `multistream.go:1116-1121`（`splitMultistreamPackets`）

```go
if streams < 1 { return ... }
packets := make([][]byte, streams) // 検証前に巨大確保
```

`streams` が負数・0 の場合はエラーになるが、`math.MaxInt` などの巨大値では `make([][]byte, streams)` が先に実行され

```text
panic: runtime error: makeslice: len out of range
```

となる。パケットデータ長やストリーム数との整合性を確認する前に確保しているため。

再現:

```go
enc, _ := opus.NewEncoder(48000, 1, opus.ApplicationAudio)
pkt, _ := enc.Encode(make([]int16, 960), 960)
_, err := opus.MultistreamPacketGetNumSamples(pkt, math.MaxInt, 48000)
```

- 期待: `ErrBadArg` 相当のエラー
- 実際: panic

通常の Ogg Opus メタデータ由来の `StreamCount` は `uint8`（最大 255）なので、通常のパケット処理経路からは到達しない。直接 API を不正引数で呼ぶ場合の堅牢性問題。

テスト `TestMultistreamGetNumSamplesHugeStreams` はこのため失敗する（このテストを除外すると全 28 テスト PASS）。

---

## 4. 参考所見（異常に大きな引数によるリソース消費）

`PacketPad` / `MultistreamPacketPad` に `newLen = math.MaxInt` のような極端な値を渡すと、エラーではなくパディング領域を大量に埋める処理へ進み、巨大なメモリ確保・OOM を引き起こす。

- `repacketizer.go:67-83`（`PacketPad`）
- `repacketizer.go:116-146`（`MultistreamPacketPad`）
- `repacketizer_libopus.go:389` 付近の `for len(data) < totSize { data = append(data, 0) }`

`newLen < len(packet)` など通常の不正値は正しく `ErrBadArg` になる。極端な長さの上限チェックがない点は DoS 耐性上の留意点（テスト本体では環境保護のため OOM 再現は除外）。

---

## 5. Go Fuzz 結果

### 最初の並列実行で発生した失敗の切り分け

5 ターゲットを同時に `-parallel` 既定（16 workers ずつ）で実行した際、同一時刻に以下が発生した。

- `FuzzDecode`: hung/terminated unexpectedly（保存入力 `17c5b336d3fc1d38`）
- `FuzzRepacketizer`: exit status 2（保存入力 `8c480ea6b9f09491`）
- `FuzzMultistreamDecode`: hung/terminated unexpectedly（保存入力 `a0d0f4391f4d2e6a`）
- `FuzzPacketExtensions`: `VirtualAlloc ... failed` / `fatal error: out of memory`（新規入力を保存せず）

切り分け:
- 保存された 3 入力はすべて単独再生で **PASS**
- 各ターゲットを単独・`-parallel=4` で再実行するとすべて **PASS**
- FuzzPacketExtensions の既存コーパス入力も単独実行で **PASS**
- 生成された一時コーパスは削除済み（リポジトリ既存の `FuzzPacketExtensions/47015fcde44af36a` は残置）

→ 並列実行によるメモリ枯渇由来のアーティファクトと判断し、コーデック不具合としては計上していない。

### 個別実行結果（すべて PASS）

| Fuzz ターゲット | 実行時間 | 結果（おおよその exec 数） |
|---|---:|---|
| `FuzzDecoderSequence` | 64s | PASS（約 87k） |
| `FuzzDecode` | 25s | PASS（約 244k） |
| `FuzzRepacketizer` | 25s | PASS（約 1.12M） |
| `FuzzMultistreamDecode` | 25s | PASS（約 297k） |
| `FuzzPacketExtensions` | 25s | PASS（約 1.27M） |
| `FuzzDecodeFloat` | 25s | PASS（約 460k） |
| `FuzzEncoderSequence` | 25s | PASS（約 61k、既存コーパス再生込み） |
| `FuzzOggParsers` | 20s | PASS（約 1.73M） |
| `FuzzOggOpusReaderWriter` | 25s | PASS（約 447k） |
| `FuzzKernelsFloat` | 25s | PASS（約 518k） |
| `FuzzKernelsFixed` | 25s | PASS（約 557k） |
| `FuzzOpusrefDecoderDifferential`（`-tags opusref`） | 15s | PASS（約 131k、ベースライン 2014 件） |

---

## 6. 変更状態

- リポジトリのソース・テスト・設定に対する変更・修正・コミットはなし
- `git status --short` は空
- 外部テストモジュールとログは `%TEMP%\opencode\` 配下にのみ存在
- 主なログ: `baseline_test.log`、`race_test.log`、`opusref_test.log`、`opusref_all.log`、`adv_final_excluding.log`、`fuzz_seq_*.log`
