package domain

import "time"

type TransactionType string

const (
	TransactionTypeCharge   TransactionType = "charge"
	TransactionTypeTransfer TransactionType = "transfer"
)

// Transaction は残高が動いた記録。チャージは FromWalletID が nil
type Transaction struct {
	ID           int64
	Type         TransactionType
	FromWalletID *int64
	ToWalletID   int64
	Amount       int64
	CreatedAt    time.Time
}
