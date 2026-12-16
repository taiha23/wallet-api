package domain

import "errors"

// ウォレットを探す・操作するときのエラー（usecase や repository が返す）。
// Wallet 自身のルールが返すエラーは wallet.go に置いている
var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
	ErrSelfTransfer        = errors.New("cannot transfer to own wallet") // 自分の財布には送れない

	// 二重送金の防止（Idempotency-Key）
	ErrIdempotencyKeyRequired   = errors.New("idempotency key is required")              // キーが付いていない
	ErrIdempotencyKeyMismatch   = errors.New("idempotency key reused with different body") // 同じキーで、送り先や金額が前回と違う
	ErrIdempotencyKeyDuplicated = errors.New("idempotency key already recorded")          // 同時に届いた同じキーの、後のほう（usecase の中だけで使う）
)
