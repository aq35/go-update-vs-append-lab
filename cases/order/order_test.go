package order

import (
	"io"
	"testing"
	"time"
)

func TestPriceChange_RefOrderDriftsSnapshotStays(t *testing.T) {
	c := NewCatalog()
	s := NewStore()
	c.Upsert(Product{ID: "P", Name: "T", UnitPrice: 1000})
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	ref := s.PlaceRefOrder("R", "P", 1, at)
	snap, err := s.PlaceSnapshotOrder("S", c, "P", 1, at)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.UpdatePrice("P", 1500); err != nil {
		t.Fatal(err)
	}

	if got, _ := ref.Total(c); got != 1500 {
		t.Fatalf("RefOrder total = %d, want 1500 (drifted)", got)
	}
	if got := snap.Total(); got != 1000 {
		t.Fatalf("SnapshotOrder total = %d, want 1000", got)
	}
}

func TestUpdatePrice_NotFound(t *testing.T) {
	if err := NewCatalog().UpdatePrice("X", 1); err != ErrProductNotFound {
		t.Fatalf("err = %v", err)
	}
}

func TestRun(t *testing.T) {
	if r := Run(io.Discard); len(r.Verdicts) == 0 {
		t.Fatal("no verdicts")
	}
}
