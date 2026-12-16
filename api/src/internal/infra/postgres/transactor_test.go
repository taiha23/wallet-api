package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/taiha23/wallet-api/internal/domain"
)

// newOwner は、テストごとにちがう人の名前を作る（前回のテストのデータが DB に残っているため）
func newOwner() string {
	return fmt.Sprintf("test-%d", time.Now().UnixNano())
}

// COMMIT：WithinTx の中でした更新と記録が、終わったあと DB に残っている。
// FindByOwnerSubForUpdate と TransactionRepository.Create もここで確かめる
func TestTransactor_Commit(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	wallets := NewWalletRepository(pool)
	txs := NewTransactionRepository(pool)
	tr := NewTransactor(pool)

	owner := newOwner()
	if _, err := wallets.Create(ctx, owner); err != nil {
		t.Fatal(err)
	}

	var txID int64
	err := tr.WithinTx(ctx, func(ctx context.Context) error {
		w, err := wallets.FindByOwnerSubForUpdate(ctx, owner) // ロックして読む
		if err != nil {
			return err
		}
		w.Balance = 1000
		if err := wallets.UpdateBalance(ctx, w); err != nil { // 残高を保存
			return err
		}
		tx := &domain.Transaction{Type: domain.TransactionTypeCharge, ToWalletID: w.ID, Amount: 1000}
		if err := txs.Create(ctx, tx); err != nil { // 取引明細を記録
			return err
		}
		txID = tx.ID // RETURNING で振られた ID を外に持ち出す
		return nil
	})
	if err != nil {
		t.Fatalf("WithinTx: err = %v", err)
	}

	// 残高が残っている
	got, err := wallets.FindByOwnerSub(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance != 1000 {
		t.Errorf("残高 = %d, want 1000", got.Balance)
	}
	// 取引明細が残っている（DB を直接数える）
	var n int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM transactions WHERE id = $1`, txID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("取引明細の件数 = %d, want 1", n)
	}
}

// テストでわざと返すエラー
var errTest = errors.New("テスト用のエラー")

// ROLLBACK：WithinTx の中で更新したあとにエラーを返すと、更新が取り消される
func TestTransactor_Rollback(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	wallets := NewWalletRepository(pool)
	tr := NewTransactor(pool)

	owner := newOwner()
	if _, err := wallets.Create(ctx, owner); err != nil { // 残高0で作る
		t.Fatal(err)
	}

	err := tr.WithinTx(ctx, func(ctx context.Context) error {
		w, err := wallets.FindByOwnerSubForUpdate(ctx, owner)
		if err != nil {
			return err
		}
		w.Balance = 1000
		if err := wallets.UpdateBalance(ctx, w); err != nil {
			return err
		}
		return errTest // 更新したあとで、わざと失敗させる
	})
	// 返ってきたエラーは、中で返したものそのまま
	if !errors.Is(err, errTest) {
		t.Fatalf("WithinTx: err = %v, want %v", err, errTest)
	}

	// 残高は0のまま（1000 の更新が取り消された）
	got, err := wallets.FindByOwnerSub(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance != 0 {
		t.Errorf("残高 = %d, want 0（ロールバックされていない）", got.Balance)
	}
}

// FOR UPDATE をトランザクションの外で呼んでも、エラーにならず読める。いない人は「見つからない」
// （ロックが本当に効くかは、同時に動かす必要があるので、ステップ8の送金で確かめる）
func TestWalletRepository_FindByOwnerSubForUpdate(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	wallets := NewWalletRepository(pool)

	owner := newOwner()
	if _, err := wallets.Create(ctx, owner); err != nil {
		t.Fatal(err)
	}

	w, err := wallets.FindByOwnerSubForUpdate(ctx, owner)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if w.OwnerSub != owner {
		t.Errorf("OwnerSub = %s, want %s", w.OwnerSub, owner)
	}

	if _, err := wallets.FindByOwnerSubForUpdate(ctx, "nobody-"+owner); !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("存在しない人: err = %v, want %v", err, domain.ErrWalletNotFound)
	}
}

// DB が使えない（接続を閉じた）とき、DB のエラーをそのまま返す。
// 「見つからない」「すでにある」と取り違えないことを確かめる（wallet_repository.go 42・74行目、db.go 49行目）
func TestClosedPool(t *testing.T) {
	pool := newTestPool(t)
	pool.Close() // 先に接続を閉じて、DB が使えない状態を作る
	ctx := context.Background()
	wallets := NewWalletRepository(pool)

	_, err := wallets.Create(ctx, newOwner())
	if err == nil || errors.Is(err, domain.ErrWalletAlreadyExists) {
		t.Errorf("Create: err = %v, want DB のエラー", err)
	}

	_, err = wallets.FindByOwnerSub(ctx, newOwner())
	if err == nil || errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("FindByOwnerSub: err = %v, want DB のエラー", err)
	}

	called := false
	err = NewTransactor(pool).WithinTx(ctx, func(ctx context.Context) error {
		called = true
		return nil
	})
	if err == nil {
		t.Error("WithinTx: err = nil, want DB のエラー（BEGIN できない）")
	}
	if called {
		t.Error("BEGIN できないのに、渡した処理が実行された")
	}

	idem := NewIdempotencyRepository(pool)
	if _, err := idem.Find(ctx, 1, "key"); err == nil {
		t.Error("IdempotencyRepository.Find: err = nil, want DB のエラー")
	}
	if err := idem.Create(ctx, 1, "key", 1); err == nil || errors.Is(err, domain.ErrIdempotencyKeyDuplicated) {
		t.Errorf("IdempotencyRepository.Create: err = %v, want DB のエラー", err)
	}
}
