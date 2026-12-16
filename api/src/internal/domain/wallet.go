package domain

import "errors"

// ウォレット自身のルール（Deposit・Withdraw）が返すエラー。
// ウォレットを探す・操作するときのエラーは errors.go にまとめている
var (
	ErrInvalidAmount       = errors.New("invalid amount")
	ErrInsufficientBalance = errors.New("insufficient balance")
)

// Wallet は1ユーザーのウォレット。OwnerSub は Keycloak のユーザーID
type Wallet struct {
	ID       int64
	OwnerSub string
	Balance  int64
}

// Deposit は残高を増やす。金額は1円以上
func (w *Wallet) Deposit(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	w.Balance += amount
	return nil
}

// Withdraw は残高を減らす。残高を超える金額はエラー
func (w *Wallet) Withdraw(amount int64) error {
	if amount <= 0 {
		return ErrInvalidAmount
	}
	if w.Balance < amount {
		return ErrInsufficientBalance
	}
	w.Balance -= amount
	return nil
}
