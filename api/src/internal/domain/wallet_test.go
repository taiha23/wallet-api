package domain

import (
	"errors"
	"testing"
)

func TestWallet_Deposit(t *testing.T) {
	tests := []struct {
		name    string
		balance int64
		amount  int64
		want    int64
		wantErr error
	}{
		{"1000円入金", 0, 1000, 1000, nil},
		{"0円はエラー", 500, 0, 500, ErrInvalidAmount},
		{"マイナスはエラー", 500, -100, 500, ErrInvalidAmount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &Wallet{Balance: tt.balance}
			err := w.Deposit(tt.amount)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if w.Balance != tt.want {
				t.Errorf("balance = %d, want %d", w.Balance, tt.want)
			}
		})
	}
}

func TestWallet_Withdraw(t *testing.T) {
	tests := []struct {
		name    string
		balance int64
		amount  int64
		want    int64
		wantErr error
	}{
		{"残高内で出金", 1000, 300, 700, nil},
		{"残高ちょうど", 1000, 1000, 0, nil},
		{"残高不足はエラー", 1000, 1001, 1000, ErrInsufficientBalance},
		{"0円はエラー", 1000, 0, 1000, ErrInvalidAmount},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &Wallet{Balance: tt.balance}
			err := w.Withdraw(tt.amount)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if w.Balance != tt.want {
				t.Errorf("balance = %d, want %d", w.Balance, tt.want)
			}
		})
	}
}
