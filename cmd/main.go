// Command main は各ユースケースの実験を順番に実行し、
// 「上書き更新（Mutable）」と「追記・スナップショット（Immutable）」の比較結果を表示する。
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aq35/go-update-vs-append-lab/cases/booking"
	"github.com/aq35/go-update-vs-append-lab/cases/order"
	"github.com/aq35/go-update-vs-append-lab/cases/wallet"
	"github.com/aq35/go-update-vs-append-lab/cases/wiki"
	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

// experiments は実行順に並べたユースケース一覧。ユースケースを増やすときはここに追加する。
var experiments = []func(io.Writer) lab.Result{
	wallet.Run,
	order.Run,
	booking.Run,
	wiki.Run,
}

func main() {
	out := os.Stdout
	fmt.Fprintln(out, "上書き更新（Mutable） vs 追記・スナップショット（Immutable）比較実験")

	results := make([]lab.Result, 0, len(experiments))
	for _, run := range experiments {
		results = append(results, run(out))
	}

	printSummary(out, results)
	printGuideline(out)
}

func printSummary(w io.Writer, results []lab.Result) {
	lab.Section(w, "比較サマリ")
	score := map[string]int{}
	for _, r := range results {
		fmt.Fprintf(w, "\n■ %s\n", r.Case)
		for _, v := range r.Verdicts {
			fmt.Fprintf(w, "  ・%s\n", v.Aspect)
			fmt.Fprintf(w, "      Mutable  : %s\n", v.Mutable)
			fmt.Fprintf(w, "      Immutable: %s\n", v.Immutable)
			if v.Hybrid != "" {
				fmt.Fprintf(w, "      Hybrid   : %s\n", v.Hybrid)
			}
			fmt.Fprintf(w, "      → 優位: %s\n", v.Winner)
			score[v.Winner]++
		}
	}
	fmt.Fprintf(w, "\n%s\n", strings.Repeat("-", 64))
	fmt.Fprintf(w, "観点別の優位数  Immutable: %d / Mutable: %d / Hybrid: %d / 引き分け: %d\n",
		score[lab.WinImmutable], score[lab.WinMutable], score[lab.WinHybrid], score[lab.WinDraw])
}

func printGuideline(w io.Writer) {
	lab.Section(w, "判断基準: 行更新か、追記・スナップショットか")
	fmt.Fprint(w, `
まず「そのデータは “状態(State)” か “事実(Fact)” か」を問う。

【追記・スナップショットにすべきデータ】= 起きた事実・確定した値
  ・お金/ポイントの増減など、取引そのものが業務上の事実          … wallet
  ・後から「なぜこの値か」を説明・監査・訂正する必要がある        … wallet（赤伝で訂正）
  ・マスタから導出した値が、ある時点で確定して他者に約束された     … order（請求額・商品名）
  ・過去版に戻したい・誰がいつ変えたか追いたい                    … wiki（履歴）

【行更新にすべきデータ】= いまの状態
  ・過去の値に業務上の価値がなく、「現在値」だけが意味を持つ      … booking（空席か否か）
  ・同時実行下で「いまの状態」に対する不変条件(定員・在庫・一意性)を
    守る必要がある → 判断対象を1行に集約し、行ロック/条件付きUPDATE … booking
  ・参照される側のマスタで、修正を全参照先へ即時反映したい        … order（商品マスタ自体）

【ハイブリッドにすべきデータ】= 両方の要件を持つ
  ・読み取り≫書き込み かつ 履歴も要る → 最新行(投影) + 履歴(追記) … wiki
  ・追記台帳の集計が重い → 残高をキャッシュ行に持つ               … wallet の balance キャッシュ
  ・行更新の座席にも監査要件がある → 座席行 + 予約イベントログ     … booking の発展形
  ※ 真実(Source of Truth)はどちらか一方に決め、もう一方は同一トランザクションで更新するか、
    真実から再構築できる形にしておく。

判定フロー:
  Q1. 確定した事実・他者への約束か？           Yes → 追記/スナップショット
  Q2. 過去の値を説明・復元する必要があるか？    Yes → 履歴を追記
  Q3. 同時更新で“いまの状態”の制約を守るか？   Yes → 判断対象を1行に集約して行更新＋ロック
  Q4. Q2 と (Q3 or 読み取り多数) が両方 Yes？    Yes → ハイブリッド
  すべて No → 素直な行更新で十分
`)
}
