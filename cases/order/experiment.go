package order

import (
	"fmt"
	"io"
	"time"

	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

// Run はユースケース2「EC注文と商品価格改定」の比較実験を実行し、経過を w に書き出す。
//
// シナリオ:
//  1. 1,000円の商品を1個注文（請求額 1,000円を顧客に通知）
//  2. 翌日、管理者が商品マスタの価格を 1,500円に値上げ
//  3. 過去の注文の請求金額を再取得（領収書の再発行・経理の月次集計などを想定）
func Run(w io.Writer) lab.Result {
	jst := time.FixedZone("JST", 9*60*60)
	clock := lab.NewClock(time.Date(2026, 12, 1, 14, 0, 0, 0, jst))

	catalog := NewCatalog()
	store := NewStore()
	catalog.Upsert(Product{ID: "P-001", Name: "Go言語Tシャツ", UnitPrice: 1000})

	lab.Section(w, "ユースケース2: EC注文と商品価格改定（order）")

	// --- 1. 注文 ---------------------------------------------------------
	lab.Step(w, "[%s] 1,000円の「Go言語Tシャツ」を1個注文", clock.Now().Format("01/02 15:04"))
	ref := store.PlaceRefOrder("ORD-REF-001", "P-001", 1, clock.Now())
	snap, err := store.PlaceSnapshotOrder("ORD-SNP-001", catalog, "P-001", 1, clock.Now())
	if err != nil {
		fmt.Fprintf(w, "  注文失敗: %v\n", err)
		return lab.Result{Case: "order（EC注文）"}
	}
	refBilled, _ := ref.Total(catalog)
	snapBilled := snap.Total()
	fmt.Fprintf(w, "  RefOrder      %s: 請求額 %s（顧客へメール送信・決済済み）\n", ref.ID, lab.Yen(refBilled))
	fmt.Fprintf(w, "  SnapshotOrder %s: 請求額 %s（顧客へメール送信・決済済み）\n", snap.ID, lab.Yen(snapBilled))
	fmt.Fprintf(w, "    注文行: {ProductID:%s ProductName:%q UnitPrice:%d Quantity:%d}\n",
		snap.Lines[0].ProductID, snap.Lines[0].ProductName, snap.Lines[0].UnitPrice, snap.Lines[0].Quantity)

	// --- 2. 価格改定 -------------------------------------------------------
	clock.Set(time.Date(2026, 12, 2, 10, 0, 0, 0, jst))
	lab.Step(w, "[%s] 管理者が商品マスタを値上げ: 1,000円 → 1,500円（名称も「Go言語Tシャツ 2027年版」に変更）",
		clock.Now().Format("01/02 15:04"))
	_ = catalog.UpdatePrice("P-001", 1500)
	catalog.Upsert(Product{ID: "P-001", Name: "Go言語Tシャツ 2027年版", UnitPrice: 1500})

	// --- 3. 過去注文の再取得 -------------------------------------------------
	clock.Set(time.Date(2026, 12, 8, 9, 0, 0, 0, jst))
	lab.Step(w, "[%s] 顧客から「12/1 の注文の領収書を再発行して」→ 過去注文の請求金額を再取得", clock.Now().Format("01/02 15:04"))

	gotRef, _ := store.RefOrder(ref.ID)
	refNow, _ := gotRef.Total(catalog)
	refName, _ := gotRef.ProductName(catalog)
	fmt.Fprintf(w, "  [RefOrder]      %s 商品名=%q 請求額=%s（注文時 %s）",
		gotRef.ID, refName, lab.Yen(refNow), lab.Yen(refBilled))
	refBroken := refNow != refBilled
	if refBroken {
		fmt.Fprintf(w, "  ✗ 事故: 過去の請求額が %s 勝手に書き換わった！\n", lab.Yen(refNow-refBilled))
		fmt.Fprintln(w, "      → 領収書と実際の決済額が不一致。売上集計も過去に遡って狂う。")
		fmt.Fprintln(w, "      → 注文時の価格はどこにも残っていないので、正しい値を自力で復元できない。")
	} else {
		fmt.Fprintln(w, "  ✓ 一致")
	}

	gotSnap, _ := store.SnapshotOrder(snap.ID)
	snapNow := gotSnap.Total()
	fmt.Fprintf(w, "  [SnapshotOrder] %s 商品名=%q 請求額=%s（注文時 %s）",
		gotSnap.ID, gotSnap.Lines[0].ProductName, lab.Yen(snapNow), lab.Yen(snapBilled))
	if snapNow == snapBilled {
		fmt.Fprintln(w, "  ✓ 注文確定時の値がそのまま残っている")
	} else {
		fmt.Fprintln(w, "  ✗ 不一致")
	}
	cur, _ := catalog.Get("P-001")
	fmt.Fprintf(w, "    （参考: 現在のマスタ価格は %s。新規注文にはこちらが使われる）\n", lab.Yen(cur.UnitPrice))

	refVerdict := "注文時の金額が保たれる"
	if refBroken {
		refVerdict = fmt.Sprintf("%s → %s に変わる事故", lab.Yen(refBilled), lab.Yen(refNow))
	}
	return lab.Result{
		Case: "order（EC注文）",
		Verdicts: []lab.Verdict{
			{
				Aspect:    "価格改定後の過去請求額",
				Mutable:   refVerdict,
				Immutable: fmt.Sprintf("%s のまま不変", lab.Yen(snapNow)),
				Winner:    lab.WinImmutable,
			},
			{
				Aspect:    "商品名の誤記修正を過去注文へ反映",
				Mutable:   "自動で反映される",
				Immutable: "反映されない（意図的。必要なら別途対応）",
				Winner:    lab.WinMutable,
			},
			{
				Aspect:    "ストレージ",
				Mutable:   "ID と数量のみ（最小）",
				Immutable: "商品名・単価を行ごとに重複保存",
				Winner:    lab.WinMutable,
			},
		},
	}
}
