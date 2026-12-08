// Command main は各ユースケースの実験を順番に実行し、
// 「上書き更新（Mutable）」と「追記・スナップショット（Immutable）」の比較結果を表示する。
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/aq35/go-update-vs-append-lab/cases/order"
	"github.com/aq35/go-update-vs-append-lab/cases/wallet"
	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

// experiments は実行順に並べたユースケース一覧。ユースケースを増やすときはここに追加する。
var experiments = []func(io.Writer) lab.Result{
	wallet.Run,
	order.Run,
}

func main() {
	out := os.Stdout
	fmt.Fprintln(out, "上書き更新（Mutable） vs 追記・スナップショット（Immutable）比較実験")

	results := make([]lab.Result, 0, len(experiments))
	for _, run := range experiments {
		results = append(results, run(out))
	}

	printSummary(out, results)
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
			fmt.Fprintf(w, "      → 優位: %s\n", v.Winner)
			score[v.Winner]++
		}
	}
	fmt.Fprintf(w, "\n%s\n", strings.Repeat("-", 64))
	fmt.Fprintf(w, "観点別の優位数  Immutable: %d / Mutable: %d / 引き分け: %d\n",
		score["Immutable"], score["Mutable"], score["引き分け"])
	fmt.Fprintln(w, "結論: 「事実（いつ何が起きたか）」と「その時点の値」を残す設計は、監査・復旧・過去の再現で圧倒的に強い。")
	fmt.Fprintln(w, "      一方で、記録量や「マスタ修正を過去にも反映したい」要件ではトレードオフがある。")
}
