package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/taiha23/wallet-api/internal/domain"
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

func (r *fakeWalletRepo) FindByIDForUpdate(ctx context.Context, id int64) (*domain.Wallet, error) {
	// map のキーは ownerSub なので、1つずつ見て ID が一致するものを探す（偽物はロック不要）
	for _, w := range r.byOwner {
		if w.ID == id {
			c := *w // DBと同じく、保存した値の写しを返す
			return &c, nil
		}
	}
	return nil, domain.ErrWalletNotFound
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

func TestTransfer(t *testing.T) {
	tests := []struct {
		name      string
		to        string // 送り先："bob"、"self"（自分）、"nobody"（いない）
		amount    int64
		wantAlice int64
		wantBob   int64
		wantTxs   int
		wantErr   error
	}{
		{"500円送金", "bob", 500, 500, 500, 1, nil},
		{"残高ちょうど", "bob", 1000, 0, 1000, 1, nil},
		{"残高不足はエラー", "bob", 1001, 1000, 0, 0, domain.ErrInsufficientBalance},
		{"0円はエラー", "bob", 0, 1000, 0, 0, domain.ErrInvalidAmount},
		{"自分には送れない", "self", 500, 1000, 0, 0, domain.ErrSelfTransfer},
		{"送り先がいない（自分より大きい ID）", "nobody", 500, 1000, 0, 0, domain.ErrWalletNotFound},
		// 送り先の ID が自分より小さいと、先にロックする側（ID の小さいほう）で見つからない（wallet.go 94行目）
		{"送り先がいない（自分より小さい ID）", "nobody-small", 500, 1000, 0, 0, domain.ErrWalletNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc, wallets, txs := newTestUsecase()
			ctx := context.Background()

			// 準備：alice（残高1000）と bob（残高0）
			alice, err := uc.CreateWallet(ctx, "alice")
			if err != nil {
				t.Fatal(err)
			}
			bob, err := uc.CreateWallet(ctx, "bob")
			if err != nil {
				t.Fatal(err)
			}
			wallets.byOwner["alice"].Balance = 1000 // 偽物の DB に直接入れる

			// 表の名前から、送り先の財布 ID を決める
			toID := map[string]int64{"bob": bob.ID, "self": alice.ID, "nobody": 999, "nobody-small": 0}[tt.to]

			_, err = uc.Transfer(ctx, "alice", toID, tt.amount)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got := wallets.byOwner["alice"].Balance; got != tt.wantAlice {
				t.Errorf("alice の残高 = %d, want %d", got, tt.wantAlice)
			}
			if got := wallets.byOwner["bob"].Balance; got != tt.wantBob {
				t.Errorf("bob の残高 = %d, want %d", got, tt.wantBob)
			}
			if len(txs.created) != tt.wantTxs {
				t.Errorf("取引の記録数 = %d, want %d", len(txs.created), tt.wantTxs)
			}
		})
	}
}

// 大きい ID（bob）から小さい ID（alice）へ送る。
// ID の小さい順にロックするため、送る側と受け取る側を入れ替える処理（wallet.go 90・103行目）を通す
func TestTransfer_FromLargerID(t *testing.T) {
	uc, wallets, txs := newTestUsecase()
	ctx := context.Background()

	alice, err := uc.CreateWallet(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	bob, err := uc.CreateWallet(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if bob.ID <= alice.ID {
		t.Fatalf("前提が違う：bob の ID（%d）が alice の ID（%d）より大きくない", bob.ID, alice.ID)
	}
	wallets.byOwner["bob"].Balance = 1000 // 偽物の DB に直接入れる

	got, err := uc.Transfer(ctx, "bob", alice.ID, 300)
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance != 700 { // Transfer が返すのは送った側（bob）の財布
		t.Errorf("返ってきた残高 = %d, want 700", got.Balance)
	}
	if b := wallets.byOwner["alice"].Balance; b != 300 {
		t.Errorf("alice の残高 = %d, want 300", b)
	}
	if b := wallets.byOwner["bob"].Balance; b != 700 {
		t.Errorf("bob の残高 = %d, want 700", b)
	}
	if len(txs.created) != 1 {
		t.Errorf("取引の記録数 = %d, want 1", len(txs.created))
	}
}

// 送り元（自分）の財布がないときは「見つからない」
func TestTransfer_NoWallet(t *testing.T) {
	uc, _, _ := newTestUsecase()
	if _, err := uc.Transfer(context.Background(), "nobody", 1, 100); !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, want %v", err, domain.ErrWalletNotFound)
	}
}
