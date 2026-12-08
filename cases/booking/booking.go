// Package booking はユースケース3「ライブ座席予約」を扱う。
//
// 「残り1席」のような “現在の状態に対する不変条件（定員を超えない）” を
// 守らなければならないデータでは、追記型の甘い設計はオーバーブッキングを起こし、
// 座席行を直接更新＋ロック制御する設計が確実に1人だけを通す。
package booking

import (
	"errors"
	"sync"
	"time"
)

var (
	// ErrSoldOut は満席（既に予約済み）を表す。
	ErrSoldOut = errors.New("booking: sold out")
	// ErrConflict は楽観ロックの競合（読み取り後に他者が更新した）を表す。
	ErrConflict = errors.New("booking: optimistic lock conflict")
)

// ---------------------------------------------------------------------------
// NaiveAppendBooking: 「数えて、空いていれば追記」する甘い追記設計
// ---------------------------------------------------------------------------

// Reservation は予約履歴の1行。
type Reservation struct {
	SeatID string
	UserID string
	At     time.Time
}

// NaiveAppendBooking は予約履歴に追記するだけの設計。
//
// 個々の読み取り・追記はスライスを壊さないよう mu で守っているが（＝DBの1文ずつは原子的）、
// 「件数を数える → 空きがあれば追記する」という一連の判断はトランザクションで守られていない。
//
//	SELECT COUNT(*) FROM reservations WHERE seat_id = ?;  -- 0件だ！
//	-- (この間に他の人も同じく 0件 を見ている)
//	INSERT INTO reservations (seat_id, user_id) VALUES (?, ?);
type NaiveAppendBooking struct {
	mu           sync.Mutex
	capacity     int
	reservations []Reservation
	Latency      time.Duration // 判断から書き込みまでの処理時間（アプリ処理・DB往復）
}

// NewNaiveAppendBooking は定員 capacity の座席を返す。
func NewNaiveAppendBooking(capacity int, latency time.Duration) *NaiveAppendBooking {
	return &NaiveAppendBooking{capacity: capacity, Latency: latency}
}

func (b *NaiveAppendBooking) count(seatID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := 0
	for _, r := range b.reservations {
		if r.SeatID == seatID {
			n++
		}
	}
	return n
}

// Reserve は「現在の予約数を数えて、空きがあれば追記」する。
func (b *NaiveAppendBooking) Reserve(seatID, userID string) error {
	if b.count(seatID) >= b.capacity { // ① チェック
		return ErrSoldOut
	}
	time.Sleep(b.Latency) // ② 決済確認などの処理時間。この隙に他者も①を通過する
	b.mu.Lock()           // ③ 追記
	b.reservations = append(b.reservations, Reservation{SeatID: seatID, UserID: userID, At: time.Now()})
	b.mu.Unlock()
	return nil
}

// Reservations は予約履歴のコピーを返す。
func (b *NaiveAppendBooking) Reservations() []Reservation {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]Reservation(nil), b.reservations...)
}

// ---------------------------------------------------------------------------
// LockedRowUpdateBooking: 座席行を直接更新＋ロック制御
// ---------------------------------------------------------------------------

// Seat は座席行。状態（IsReserved）を1行で持ち、更新で書き換える。
type Seat struct {
	ID         string
	IsReserved bool
	ReservedBy string
	Version    int // 楽観ロック用のバージョン
}

// LockedRowUpdateBooking は座席行の IsReserved を直接更新する設計。
type LockedRowUpdateBooking struct {
	mu      sync.Mutex // 行ロックに相当
	seat    Seat
	Latency time.Duration
}

// NewLockedRowUpdateBooking は空席の座席行を返す。
func NewLockedRowUpdateBooking(seatID string, latency time.Duration) *LockedRowUpdateBooking {
	return &LockedRowUpdateBooking{seat: Seat{ID: seatID}, Latency: latency}
}

// Seat は座席行の現在値を返す（SELECT）。
func (b *LockedRowUpdateBooking) Seat() Seat {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seat
}

// ReserveOptimistic は楽観ロックで予約する。
//
//	SELECT is_reserved, version FROM seats WHERE id = ?;
//	UPDATE seats SET is_reserved = TRUE, reserved_by = ?, version = version + 1
//	 WHERE id = ? AND version = ?;   -- 影響行数 0 なら他者に先を越された
//
// ロックを握ったまま待たないので、読み取りが多く競合が少ない場面に向く。
func (b *LockedRowUpdateBooking) ReserveOptimistic(userID string) error {
	read := b.Seat()
	if read.IsReserved {
		return ErrSoldOut
	}
	time.Sleep(b.Latency) // NaiveAppendBooking と同じ処理時間を挟む

	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seat.Version != read.Version {
		return ErrConflict
	}
	b.seat.IsReserved = true
	b.seat.ReservedBy = userID
	b.seat.Version++
	return nil
}

// ReservePessimistic は排他ロックで予約する。
//
//	BEGIN;
//	SELECT ... FROM seats WHERE id = ? FOR UPDATE;  -- 他者はここで待たされる
//	UPDATE seats SET is_reserved = TRUE, reserved_by = ? WHERE id = ?;
//	COMMIT;
//
// 判断から更新までを1つのクリティカルセクションで行うので、競合が激しくても確実。
func (b *LockedRowUpdateBooking) ReservePessimistic(userID string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.seat.IsReserved {
		return ErrSoldOut
	}
	time.Sleep(b.Latency)
	b.seat.IsReserved = true
	b.seat.ReservedBy = userID
	b.seat.Version++
	return nil
}
