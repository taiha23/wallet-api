// Package repository は、usecase が DB を使うための窓口（インターフェース）をまとめたもの。
//   - WalletRepository：ウォレット（残高）の読み書き
//   - TransactionRepository：取引明細の記録
//   - IdempotencyRepository：二重送金を防ぐキーの読み書き
//   - Transactor：まとめて1つのトランザクションで実行する
// 本物（PostgreSQL）は infra/postgres にある
package repository

import (
	"context"

	"github.com/taiha23/wallet-api/internal/domain"
)

// WalletRepository は、ウォレットの読み書きの窓口。
// 見つからないときは domain.ErrWalletNotFound を返す
type WalletRepository interface {
	// Create は、ウォレットを作る。すでにあれば domain.ErrWalletAlreadyExists を返す
	Create(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByOwnerSub は、持ち主でウォレットを探す
	FindByOwnerSub(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByOwnerSubForUpdate は行ロックを取って読む。トランザクションの中で使う
	FindByOwnerSubForUpdate(ctx context.Context, ownerSub string) (*domain.Wallet, error)
	// FindByIDForUpdate はウォレットの ID で探し、行ロックを取って読む。送金で2つのウォレットをロックするときに使う
	FindByIDForUpdate(ctx context.Context, id int64) (*domain.Wallet, error)
	// UpdateBalance は、残高を保存する
	UpdateBalance(ctx context.Context, w *domain.Wallet) error
}

// TransactionRepository は、取引明細の記録の窓口
type TransactionRepository interface {
	// Create は、取引明細を1行記録する。記録したあと、t.ID に ID が入る
	Create(ctx context.Context, t *domain.Transaction) error
}

// IdempotencyRepository は、二重送金を防ぐキー（Idempotency-Key）の読み書きの窓口
type IdempotencyRepository interface {
	// Find は、そのウォレットでそのキーを使った取引を返す。まだ使っていなければ nil を返す（エラーではない）
	Find(ctx context.Context, walletID int64, key string) (*domain.Transaction, error)
	// Create は、キーと取引を結び付けて記録する。同じキーがすでにあれば domain.ErrIdempotencyKeyDuplicated を返す
	Create(ctx context.Context, walletID int64, key string, transactionID int64) error
}

// Transactor は fn を1つのDBトランザクションで実行する。
// fn がエラーを返したらロールバックする
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
