package wiki

import (
	"errors"
	"io"
	"testing"
)

func TestSaveGetRollback(t *testing.T) {
	w := New(nil)
	if _, err := w.Save("d", 0, "t1", "b1", "a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Save("d", 1, "t2", "b2", "b", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Save("d", 2, "t3", "b3", "c", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Save("d", 2, "x", "x", "d", ""); !errors.Is(err, ErrStaleVersion) {
		t.Fatalf("stale save err = %v", err)
	}

	cur, err := w.Get("d")
	if err != nil || cur.Version != 3 || cur.Body != "b3" {
		t.Fatalf("Get = %+v, %v", cur, err)
	}
	if latest, _, _ := w.LatestFromRevisions("d"); latest.Body != cur.Body {
		t.Fatalf("CurrentDoc and DocRevisions disagree: %q vs %q", cur.Body, latest.Body)
	}

	rb, err := w.Rollback("d", 1, "a")
	if err != nil || rb.Version != 4 || rb.Title != "t1" || rb.Body != "b1" {
		t.Fatalf("Rollback = %+v, %v", rb, err)
	}
	if n := len(w.History("d")); n != 4 {
		t.Fatalf("history len = %d, want 4", n)
	}
	if _, err := w.Rollback("d", 99, "a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rollback to missing version err = %v", err)
	}
}

func TestRun(t *testing.T) {
	if r := Run(io.Discard); len(r.Verdicts) == 0 {
		t.Fatal("no verdicts")
	}
}
