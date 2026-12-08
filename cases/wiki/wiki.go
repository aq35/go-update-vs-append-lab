// Package wiki はユースケース4「社内Wikiの編集」を扱う。
//
// 読み取りが圧倒的に多く、書き込みはたまに起きるドキュメントは、
//   - 表示用には「最新だけを持つ1行（CurrentDoc）」を上書き更新し、
//   - 監査・差分・ロールバック用には「版ごとの履歴（DocRevisions）」を追記する
//
// ハイブリッド設計が両方の利点を取れる。
package wiki

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	// ErrNotFound はドキュメントまたは版が存在しないことを表す。
	ErrNotFound = errors.New("wiki: not found")
	// ErrStaleVersion は編集開始時の版が既に古い（他者が先に保存した）ことを表す。
	ErrStaleVersion = errors.New("wiki: stale base version")
)

// CurrentDoc は最新版だけを保持する1行（上書き更新・高速表示用）。
type CurrentDoc struct {
	DocID     string
	Title     string
	Body      string
	Version   int
	UpdatedBy string
	UpdatedAt time.Time
}

// DocRevision は履歴テーブルの1行（追記のみ・不変）。
type DocRevision struct {
	DocID    string
	Version  int
	Title    string
	Body     string
	Editor   string
	EditedAt time.Time
	Comment  string
}

// Wiki は CurrentDoc テーブルと DocRevisions テーブルを持つハイブリッドストア。
// 書き込みは両テーブルを1つのクリティカルセクション（＝トランザクション）で更新する。
type Wiki struct {
	mu        sync.RWMutex
	current   map[string]CurrentDoc // PRIMARY KEY (doc_id)
	revisions []DocRevision         // 全ドキュメントの履歴を追記していく1テーブル
	now       func() time.Time
}

// New は空の Wiki を返す。
func New(now func() time.Time) *Wiki {
	if now == nil {
		now = time.Now
	}
	return &Wiki{current: map[string]CurrentDoc{}, now: now}
}

// Save はドキュメントを保存する。baseVersion は編集を始めたときの版（新規作成は 0）。
// 他者が先に保存していたら ErrStaleVersion を返し、後勝ちの上書き消失を防ぐ。
func (w *Wiki) Save(docID string, baseVersion int, title, body, editor, comment string) (CurrentDoc, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.saveLocked(docID, baseVersion, title, body, editor, comment)
}

func (w *Wiki) saveLocked(docID string, baseVersion int, title, body, editor, comment string) (CurrentDoc, error) {
	cur := w.current[docID] // 新規なら Version 0
	if cur.Version != baseVersion {
		return CurrentDoc{}, fmt.Errorf("%w: base=%d current=%d", ErrStaleVersion, baseVersion, cur.Version)
	}
	at := w.now()
	next := CurrentDoc{DocID: docID, Title: title, Body: body, Version: cur.Version + 1, UpdatedBy: editor, UpdatedAt: at}

	// INSERT INTO doc_revisions ...   （追記：過去は書き換えない）
	w.revisions = append(w.revisions, DocRevision{
		DocID: docID, Version: next.Version, Title: title, Body: body,
		Editor: editor, EditedAt: at, Comment: comment,
	})
	// UPDATE current_docs SET ... WHERE doc_id = ?   （上書き：表示用は常に最新1行）
	w.current[docID] = next
	return next, nil
}

// Get は最新版を返す。主キー1件の参照なので履歴が何万行あっても O(1)。
func (w *Wiki) Get(docID string) (CurrentDoc, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	d, ok := w.current[docID]
	if !ok {
		return CurrentDoc{}, ErrNotFound
	}
	return d, nil
}

// LatestFromRevisions は CurrentDoc を使わず、履歴テーブルだけから最新版を求める
// （＝純粋な追記型だった場合の読み取り）。比較用。走査した行数も返す。
func (w *Wiki) LatestFromRevisions(docID string) (DocRevision, int, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var (
		best  DocRevision
		found bool
	)
	for _, r := range w.revisions {
		if r.DocID == docID && (!found || r.Version > best.Version) {
			best, found = r, true
		}
	}
	if !found {
		return DocRevision{}, len(w.revisions), ErrNotFound
	}
	return best, len(w.revisions), nil
}

// History はドキュメントの全版を古い順に返す。
func (w *Wiki) History(docID string) []DocRevision {
	w.mu.RLock()
	defer w.mu.RUnlock()
	var out []DocRevision
	for _, r := range w.revisions {
		if r.DocID == docID {
			out = append(out, r)
		}
	}
	return out
}

// Revision は指定版を返す。
func (w *Wiki) Revision(docID string, version int) (DocRevision, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	for _, r := range w.revisions {
		if r.DocID == docID && r.Version == version {
			return r, nil
		}
	}
	return DocRevision{}, ErrNotFound
}

// Rollback は指定版の内容で「新しい版」を作る。
// 履歴を巻き戻して消すのではなく、ロールバックという編集を1件追記する。
func (w *Wiki) Rollback(docID string, toVersion int, editor string) (CurrentDoc, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	cur, ok := w.current[docID]
	if !ok {
		return CurrentDoc{}, ErrNotFound
	}
	var target *DocRevision
	for i := range w.revisions {
		if r := &w.revisions[i]; r.DocID == docID && r.Version == toVersion {
			target = r
			break
		}
	}
	if target == nil {
		return CurrentDoc{}, ErrNotFound
	}
	return w.saveLocked(docID, cur.Version, target.Title, target.Body, editor,
		fmt.Sprintf("v%d へロールバック", toVersion))
}
