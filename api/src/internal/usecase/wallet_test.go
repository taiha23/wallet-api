package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/taiha/wallet-api/internal/domain"
)

// ---- テスト用の偽物（DBの代わりに map で持つ） ----
// usecase の手順を、DB なしで速く確かめるために使う。
// DB を使った確認は infra/postgres のテストで行う。

type fakeWalletRepo struct {
	byOwner map[string]*domain.Wallet
	nextID  int64
}

func newFakeWalletRepo() *fakeWalletRepo {
	return &fakeWalletRepo{byOwner: map[string]*domain.Wallet{}}
}

func (r *fakeWalletRepo) Create(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	if _, ok := r.byOwner[ownerSub]; ok {
		return nil, domain.ErrWalletAlreadyExists
	}
	r.nextID++
	w := &domain.Wallet{ID: r.nextID, OwnerSub: ownerSub}
	r.byOwner[ownerSub] = w
	c := *w // DBと同じく、保存した値の写しを返す（返した値を変えても保存先が変わらないようにするため）
	return &c, nil
}

func (r *fakeWalletRepo) FindByOwnerSub(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	w, ok := r.byOwner[ownerSub]
	if !ok {
		return nil, domain.ErrWalletNotFound
	}
	c := *w // DBと同じく、読んだ値はコピーで返す
	return &c, nil
}

func (r *fakeWalletRepo) FindByOwnerSubForUpdate(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return r.FindByOwnerSub(ctx, ownerSub)
}

func (r *fakeWalletRepo) UpdateBalance(ctx context.Context, w *domain.Wallet) error {
	r.byOwner[w.OwnerSub].Balance = w.Balance
	return nil
}

type fakeTxRepo struct {
	created []domain.Transaction
}

func (r *fakeTxRepo) Create(ctx context.Context, t *domain.Transaction) error {
	r.created = append(r.created, *t)
	return nil
}

type fakeTransactor struct{}

func (fakeTransactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func newTestUsecase() (*WalletUsecase, *fakeWalletRepo, *fakeTxRepo) {
	wallets := newFakeWalletRepo()
	txs := &fakeTxRepo{}
	return NewWalletUsecase(wallets, txs, fakeTransactor{}), wallets, txs
}

// ---- テスト ----

func TestCreateWallet(t *testing.T) {
	uc, _, _ := newTestUsecase()
	ctx := context.Background()

	w, err := uc.CreateWallet(ctx, "alice")
	if err != nil {
		t.Fatalf("1回目: err = %v", err)
	}
	if w.Balance != 0 {
		t.Errorf("作成直後の残高 = %d, want 0", w.Balance)
	}

	if _, err := uc.CreateWallet(ctx, "alice"); !errors.Is(err, domain.ErrWalletAlreadyExists) {
		t.Errorf("2回目: err = %v, want %v", err, domain.ErrWalletAlreadyExists)
	}
}

func TestGetWallet_NotFound(t *testing.T) {
	uc, _, _ := newTestUsecase()
	if _, err := uc.GetWallet(context.Background(), "nobody"); !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, want %v", err, domain.ErrWalletNotFound)
	}
}

func TestCharge(t *testing.T) {
	tests := []struct {
		name        string
		hasWallet   bool
		amount      int64
		wantBalance int64
		wantTxs     int
		wantErr     error
	}{
		{"1000円チャージ", true, 1000, 1000, 1, nil},
		{"上限ちょうど", true, MaxChargeAmount, MaxChargeAmount, 1, nil},
		{"上限超えはエラー", true, MaxChargeAmount + 1, 0, 0, domain.ErrInvalidAmount},
		{"0円はエラー", true, 0, 0, 0, domain.ErrInvalidAmount},
		{"ウォレットがない", false, 1000, 0, 0, domain.ErrWalletNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, wallets, txs := newTestUsecase()
			ctx := context.Background()
			if tt.hasWallet {
				if _, err := uc.CreateWallet(ctx, "alice"); err != nil {
					t.Fatal(err)
				}
			}

			_, err := uc.Charge(ctx, "alice", tt.amount)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.hasWallet {
				if got := wallets.byOwner["alice"].Balance; got != tt.wantBalance {
					t.Errorf("残高 = %d, want %d", got, tt.wantBalance)
				}
			}
			if len(txs.created) != tt.wantTxs {
				t.Errorf("取引の記録数 = %d, want %d", len(txs.created), tt.wantTxs)
			}
		})
	}
}
