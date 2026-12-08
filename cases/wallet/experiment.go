package wallet

import (
	"fmt"
	"io"
	"time"

	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

// Run はユースケース1「ポイント残高管理」の比較実験を実行し、経過を w に書き出す。
//
// シナリオ:
//  1. 1000pt 付与
//  2. 300pt 利用 … ところがレスポンスがネットワークエラーで失われ、
//     クライアントが同じリクエストを再送 → 二重引き落としが発生
//  3. 「今月の利用履歴の監査」を試みる
//  4. 「バグ発生前の正しい残高」への復旧を試みる
func Run(w io.Writer) lab.Result {
	jst := time.FixedZone("JST", 9*60*60)
	clock := lab.NewClock(time.Date(2026, 12, 1, 10, 0, 0, 0, jst))

	mw := NewMutableWallet()
	lw := NewLedgerWallet(clock.Now)

	lab.Section(w, "ユースケース1: ポイント残高管理（wallet）")

	// --- 1. 付与 ---------------------------------------------------------
	lab.Step(w, "[%s] 1000pt 付与", clock.Now().Format("01/02 15:04"))
	mw.Grant(1000)
	lw.Grant("req-grant-001", 1000, "入会キャンペーン")
	fmt.Fprintf(w, "  Mutable 残高: %s / Ledger 残高: %s\n", lab.Pt(mw.CurrentBalance()), lab.Pt(lw.Balance()))

	// --- 2. 利用 + 二重引き落とし ------------------------------------------
	clock.Set(time.Date(2026, 12, 3, 12, 0, 0, 0, jst))
	lab.Step(w, "[%s] 300pt 利用（req-use-001）", clock.Now().Format("01/02 15:04"))
	_ = mw.Use("req-use-001", 300)
	_, _ = lw.Use("req-use-001", 300, "コンビニで利用")
	fmt.Fprintf(w, "  Mutable 残高: %s / Ledger 残高: %s\n", lab.Pt(mw.CurrentBalance()), lab.Pt(lw.Balance()))

	clock.Advance(30 * time.Second)
	lab.Step(w, "[%s] ネットワークエラー → クライアントが req-use-001 を再送（二重引き落としバグ）", clock.Now().Format("01/02 15:04:05"))
	_ = mw.Use("req-use-001", 300)
	_, _ = lw.Use("req-use-001", 300, "コンビニで利用")
	fmt.Fprintf(w, "  Mutable 残高: %s / Ledger 残高: %s   ← どちらも 300pt 多く減っている\n",
		lab.Pt(mw.CurrentBalance()), lab.Pt(lw.Balance()))

	// --- 3. 監査 ---------------------------------------------------------
	clock.Set(time.Date(2026, 12, 8, 9, 0, 0, 0, jst))
	monthStart := time.Date(2026, 12, 1, 0, 0, 0, 0, jst)
	monthEnd := monthStart.AddDate(0, 1, 0)
	lab.Step(w, "[%s] ユーザーから問い合わせ「300pt しか使っていないのに 600pt 減っている」→ 今月の利用履歴を監査",
		clock.Now().Format("01/02 15:04"))

	fmt.Fprintln(w, "  [Mutable] 手元にあるデータ:")
	fmt.Fprintf(w, "    wallets.balance = %d\n", mw.CurrentBalance())
	fmt.Fprintln(w, "    → 履歴が存在しないため「いつ・何に・何pt使ったか」を答えられない。")
	fmt.Fprintln(w, "      ユーザーの主張が正しいのか、本当に2回使ったのかも判別不能。")

	fmt.Fprintln(w, "  [Ledger] 今月の台帳:")
	auditEntries := lw.History(monthStart, monthEnd)
	for _, e := range auditEntries {
		fmt.Fprintf(w, "    #%d %s %-8s %8s  req=%-14s %s\n",
			e.Seq, e.At.Format("01/02 15:04:05"), e.Type, fmt.Sprintf("%+d", e.Amount), e.RequestID, e.Memo)
	}
	dups := lw.FindDuplicateUses()
	for _, d := range dups {
		fmt.Fprintf(w, "    ⚠ 重複検知: #%d は %s の再送による二重引き落とし（%s）\n", d.Seq, d.RequestID, lab.Pt(-d.Amount))
	}

	// --- 4. 復旧 ---------------------------------------------------------
	lab.Step(w, "バグ発生前の正しい残高への復旧を試みる")

	fmt.Fprintln(w, "  [Mutable]")
	fmt.Fprintln(w, "    バグ発生前の残高を再構成する材料がない。")
	fmt.Fprintln(w, "    担当者が「たぶん 700pt だろう」と推測して SetBalance(700) するしかない。")
	fmt.Fprintln(w, "    （仮にその間に別の正当な取引があれば、その推測も誤りになる）")
	mw.SetBalance(700)
	fmt.Fprintf(w, "    → 残高 %s。ただし根拠も操作記録も残らず、上書き前の値 400 も消えた。\n", lab.Pt(mw.CurrentBalance()))

	fmt.Fprintln(w, "  [Ledger]")
	var ledgerRestored bool
	for _, d := range dups {
		before := lw.BalanceBefore(d.Seq)
		fmt.Fprintf(w, "    台帳から再構成した「#%d 直前の残高」= %s（＝本来あるべき残高）\n", d.Seq, lab.Pt(before))
		rev, err := lw.Reverse(d.Seq, "二重引き落としの取消（問い合わせ対応）")
		if err != nil {
			fmt.Fprintf(w, "    取消失敗: %v\n", err)
			continue
		}
		fmt.Fprintf(w, "    取消エントリを追記: #%d %s %+d（元の #%d は削除せず残す）\n", rev.Seq, rev.Type, rev.Amount, d.Seq)
		ledgerRestored = true
	}
	recomputed, err := lw.Recompute()
	fmt.Fprintf(w, "    → 残高 %s（台帳から再集計: %s, 検証: %s）\n",
		lab.Pt(lw.Balance()), lab.Pt(recomputed), okOrErr(err))
	fmt.Fprintf(w, "    → バグ発生時点 (%s) の残高も今なお再現可能: %s\n",
		time.Date(2026, 12, 3, 12, 0, 30, 0, jst).Format("01/02 15:04:05"),
		lab.Pt(lw.BalanceAt(time.Date(2026, 12, 3, 12, 0, 30, 0, jst))))

	ledgerVerdict := "重複を自動検知し赤伝で 700pt に復旧。経緯も全て残る"
	if !ledgerRestored {
		ledgerVerdict = "復旧失敗"
	}

	return lab.Result{
		Case: "wallet（ポイント残高）",
		Verdicts: []lab.Verdict{
			{
				Aspect:    "今月の利用履歴の監査",
				Mutable:   "不可能（残高 400 という結果しかない）",
				Immutable: fmt.Sprintf("可能（%d件の取引から重複 %d件を特定）", len(auditEntries), len(dups)),
				Winner:    lab.WinImmutable,
			},
			{
				Aspect:    "バグ前の残高への復旧",
				Mutable:   "推測で上書きするしかない（根拠・記録なし）",
				Immutable: ledgerVerdict,
				Winner:    lab.WinImmutable,
			},
			{
				Aspect:    "現在残高の取得コスト",
				Mutable:   "O(1)",
				Immutable: "キャッシュで O(1)、検証時は O(n)",
				Winner:    lab.WinDraw,
			},
		},
	}
}

func okOrErr(err error) string {
	if err != nil {
		return "NG " + err.Error()
	}
	return "OK"
}
