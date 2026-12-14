package domain

import "errors"

// ウォレットを探す・操作するときのエラー（usecase や repository が返す）。
// Wallet 自身のルールが返すエラーは wallet.go に置いている
var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
	ErrSelfTransfer        = errors.New("cannot transfer to own wallet") // 自分の財布には送れない
)
