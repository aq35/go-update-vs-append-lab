// Package lab は各ユースケース実験で共通に使う小道具（固定時計・結果型・出力ヘルパ）を提供する。
package lab

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// Clock は実験を決定的にするための手動で進める時計。
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock は t を現在時刻とする Clock を返す。
func NewClock(t time.Time) *Clock { return &Clock{now: t} }

// Now は現在時刻を返す。
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Set は現在時刻を t に設定する。
func (c *Clock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// Advance は現在時刻を d だけ進める。
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// Verdict の Winner に入れる値。
const (
	WinMutable   = "Mutable"
	WinImmutable = "Immutable"
	WinHybrid    = "Hybrid"
	WinDraw      = "引き分け"
)

// Verdict は1つの観点に対する Mutable / Immutable（/ Hybrid）それぞれの結果。
type Verdict struct {
	Aspect    string // 観点（例：「監査」）
	Mutable   string
	Immutable string
	Hybrid    string // ハイブリッド設計を比較する場合のみ設定
	Winner    string // WinMutable / WinImmutable / WinHybrid / WinDraw
}

// Result は1ユースケースの実験結果。
type Result struct {
	Case     string
	Verdicts []Verdict
}

// Section は見出しを出力する。
func Section(w io.Writer, title string) {
	fmt.Fprintf(w, "\n=== %s %s\n", title, strings.Repeat("=", max(0, 60-len([]rune(title)))))
}

// Step は手順の小見出しを出力する。
func Step(w io.Writer, format string, a ...any) {
	fmt.Fprintf(w, "\n--- "+format+"\n", a...)
}

// Yen は金額を「1,000円」形式に整形する。
func Yen(v int) string { return Comma(v) + "円" }

// Pt はポイントを「1,000pt」形式に整形する。
func Pt(v int) string { return Comma(v) + "pt" }

// Comma は整数を3桁区切りにする。
func Comma(v int) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	s := fmt.Sprint(v)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String()
}
