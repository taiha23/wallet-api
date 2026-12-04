package usecase

import (
	"context"

	"github.com/taiha/wallet-api/internal/domain"
	"github.com/taiha/wallet-api/internal/repository"
)

// MaxChargeAmount は1回のチャージ上限（円）
const MaxChargeAmount int64 = 100_000

type WalletUsecase struct {
	wallets repository.WalletRepository
	txs     repository.TransactionRepository
	tx      repository.Transactor
}

func NewWalletUsecase(
	wallets repository.WalletRepository,
	txs repository.TransactionRepository,
	tx repository.Transactor,
) *WalletUsecase {
	return &WalletUsecase{wallets: wallets, txs: txs, tx: tx}
}

// CreateWallet は本人のウォレットを作る。1人1つまで
func (u *WalletUsecase) CreateWallet(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return u.wallets.Create(ctx, ownerSub)
}

// GetWallet は本人のウォレット（残高）を返す
func (u *WalletUsecase) GetWallet(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return u.wallets.FindByOwnerSub(ctx, ownerSub)
}

// Charge は残高を増やし、取引を記録する。両方を1つのトランザクションで行う
func (u *WalletUsecase) Charge(ctx context.Context, ownerSub string, amount int64) (*domain.Wallet, error) {
	if amount > MaxChargeAmount {
		return nil, domain.ErrInvalidAmount
	}

	var result *domain.Wallet
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		w, err := u.wallets.FindByOwnerSubForUpdate(ctx, ownerSub)
		if err != nil {
			return err
		}
		if err := w.Deposit(amount); err != nil {
			return err
		}
		if err := u.wallets.UpdateBalance(ctx, w); err != nil {
			return err
		}
		if err := u.txs.Create(ctx, &domain.Transaction{
			Type:       domain.TransactionTypeCharge,
			ToWalletID: w.ID,
			Amount:     amount,
		}); err != nil {
			return err
		}
		result = w
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
