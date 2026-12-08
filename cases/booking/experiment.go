package booking

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/aq35/go-update-vs-append-lab/internal/lab"
)

const (
	users   = 10
	trials  = 100
	latency = 2 * time.Millisecond
	seatID  = "PLATINUM-A-1"
)

// Outcome は1回の同時予約ラッシュの結果。
type Outcome struct {
	Winners  []string
	SoldOut  int
	Conflict int
}

// Rush は n 人が「よーいドン」で同時に reserve を呼んだ結果を集計する。
func Rush(n int, reserve func(userID string) error) Outcome {
	var (
		mu    sync.Mutex
		out   Outcome
		wg    sync.WaitGroup
		start = make(chan struct{})
	)
	for i := 1; i <= n; i++ {
		userID := fmt.Sprintf("user%02d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // 全員が揃ってから一斉にリクエスト
			err := reserve(userID)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				out.Winners = append(out.Winners, userID)
			case errors.Is(err, ErrSoldOut):
				out.SoldOut++
			case errors.Is(err, ErrConflict):
				out.Conflict++
			}
		}()
	}
	close(start)
	wg.Wait()
	return out
}

// Run はユースケース3「ライブ座席予約」の比較実験を実行し、経過を w に書き出す。
func Run(w io.Writer) lab.Result {
	lab.Section(w, "ユースケース3: ライブ座席予約（booking）")
	fmt.Fprintf(w, "残り1席のプラチナチケット %s に、%d人が同時に予約リクエスト（各処理に %v の待ち）\n", seatID, users, latency)

	// --- 1回目を詳しく見る ------------------------------------------------
	lab.Step(w, "1回目の同時予約ラッシュ")

	naive := NewNaiveAppendBooking(1, latency)
	n := Rush(users, func(u string) error { return naive.Reserve(seatID, u) })
	fmt.Fprintf(w, "  [NaiveAppendBooking]       成功 %2d人 / 満席で拒否 %d人  → 予約履歴 %d行（定員1）",
		len(n.Winners), n.SoldOut, len(naive.Reservations()))
	if len(naive.Reservations()) > 1 {
		fmt.Fprintf(w, "  ✗ オーバーブッキング！\n")
	} else {
		fmt.Fprintln(w)
	}

	opt := NewLockedRowUpdateBooking(seatID, latency)
	o := Rush(users, opt.ReserveOptimistic)
	s := opt.Seat()
	fmt.Fprintf(w, "  [LockedRowUpdate 楽観ロック] 成功 %2d人 / 満席 %d人 / 競合で拒否 %d人  → 座席行: IsReserved=%v ReservedBy=%s\n",
		len(o.Winners), o.SoldOut, o.Conflict, s.IsReserved, s.ReservedBy)

	pes := NewLockedRowUpdateBooking(seatID, latency)
	p := Rush(users, pes.ReservePessimistic)
	s = pes.Seat()
	fmt.Fprintf(w, "  [LockedRowUpdate 排他ロック] 成功 %2d人 / 満席で拒否 %d人  → 座席行: IsReserved=%v ReservedBy=%s\n",
		len(p.Winners), p.SoldOut, s.IsReserved, s.ReservedBy)

	// --- 統計 ------------------------------------------------------------
	lab.Step(w, "同じラッシュを %d 回繰り返した統計", trials)
	var naiveOver, naiveMax, optOK, pesOK int
	for i := 0; i < trials; i++ {
		nb := NewNaiveAppendBooking(1, latency)
		Rush(users, func(u string) error { return nb.Reserve(seatID, u) })
		if c := len(nb.Reservations()); c > 1 {
			naiveOver++
			naiveMax = max(naiveMax, c)
		}
		if len(Rush(users, NewLockedRowUpdateBooking(seatID, latency).ReserveOptimistic).Winners) == 1 {
			optOK++
		}
		if len(Rush(users, NewLockedRowUpdateBooking(seatID, latency).ReservePessimistic).Winners) == 1 {
			pesOK++
		}
	}
	fmt.Fprintf(w, "  NaiveAppendBooking         : オーバーブッキング %d/%d 回（最大 %d 人に同じ1席を販売）\n", naiveOver, trials, naiveMax)
	fmt.Fprintf(w, "  LockedRowUpdate（楽観ロック）: ちょうど1人だけ成功 %d/%d 回\n", optOK, trials)
	fmt.Fprintf(w, "  LockedRowUpdate（排他ロック）: ちょうど1人だけ成功 %d/%d 回\n", pesOK, trials)

	fmt.Fprintln(w, "\n  考察: 「残席がある」は “いまの状態” に対する判断。状態が1行にまとまっていれば、")
	fmt.Fprintln(w, "        その行をロック（または version で条件付き UPDATE）するだけで判断と書き込みを原子化できる。")
	fmt.Fprintln(w, "        追記型でも一意制約や席ごとのロックで防げるが、「数えて判断」する限り何らかの直列化が必須になる。")

	return lab.Result{
		Case: "booking（ライブ座席予約）",
		Verdicts: []lab.Verdict{
			{
				Aspect:    "同時予約での定員の保証",
				Mutable:   fmt.Sprintf("楽観 %d/%d・排他 %d/%d 回で1人だけ成功", optOK, trials, pesOK, trials),
				Immutable: fmt.Sprintf("Naive 追記は %d/%d 回オーバーブッキング", naiveOver, trials),
				Winner:    lab.WinMutable,
			},
			{
				Aspect:    "「空いているか？」の判定コスト",
				Mutable:   "座席行1行を読むだけ O(1)",
				Immutable: "予約履歴を数える O(n)",
				Winner:    lab.WinMutable,
			},
			{
				Aspect:    "誰がいつ予約/キャンセルしたかの経緯",
				Mutable:   "最終状態のみ（必要なら別途ログを追記）",
				Immutable: "履歴として残る",
				Winner:    lab.WinImmutable,
			},
		},
	}
}
