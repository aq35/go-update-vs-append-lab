package order

import (
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// RefOrder: マスタ参照型
// ---------------------------------------------------------------------------

// RefOrder は注文に ProductID と Quantity だけを持つ設計。
// 商品名・金額は表示や請求のたびに商品マスタを JOIN して求める。
type RefOrder struct {
	ID        string
	ProductID string
	Quantity  int
	OrderedAt time.Time
}

// Total は「いま」の商品マスタを参照して請求金額を計算する。
// マスタが変われば過去の注文の金額も変わってしまう。
func (o RefOrder) Total(c *Catalog) (int, error) {
	p, err := c.Get(o.ProductID)
	if err != nil {
		return 0, err
	}
	return p.UnitPrice * o.Quantity, nil
}

// ProductName は「いま」の商品マスタから商品名を引く。
func (o RefOrder) ProductName(c *Catalog) (string, error) {
	p, err := c.Get(o.ProductID)
	if err != nil {
		return "", err
	}
	return p.Name, nil
}

// ---------------------------------------------------------------------------
// SnapshotOrder: スナップショット型
// ---------------------------------------------------------------------------

// SnapshotLine は注文確定時点の商品情報をコピーして保持する注文行。
// ProductID はトレーサビリティのために残すが、金額計算には使わない。
type SnapshotLine struct {
	ProductID   string
	ProductName string // 確定時点の商品名
	UnitPrice   int    // 確定時点の単価
	Quantity    int
}

// Subtotal は行小計。
func (l SnapshotLine) Subtotal() int { return l.UnitPrice * l.Quantity }

// SnapshotOrder は確定時に商品名・単価を注文行へコピー保存する設計。
type SnapshotOrder struct {
	ID        string
	Lines     []SnapshotLine
	OrderedAt time.Time
}

// Total は注文行に保存された値だけで請求金額を計算する。マスタには触れない。
func (o SnapshotOrder) Total() int {
	sum := 0
	for _, l := range o.Lines {
		sum += l.Subtotal()
	}
	return sum
}

// ---------------------------------------------------------------------------
// リポジトリ（インメモリ）
// ---------------------------------------------------------------------------

// Store は注文のインメモリ保存先。注文は追記のみで更新しない。
type Store struct {
	mu        sync.RWMutex
	refs      map[string]RefOrder
	snapshots map[string]SnapshotOrder
}

// NewStore は空の Store を返す。
func NewStore() *Store {
	return &Store{refs: map[string]RefOrder{}, snapshots: map[string]SnapshotOrder{}}
}

// PlaceRefOrder はマスタ参照型の注文を確定する。
func (s *Store) PlaceRefOrder(id, productID string, qty int, at time.Time) RefOrder {
	o := RefOrder{ID: id, ProductID: productID, Quantity: qty, OrderedAt: at}
	s.mu.Lock()
	s.refs[id] = o
	s.mu.Unlock()
	return o
}

// PlaceSnapshotOrder はスナップショット型の注文を確定する。
// 確定の瞬間にマスタを読み、その値を注文行へコピーする。
func (s *Store) PlaceSnapshotOrder(id string, c *Catalog, productID string, qty int, at time.Time) (SnapshotOrder, error) {
	p, err := c.Get(productID)
	if err != nil {
		return SnapshotOrder{}, err
	}
	o := SnapshotOrder{
		ID:        id,
		OrderedAt: at,
		Lines: []SnapshotLine{{
			ProductID:   p.ID,
			ProductName: p.Name,
			UnitPrice:   p.UnitPrice,
			Quantity:    qty,
		}},
	}
	s.mu.Lock()
	s.snapshots[id] = o
	s.mu.Unlock()
	return o, nil
}

// RefOrder は ID でマスタ参照型の注文を取得する。
func (s *Store) RefOrder(id string) (RefOrder, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.refs[id]
	return o, ok
}

// SnapshotOrder は ID でスナップショット型の注文を取得する。
func (s *Store) SnapshotOrder(id string) (SnapshotOrder, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.snapshots[id]
	return o, ok
}
