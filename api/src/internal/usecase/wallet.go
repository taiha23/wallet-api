package usecase

import (
	"context"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/repository"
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

// Transfer は、自分の財布から toWalletID の財布へ amount 円送る。
// 2つの残高の更新と取引明細の記録を、1つのトランザクションで行う
func (u *WalletUsecase) Transfer(ctx context.Context, ownerSub string, toWalletID int64, amount int64) (*domain.Wallet, error) {
	var result *domain.Wallet
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		// ① 自分の財布の ID を知る（ここではまだロックしない）
		me, err := u.wallets.FindByOwnerSub(ctx, ownerSub)
		if err != nil {
			return err
		}
		if me.ID == toWalletID {
			return domain.ErrSelfTransfer
		}

		// ② 2つの財布を、ID の小さい順にロックして読む。
		//    順番を決めておかないと、A→B と B→A が同時に来たとき、
		//    お互いが相手のロックを待ち続けて止まる（デッドロック）
		firstID, secondID := me.ID, toWalletID
		if firstID > secondID {
			firstID, secondID = secondID, firstID // 入れ替え
		}
		first, err := u.wallets.FindByIDForUpdate(ctx, firstID)
		if err != nil {
			return err
		}
		second, err := u.wallets.FindByIDForUpdate(ctx, secondID)
		if err != nil {
			return err
		}
		// ロックした2つのうち、どちらが送る側かを決め直す
		from, to := first, second
		if from.ID != me.ID {
			from, to = second, first
		}

		// ③ お金のルール（domain）：送る側を減らし、受け取る側を増やす
		if err := from.Withdraw(amount); err != nil { // 0円以下・残高不足はここでエラー
			return err
		}
		if err := to.Deposit(amount); err != nil {
			return err
		}

		// ④ 2つの残高を保存する
		if err := u.wallets.UpdateBalance(ctx, from); err != nil {
			return err
		}
		if err := u.wallets.UpdateBalance(ctx, to); err != nil {
			return err
		}

		// ⑤ 取引明細を1行残す
		if err := u.txs.Create(ctx, &domain.Transaction{
			Type:         domain.TransactionTypeTransfer,
			FromWalletID: &from.ID, // FromWalletID はポインタ型（チャージのときは nil）なので & を付ける
			ToWalletID:   to.ID,
			Amount:       amount,
		}); err != nil {
			return err
		}
		result = from
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
