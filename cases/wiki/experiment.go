package wiki

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

const (
	otherDocs        = 500   // 他の記事数（履歴テーブルを現実的な大きさにする）
	revsPerOtherDoc  = 10    // 他の記事1件あたりの版数
	readsForMeasure  = 20000 // 読み取り性能比較での閲覧回数
	targetDocID      = "onboarding"
	displayBodyRunes = 28
)

// Run はユースケース4「社内Wikiの編集」の実験を実行し、経過を w に書き出す。
func Run(w io.Writer) lab.Result {
	jst := time.FixedZone("JST", 9*60*60)
	clock := lab.NewClock(time.Date(2026, 11, 1, 9, 0, 0, 0, jst))
	wk := New(clock.Now)

	lab.Section(w, "ユースケース4: 社内Wikiの編集（wiki / ハイブリッド）")
	fmt.Fprintln(w, "設計: CurrentDoc（最新1行を上書き・表示用） + DocRevisions（全版を追記・監査/ロールバック用）")

	// 他の記事の履歴を積んでおく（履歴テーブルは全記事分が1テーブルに溜まる）
	for i := 0; i < otherDocs; i++ {
		id := fmt.Sprintf("doc-%03d", i)
		for v := 0; v < revsPerOtherDoc; v++ {
			_, _ = wk.Save(id, v, id, fmt.Sprintf("body v%d", v+1), "bot", "")
		}
	}
	fmt.Fprintf(w, "（前提: 他に %d 記事 × %d 版 = %s 行の履歴が既にある）\n",
		otherDocs, revsPerOtherDoc, lab.Comma(otherDocs*revsPerOtherDoc))

	// --- 1. 3回編集 ------------------------------------------------------
	lab.Step(w, "記事「新人オンボーディング」を3回編集")
	edits := []struct {
		at                     time.Time
		editor, title, body, c string
	}{
		{time.Date(2026, 12, 1, 10, 0, 0, 0, jst), "tanaka", "新人オンボーディング", "初日はPCセットアップ。Slackに参加してください。", "初版"},
		{time.Date(2026, 12, 3, 15, 30, 0, 0, jst), "suzuki", "新人オンボーディング", "初日はPCセットアップ。Slackと勤怠システムに登録してください。", "勤怠を追記"},
		{time.Date(2026, 12, 5, 18, 45, 0, 0, jst), "intern", "新人オンボーディング（WIP）", "TODO: あとで書く", "全面書き換え（誤操作）"},
	}
	base := 0
	for _, e := range edits {
		clock.Set(e.at)
		d, err := wk.Save(targetDocID, base, e.title, e.body, e.editor, e.c)
		if err != nil {
			fmt.Fprintf(w, "  保存失敗: %v\n", err)
			continue
		}
		base = d.Version
		fmt.Fprintf(w, "  v%d %s by %-7s 「%s」 %s\n", d.Version, d.UpdatedAt.Format("01/02 15:04"), d.UpdatedBy, d.Title, short(d.Body))
	}

	// ついでに同時編集の上書き消失防止も確認
	_, err := wk.Save(targetDocID, 2, "古い画面から保存", "…", "sato", "")
	if errors.Is(err, ErrStaleVersion) {
		fmt.Fprintf(w, "  （v2 を開いたままの sato が保存 → 拒否: %v。後勝ちで v3 を消さない）\n", err)
	}

	// --- 2. 最新記事の高速取得 -------------------------------------------------
	lab.Step(w, "最新記事の取得（閲覧 %s 回で比較）", lab.Comma(readsForMeasure))
	cur, _ := wk.Get(targetDocID)
	fmt.Fprintf(w, "  最新: v%d 「%s」 %s\n", cur.Version, cur.Title, short(cur.Body))

	t0 := time.Now()
	for i := 0; i < readsForMeasure; i++ {
		_, _ = wk.Get(targetDocID)
	}
	hybridDur := time.Since(t0)

	var scanned int
	t0 = time.Now()
	for i := 0; i < readsForMeasure; i++ {
		_, scanned, _ = wk.LatestFromRevisions(targetDocID)
	}
	appendDur := time.Since(t0)

	fmt.Fprintf(w, "  CurrentDoc を主キー参照（ハイブリッド） : 1回あたり 1 行  / 合計 %v\n", hybridDur.Round(time.Microsecond))
	fmt.Fprintf(w, "  DocRevisions から最新を探す（追記のみ）: 1回あたり %s 行 / 合計 %v",
		lab.Comma(scanned), appendDur.Round(time.Microsecond))
	ratio := 0.0
	if hybridDur > 0 {
		ratio = float64(appendDur) / float64(hybridDur)
		fmt.Fprintf(w, "（約 %.0f 倍遅い）", ratio)
	}
	fmt.Fprintln(w, "\n  ※ 実DBなら (doc_id, version) の索引で緩和できるが、「最新」を毎回求める手間は残る。時間は実行環境で変動する。")

	// --- 3. ロールバック ---------------------------------------------------------
	clock.Set(time.Date(2026, 12, 8, 9, 0, 0, 0, jst))
	lab.Step(w, "[%s] 誤操作に気づいたので「バージョン1の内容に戻す」", clock.Now().Format("01/02 15:04"))
	rb, err := wk.Rollback(targetDocID, 1, "tanaka")
	if err != nil {
		fmt.Fprintf(w, "  ロールバック失敗: %v\n", err)
	} else {
		fmt.Fprintf(w, "  最新: v%d 「%s」 %s\n", rb.Version, rb.Title, short(rb.Body))
	}
	v1, _ := wk.Revision(targetDocID, 1)
	rolledBack := err == nil && rb.Title == v1.Title && rb.Body == v1.Body
	fmt.Fprintln(w, "  履歴（何も消えていない。ロールバック自体も1つの版として記録される）:")
	for _, r := range wk.History(targetDocID) {
		fmt.Fprintf(w, "    v%d %s by %-7s %-22s 「%s」\n", r.Version, r.EditedAt.Format("01/02 15:04"), r.Editor, r.Comment, r.Title)
	}
	fmt.Fprintln(w, "\n  比較: CurrentDoc だけ（行更新のみ）なら v3 の上書きで v1 の本文は消え、ロールバック不能。")
	fmt.Fprintln(w, "        DocRevisions だけ（追記のみ）なら戻せるが、閲覧のたびに最新版を探すコストを払う。")

	rbResult := "v1 の内容で v4 を作成し復元"
	if !rolledBack {
		rbResult = "失敗"
	}
	return lab.Result{
		Case: "wiki（社内Wiki・ハイブリッド）",
		Verdicts: []lab.Verdict{
			{
				Aspect:    "最新記事の表示（読み取り多数）",
				Mutable:   "CurrentDoc を1行参照：最速",
				Immutable: fmt.Sprintf("毎回 %s 行の履歴から最新を探す（約 %.0f 倍遅い）", lab.Comma(scanned), ratio),
				Hybrid:    "CurrentDoc を1行参照：最速",
				Winner:    lab.WinHybrid,
			},
			{
				Aspect:    "v1 へのロールバック・編集者の追跡",
				Mutable:   "不可能（過去の本文が残っていない）",
				Immutable: "可能",
				Hybrid:    rbResult + "。編集者・日時も全て残る",
				Winner:    lab.WinHybrid,
			},
			{
				Aspect:    "書き込みの手間",
				Mutable:   "1行 UPDATE",
				Immutable: "1行 INSERT",
				Hybrid:    "INSERT + UPDATE を同一トランザクションで（2テーブルの整合が必要）",
				Winner:    lab.WinDraw,
			},
		},
	}
}

func short(s string) string {
	r := []rune(s)
	if len(r) > displayBodyRunes {
		return string(r[:displayBodyRunes]) + "…"
	}
	return s
}
