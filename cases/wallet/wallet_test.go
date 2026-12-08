package wallet

import (
	"io"
	"sync"
	"testing"
	"time"
)

func TestMutableWallet_DoubleDebitLosesHistory(t *testing.T) {
	w := NewMutableWallet()
	w.Grant(1000)
	_ = w.Use("req-1", 300)
	_ = w.Use("req-1", 300) // 再送
	if got := w.CurrentBalance(); got != 400 {
		t.Fatalf("balance = %d, want 400", got)
	}
}

func TestLedgerWallet_DetectAndReverseDuplicate(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := base
	w := NewLedgerWallet(func() time.Time { now = now.Add(time.Minute); return now })

	w.Grant("g-1", 1000, "")
	if _, err := w.Use("u-1", 300, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Use("u-1", 300, ""); err != nil {
		t.Fatal(err)
	}
	if got := w.Balance(); got != 400 {
		t.Fatalf("balance after bug = %d, want 400", got)
	}

	dups := w.FindDuplicateUses()
	if len(dups) != 1 || dups[0].Seq != 3 {
		t.Fatalf("dups = %+v, want one entry with Seq 3", dups)
	}
	if got := w.BalanceBefore(3); got != 700 {
		t.Fatalf("BalanceBefore(3) = %d, want 700", got)
	}
	if _, err := w.Reverse(3, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Reverse(3, ""); err != ErrAlreadyReversed {
		t.Fatalf("second reverse err = %v, want ErrAlreadyReversed", err)
	}
	if got, err := w.Recompute(); err != nil || got != 700 {
		t.Fatalf("Recompute = %d, %v; want 700, nil", got, err)
	}
	if len(w.FindDuplicateUses()) != 0 {
		t.Fatal("reversed duplicate should not be reported again")
	}
	// 履歴は消えていない
	if n := len(w.History(base, base.AddDate(0, 1, 0))); n != 4 {
		t.Fatalf("history len = %d, want 4", n)
	}
}

func TestLedgerWallet_Concurrent(t *testing.T) {
	w := NewLedgerWallet(nil)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			w.Grant("g", 10, "")
		}()
	}
	wg.Wait()
	if got, err := w.Recompute(); err != nil || got != 1000 {
		t.Fatalf("Recompute = %d, %v; want 1000, nil", got, err)
	}
}

func TestRun(t *testing.T) {
	r := Run(io.Discard)
	if len(r.Verdicts) == 0 {
		t.Fatal("no verdicts")
	}
}
