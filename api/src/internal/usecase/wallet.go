package usecase

import (
	"context"
	"errors"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/repository"
)

// MaxChargeAmount は1回のチャージ上限（円）
const MaxChargeAmount int64 = 100_000

// WalletUsecase は、このアプリでできること（ウォレットの操作）の手順をまとめたもの。
//   - CreateWallet：ウォレットを作る（1人1つまで）
//   - GetWallet：残高照会
//   - Charge：チャージ
//   - Transfer：送金（二重送金の防止つき）
type WalletUsecase struct {
	wallets repository.WalletRepository
	txs     repository.TransactionRepository
	tx      repository.Transactor
	idem    repository.IdempotencyRepository
}

func NewWalletUsecase(
	wallets repository.WalletRepository,
	txs repository.TransactionRepository,
	tx repository.Transactor,
	idem repository.IdempotencyRepository,
) *WalletUsecase {
	return &WalletUsecase{wallets: wallets, txs: txs, tx: tx, idem: idem}
}

// CreateWallet は、ウォレットを作る。1人1つまで
func (u *WalletUsecase) CreateWallet(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return u.wallets.Create(ctx, ownerSub)
}

// GetWallet は、残高照会
func (u *WalletUsecase) GetWallet(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return u.wallets.FindByOwnerSub(ctx, ownerSub)
}

// Charge は、チャージ。残高を増やし、取引を記録する。両方を1つのトランザクションで行う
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

// Transfer は、送金。自分のウォレットから toWalletID のウォレットへ amount 円送る。
// 2つの残高の更新と取引明細の記録を、1つのトランザクションで行う。
// 同じ key（Idempotency-Key）での2回目以降の送金は二重送金とみなし、送金せずに1回目の結果（今の自分のウォレット）を返す
func (u *WalletUsecase) Transfer(ctx context.Context, ownerSub string, toWalletID int64, amount int64, key string) (*domain.Wallet, error) {
	if key == "" {
		return nil, domain.ErrIdempotencyKeyRequired
	}
	result, err := u.transfer(ctx, ownerSub, toWalletID, amount, key)
	if errors.Is(err, domain.ErrIdempotencyKeyDuplicated) {
		// 二重送金なので、1回目の結果を返す
		return u.replay(ctx, ownerSub, toWalletID, amount, key)
	}
	return result, err
}

// transfer は、Transfer の本体（トランザクションの中の手順）
func (u *WalletUsecase) transfer(ctx context.Context, ownerSub string, toWalletID int64, amount int64, key string) (*domain.Wallet, error) {
	var result *domain.Wallet
	err := u.tx.WithinTx(ctx, func(ctx context.Context) error {
		// ① 自分のウォレットの ID を知る（ここではまだロックしない）
		me, err := u.wallets.FindByOwnerSub(ctx, ownerSub)
		if err != nil {
			return err
		}
		if me.ID == toWalletID {
			return domain.ErrSelfTransfer
		}

		// ② 2つのウォレットを、ID の小さい順にロックして読む。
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

		// ③ 二重送金なら、送金せずに1回目の結果を返す。
		//    ロックのあとに調べるので、同じキーの2回目は、1回目が終わるのを待ってから調べることになる
		prev, err := u.idem.Find(ctx, from.ID, key)
		if err != nil {
			return err
		}
		if prev != nil {
			if prev.ToWalletID != toWalletID || prev.Amount != amount {
				return domain.ErrIdempotencyKeyMismatch // 同じキーで中身が違う（キーの使い回しの間違い）
			}
			result = from // 何も変えずに、今の自分のウォレットを返す
			return nil
		}

		// ④ お金のルール（domain）：送る側を減らし、受け取る側を増やす
		if err := from.Withdraw(amount); err != nil { // 0円以下・残高不足はここでエラー
			return err
		}
		if err := to.Deposit(amount); err != nil {
			return err
		}

		// ⑤ 2つの残高を保存する
		if err := u.wallets.UpdateBalance(ctx, from); err != nil {
			return err
		}
		if err := u.wallets.UpdateBalance(ctx, to); err != nil {
			return err
		}

		// ⑥ 取引明細を1行残す
		t := &domain.Transaction{
			Type:         domain.TransactionTypeTransfer,
			FromWalletID: &from.ID, // FromWalletID はポインタ型（チャージのときは nil）なので & を付ける
			ToWalletID:   to.ID,
			Amount:       amount,
		}
		if err := u.txs.Create(ctx, t); err != nil { // 書いたあと、t.ID に取引の ID が入る
			return err
		}

		// ⑦ キーと取引を結び付けて記録する。二重送金なら、ここでエラーになり、①〜⑥は取り消される
		if err := u.idem.Create(ctx, from.ID, key, t.ID); err != nil {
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

// replay は、二重送金のときに1回目の結果（今の自分のウォレット）を返す
func (u *WalletUsecase) replay(ctx context.Context, ownerSub string, toWalletID int64, amount int64, key string) (*domain.Wallet, error) {
	me, err := u.wallets.FindByOwnerSub(ctx, ownerSub)
	if err != nil {
		return nil, err
	}
	prev, err := u.idem.Find(ctx, me.ID, key)
	if err != nil {
		return nil, err
	}
	if prev == nil { // 記録があるはずなのに見つからない（通常は起きない）
		return nil, domain.ErrIdempotencyKeyDuplicated
	}
	if prev.ToWalletID != toWalletID || prev.Amount != amount {
		return nil, domain.ErrIdempotencyKeyMismatch
	}
	return me, nil
}
