package domain

import "errors"

// ウォレットを探す・操作するときのエラー（usecase や repository が返す）。
// ウォレット自身のルール（Deposit・Withdraw）が返すエラーは wallet.go にまとめている
var (
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
	ErrSelfTransfer        = errors.New("cannot transfer to own wallet") // 自分のウォレットには送れない

	// 二重送金の防止（Idempotency-Key）
	ErrIdempotencyKeyRequired   = errors.New("idempotency key is required")              // キーが付いていない
	ErrIdempotencyKeyMismatch   = errors.New("idempotency key reused with different body") // 同じキーで、送り先や金額が1回目と違う
	ErrIdempotencyKeyDuplicated = errors.New("idempotency key already recorded")          // 同時に届いた二重送金（usecase の中だけで使う）
)
