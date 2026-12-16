package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/taiha23/wallet-api/internal/domain"
)

// 本物の DB で、キーの記録と検索を確かめる
func TestIdempotencyRepository(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	wallets := NewWalletRepository(pool)
	txs := NewTransactionRepository(pool)
	idem := NewIdempotencyRepository(pool)

	// 準備：ウォレットを2つ作り、取引明細を1行記録する
	from, err := wallets.Create(ctx, newOwner())
	if err != nil {
		t.Fatal(err)
	}
	to, err := wallets.Create(ctx, newOwner())
	if err != nil {
		t.Fatal(err)
	}
	tx := &domain.Transaction{Type: domain.TransactionTypeTransfer, FromWalletID: &from.ID, ToWalletID: to.ID, Amount: 300}
	if err := txs.Create(ctx, tx); err != nil {
		t.Fatal(err)
	}

	// まだ使っていないキーは nil（エラーではない）
	got, err := idem.Find(ctx, from.ID, "key-1")
	if err != nil || got != nil {
		t.Fatalf("記録前: got = %v, err = %v, want nil, nil", got, err)
	}

	// 記録すると、そのキーで取引が見つかる
	if err := idem.Create(ctx, from.ID, "key-1", tx.ID); err != nil {
		t.Fatal(err)
	}
	got, err = idem.Find(ctx, from.ID, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ID != tx.ID || got.ToWalletID != to.ID || got.Amount != 300 || got.Type != domain.TransactionTypeTransfer {
		t.Errorf("記録後: got = %+v, want 取引 %d（送り先 %d、300円、transfer）", got, tx.ID, to.ID)
	}

	// 同じウォレットで同じキーをもう一度記録すると「すでにある」
	if err := idem.Create(ctx, from.ID, "key-1", tx.ID); !errors.Is(err, domain.ErrIdempotencyKeyDuplicated) {
		t.Errorf("2回目の記録: err = %v, want %v", err, domain.ErrIdempotencyKeyDuplicated)
	}

	// 別のウォレットなら、同じキーでも別物（まだ使っていない）
	got, err = idem.Find(ctx, to.ID, "key-1")
	if err != nil || got != nil {
		t.Errorf("別のウォレット: got = %v, err = %v, want nil, nil", got, err)
	}
}
