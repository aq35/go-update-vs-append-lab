package order

import (
	"errors"
	"sync"
)

// ErrProductNotFound は商品がマスタに存在しないことを表す。
var ErrProductNotFound = errors.New("order: product not found")

// Product は商品マスタの1行。管理画面から上書き更新される（Mutable）。
type Product struct {
	ID        string
	Name      string
	UnitPrice int
}

// Catalog はインメモリの商品マスタ。
type Catalog struct {
	mu       sync.RWMutex
	products map[string]Product
}

// NewCatalog は空の商品マスタを返す。
func NewCatalog() *Catalog {
	return &Catalog{products: map[string]Product{}}
}

// Upsert は商品を登録または上書きする。
func (c *Catalog) Upsert(p Product) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.products[p.ID] = p
}

// UpdatePrice は商品価格を上書き更新する（UPDATE products SET unit_price = ?）。
func (c *Catalog) UpdatePrice(id string, price int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.products[id]
	if !ok {
		return ErrProductNotFound
	}
	p.UnitPrice = price
	c.products[id] = p
	return nil
}

// Get は商品の現在値を返す。
func (c *Catalog) Get(id string) (Product, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.products[id]
	if !ok {
		return Product{}, ErrProductNotFound
	}
	return p, nil
}
