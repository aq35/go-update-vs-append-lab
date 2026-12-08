package wallet

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// EntryType は台帳エントリの種別。
type EntryType string

const (
	EntryGrant    EntryType = "GRANT"    // 付与
	EntryUse      EntryType = "USE"      // 利用
	EntryReversal EntryType = "REVERSAL" // 取消（赤伝）
)

// Entry は台帳の1行。一度追記したら二度と変更・削除しない（Immutable）。
type Entry struct {
	Seq       int       // 追記順の連番
	At        time.Time // 発生時刻
	Type      EntryType
	Amount    int    // 符号付き。付与は +、利用は -
	RequestID string // 呼び出し元のリクエストID（再送検知・監査に使う）
	Reverses  int    // REVERSAL の場合、取り消す対象エントリの Seq
	Memo      string
}

// ErrEntryNotFound は指定 Seq のエントリが存在しないことを表す。
var ErrEntryNotFound = errors.New("wallet: entry not found")

// ErrAlreadyReversed は既に取消済みのエントリを再度取り消そうとしたことを表す。
var ErrAlreadyReversed = errors.New("wallet: entry already reversed")

// LedgerWallet は「追記」設計のウォレット。
//
// 真実は entries（取引履歴）にだけあり、残高はそこから導出される値。
// 読み取り性能のため balance をキャッシュとして持つが、
// いつでも Recompute で台帳から再計算・検証できる。
type LedgerWallet struct {
	mu      sync.Mutex
	entries []Entry
	balance int // entries の合計のキャッシュ
	now     func() time.Time
}

// NewLedgerWallet は空の台帳ウォレットを返す。now は時刻の供給源（テスト・実験用に差し替え可能）。
func NewLedgerWallet(now func() time.Time) *LedgerWallet {
	if now == nil {
		now = time.Now
	}
	return &LedgerWallet{now: now}
}

func (w *LedgerWallet) appendLocked(e Entry) Entry {
	e.Seq = len(w.entries) + 1
	e.At = w.now()
	w.entries = append(w.entries, e)
	w.balance += e.Amount
	return e
}

// Grant はポイント付与を台帳に追記する。
func (w *LedgerWallet) Grant(requestID string, amount int, memo string) Entry {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appendLocked(Entry{Type: EntryGrant, Amount: amount, RequestID: requestID, Memo: memo})
}

// Use はポイント利用を台帳に追記する。
//
// 実験のため、ここではあえて冪等性チェックを入れていない（= MutableWallet と同じバグを踏む）。
// それでも RequestID が記録として残るので、後から監査で重複を発見できる。
func (w *LedgerWallet) Use(requestID string, amount int, memo string) (Entry, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.balance < amount {
		return Entry{}, ErrInsufficientBalance
	}
	return w.appendLocked(Entry{Type: EntryUse, Amount: -amount, RequestID: requestID, Memo: memo}), nil
}

// Reverse は既存エントリを打ち消す取消エントリ（赤伝）を追記する。
// 元のエントリは削除も書き換えもしない。
func (w *LedgerWallet) Reverse(seq int, memo string) (Entry, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if seq < 1 || seq > len(w.entries) {
		return Entry{}, ErrEntryNotFound
	}
	for _, e := range w.entries {
		if e.Type == EntryReversal && e.Reverses == seq {
			return Entry{}, ErrAlreadyReversed
		}
	}
	target := w.entries[seq-1]
	return w.appendLocked(Entry{
		Type:      EntryReversal,
		Amount:    -target.Amount,
		RequestID: "reversal-of-" + target.RequestID,
		Reverses:  seq,
		Memo:      memo,
	}), nil
}

// Balance はキャッシュ済みの現在残高を返す（O(1)）。
func (w *LedgerWallet) Balance() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.balance
}

// Recompute は台帳を頭から集計し直した残高を返し、キャッシュとの一致を検証する。
func (w *LedgerWallet) Recompute() (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	sum := 0
	for _, e := range w.entries {
		sum += e.Amount
	}
	if sum != w.balance {
		return sum, fmt.Errorf("wallet: cache mismatch: cached=%d recomputed=%d", w.balance, sum)
	}
	return sum, nil
}

// BalanceAt は時刻 t 時点（t を含む）の残高を台帳から再構成する。
func (w *LedgerWallet) BalanceAt(t time.Time) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	sum := 0
	for _, e := range w.entries {
		if e.At.After(t) {
			break
		}
		sum += e.Amount
	}
	return sum
}

// BalanceBefore は Seq が seq のエントリが追記される直前の残高を返す。
func (w *LedgerWallet) BalanceBefore(seq int) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	sum := 0
	for _, e := range w.entries {
		if e.Seq >= seq {
			break
		}
		sum += e.Amount
	}
	return sum
}

// History は [from, to) の範囲のエントリのコピーを返す。
func (w *LedgerWallet) History(from, to time.Time) []Entry {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []Entry
	for _, e := range w.entries {
		if !e.At.Before(from) && e.At.Before(to) {
			out = append(out, e)
		}
	}
	return out
}

// FindDuplicateUses は同一 RequestID で複数回記録された USE エントリを探し、
// 2件目以降（＝二重に処理されたもの）を返す。既に取り消されたものは除く。
func (w *LedgerWallet) FindDuplicateUses() []Entry {
	w.mu.Lock()
	defer w.mu.Unlock()
	reversed := map[int]bool{}
	for _, e := range w.entries {
		if e.Type == EntryReversal {
			reversed[e.Reverses] = true
		}
	}
	seen := map[string]bool{}
	var dups []Entry
	for _, e := range w.entries {
		if e.Type != EntryUse {
			continue
		}
		if seen[e.RequestID] && !reversed[e.Seq] {
			dups = append(dups, e)
		}
		seen[e.RequestID] = true
	}
	return dups
}
