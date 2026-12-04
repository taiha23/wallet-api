package repository

import (
	"context"

	"github.com/taiha/wallet-api/internal/domain"
)

// WalletRepository はウォレットの読み書きの窓口。
// 見つからないときは domain.ErrWalletNotFound を返す
type WalletRepository interface {
	Create(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	FindByOwnerSub(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByOwnerSubForUpdate は行ロックを取って読む。トランザクションの中で使う
	FindByOwnerSubForUpdate(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	UpdateBalance(ctx context.Context, w *domain.Wallet) error
}

// TransactionRepository は取引履歴の書き込みの窓口
type TransactionRepository interface {
	Create(ctx context.Context, t *domain.Transaction) error
}

// Transactor は fn を1つのDBトランザクションで実行する。
// fn がエラーを返したらロールバックする
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
