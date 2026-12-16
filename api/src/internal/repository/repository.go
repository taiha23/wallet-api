package repository

import (
	"context"

	"github.com/taiha23/wallet-api/internal/domain"
)

// WalletRepository はウォレットの読み書きの窓口。
// 見つからないときは domain.ErrWalletNotFound を返す
type WalletRepository interface {
	Create(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	FindByOwnerSub(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByOwnerSubForUpdate は行ロックを取って読む。トランザクションの中で使う
	FindByOwnerSubForUpdate(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByIDForUpdate は財布の ID で探し、行ロックを取って読む。送金で2つの財布をロックするときに使う
	FindByIDForUpdate(ctx context.Context, id int64) (*domain.Wallet, error)
	UpdateBalance(ctx context.Context, w *domain.Wallet) error
}

// TransactionRepository は取引履歴の書き込みの窓口
type TransactionRepository interface {
	Create(ctx context.Context, t *domain.Transaction) error
}

// IdempotencyRepository は、二重送金を防ぐキー（Idempotency-Key）の読み書きの窓口
type IdempotencyRepository interface {
	// Find は、その財布でそのキーを使った取引を返す。まだ使っていなければ nil を返す（エラーではない）
	Find(ctx context.Context, walletID int64, key string) (*domain.Transaction, error)
	// Create は、キーと取引を結び付けて記録する。同じキーがすでにあれば domain.ErrIdempotencyKeyDuplicated を返す
	Create(ctx context.Context, walletID int64, key string, transactionID int64) error
}

// Transactor は fn を1つのDBトランザクションで実行する。
// fn がエラーを返したらロールバックする
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
