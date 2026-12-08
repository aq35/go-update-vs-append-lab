package booking

import (
	"testing"
	"time"
)

func TestNaiveAppendBooking_Overbooks(t *testing.T) {
	b := NewNaiveAppendBooking(1, 5*time.Millisecond)
	Rush(10, func(u string) error { return b.Reserve("S", u) })
	if n := len(b.Reservations()); n <= 1 {
		t.Fatalf("reservations = %d, want > 1 (overbooking should be reproduced)", n)
	}
}

func TestLockedRowUpdateBooking_ExactlyOneWinner(t *testing.T) {
	for name, reserve := range map[string]func(*LockedRowUpdateBooking) func(string) error{
		"optimistic":  func(b *LockedRowUpdateBooking) func(string) error { return b.ReserveOptimistic },
		"pessimistic": func(b *LockedRowUpdateBooking) func(string) error { return b.ReservePessimistic },
	} {
		t.Run(name, func(t *testing.T) {
			for i := 0; i < 20; i++ {
				b := NewLockedRowUpdateBooking("S", time.Millisecond)
				out := Rush(10, reserve(b))
				if len(out.Winners) != 1 {
					t.Fatalf("winners = %v, want exactly 1", out.Winners)
				}
				if s := b.Seat(); !s.IsReserved || s.ReservedBy != out.Winners[0] {
					t.Fatalf("seat = %+v, winner = %s", s, out.Winners[0])
				}
				if out.SoldOut+out.Conflict != 9 {
					t.Fatalf("rejected = %d, want 9", out.SoldOut+out.Conflict)
				}
			}
		})
	}
}
