package wallet

import (
	"errors"
	"sync"
)

// ErrInsufficientBalance は残高不足を表す。
var ErrInsufficientBalance = errors.New("wallet: insufficient balance")

// MutableWallet は「上書き更新」設計のウォレット。
//
// 状態は Balance という1つの数値だけで、付与・利用のたびに
// Balance を直接 += / -= する。RDB でいえば
//
//	UPDATE wallets SET balance = balance - 300 WHERE user_id = ?
//
// を発行するのと同じで、「なぜ今この値なのか」という経緯は一切残らない。
type MutableWallet struct {
	mu      sync.Mutex
	Balance int
}

// NewMutableWallet は残高0のウォレットを返す。
func NewMutableWallet() *MutableWallet {
	return &MutableWallet{}
}

// Grant はポイントを付与する（Balance += amount）。
func (w *MutableWallet) Grant(amount int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Balance += amount
}

// Use はポイントを利用する（Balance -= amount）。
//
// requestID を受け取っても保存する場所がないため、
// 同じリクエストが再送されても区別できない。
func (w *MutableWallet) Use(requestID string, amount int) error {
	_ = requestID // 保存先が無いので捨てるしかない
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.Balance < amount {
		return ErrInsufficientBalance
	}
	w.Balance -= amount
	return nil
}

// CurrentBalance は現在の残高を返す。
func (w *MutableWallet) CurrentBalance() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Balance
}

// SetBalance は残高を直接書き換える（運用者による手動補正を想定）。
// 「正しい値」を知る手段がない以上、渡された値を信じるしかない。
func (w *MutableWallet) SetBalance(v int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Balance = v
}
