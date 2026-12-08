# go-update-vs-append-lab
上書き更新 vs 追記モデルの実験場：一番おすすめ

データモデリングにおける「上書き更新（Mutable）」と「追記・スナップショット（Immutable）」を、
ユースケースごとに Go のインメモリ構造体（＋ `sync.Mutex`）で再現して比較するリポジトリです。DB は使いません。

## 実行

```bash
go run ./cmd
```

```bash
go test -race ./...
```

## 構成

| パス | 内容 |
| --- | --- |
| `cmd/main.go` | 各ユースケースの実験を順に実行し、最後に比較サマリを表示 |
| `cases/wallet/` | ユースケース1：ポイント残高管理（`MutableWallet` vs `LedgerWallet`） |
| `cases/order/` | ユースケース2：EC注文と商品価格改定（`RefOrder` vs `SnapshotOrder`） |
| `internal/lab/` | 実験用の共通小道具（固定時計・結果型・出力整形） |

## ユースケース

### 1. wallet — ポイント残高の悲劇と台帳の勝利

- **MutableWallet**: `Balance` を直接 `+=` / `-=` する。
- **LedgerWallet**: 取引を `[]Entry` に追記するだけ。残高はキャッシュし、`Recompute` で台帳から再集計・検証できる。取消は元行を消さず「赤伝（REVERSAL）」を追記する。

シナリオ：1000pt 付与 → 300pt 利用 → ネットワークエラーで再送され二重引き落とし → 今月の利用履歴の監査 → バグ前の残高への復旧。
Mutable は監査不能・復旧は推測頼み。Ledger は同一 `RequestID` の重複を検知し、赤伝で 700pt に戻したうえで全経緯が残る。

### 2. order — マスタ参照の事故とスナップショット

- **RefOrder**: `ProductID` と `Quantity` のみ保持し、金額は商品マスタをリアルタイム参照。
- **SnapshotOrder**: 確定時の `ProductName` と `UnitPrice` を注文行へコピー保存。

シナリオ：1,000円の商品を1個注文 → 翌日マスタを 1,500円に値上げ → 過去注文の請求額を再取得。
RefOrder は過去の請求額が 1,500円に書き換わる事故が起き、SnapshotOrder は 1,000円のまま。

## ユースケースの追加

`cases/<name>/` に `func Run(io.Writer) lab.Result` を実装し、`cmd/main.go` の `experiments` に追加してください。
