package usecase

import (
	"context"
	"errors"
	"fmt"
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
	t.ID = int64(len(r.created) + 1) // DB と同じく、書いたあとに取引の ID を入れる
	r.created = append(r.created, *t)
	return nil
}

// fakeIdemRepo は、二重送金を防ぐキーの偽物。「ウォレットの ID とキー」の組を map のキーにする
type fakeIdemRepo struct {
	txs     *fakeTxRepo // キーに結び付いた取引を探すために、取引の偽物も見る
	records map[string]int64
}

func idemKey(walletID int64, key string) string {
	return fmt.Sprintf("%d/%s", walletID, key)
}

func (r *fakeIdemRepo) Find(ctx context.Context, walletID int64, key string) (*domain.Transaction, error) {
	id, ok := r.records[idemKey(walletID, key)]
	if !ok {
		return nil, nil // まだ使っていないキー
	}
	c := r.txs.created[id-1] // DB と同じく、写しを返す
	return &c, nil
}

func (r *fakeIdemRepo) Create(ctx context.Context, walletID int64, key string, transactionID int64) error {
	k := idemKey(walletID, key)
	if _, ok := r.records[k]; ok {
		return domain.ErrIdempotencyKeyDuplicated
	}
	r.records[k] = transactionID
	return nil
}

type fakeTransactor struct{}

func (fakeTransactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

func newTestUsecase() (*WalletUsecase, *fakeWalletRepo, *fakeTxRepo) {
	wallets := newFakeWalletRepo()
	txs := &fakeTxRepo{}
	idem := &fakeIdemRepo{txs: txs, records: map[string]int64{}}
	return NewWalletUsecase(wallets, txs, fakeTransactor{}, idem), wallets, txs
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

			// 表の名前から、送り先のウォレット ID を決める
			toID := map[string]int64{"bob": bob.ID, "self": alice.ID, "nobody": 999, "nobody-small": 0}[tt.to]

			_, err = uc.Transfer(ctx, "alice", toID, tt.amount, "key-1")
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

	got, err := uc.Transfer(ctx, "bob", alice.ID, 300, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.Balance != 700 { // Transfer が返すのは送った側（bob）のウォレット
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

// 送り元（自分）のウォレットがないときは「見つからない」
func TestTransfer_NoWallet(t *testing.T) {
	uc, _, _ := newTestUsecase()
	if _, err := uc.Transfer(context.Background(), "nobody", 1, 100, "key-1"); !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("err = %v, want %v", err, domain.ErrWalletNotFound)
	}
}

// ---- 二重送金の防止（Idempotency-Key） ----

// newAliceAndBob は、alice（残高1000）と bob（残高0）を用意する
func newAliceAndBob(t *testing.T) (*WalletUsecase, *fakeWalletRepo, *fakeTxRepo, *domain.Wallet) {
	t.Helper()
	uc, wallets, txs := newTestUsecase()
	ctx := context.Background()
	if _, err := uc.CreateWallet(ctx, "alice"); err != nil {
		t.Fatal(err)
	}
	bob, err := uc.CreateWallet(ctx, "bob")
	if err != nil {
		t.Fatal(err)
	}
	wallets.byOwner["alice"].Balance = 1000 // 偽物の DB に直接入れる
	return uc, wallets, txs, bob
}

// キーが付いていなければ、送金しない
func TestTransfer_IdempotencyKeyRequired(t *testing.T) {
	uc, wallets, txs, bob := newAliceAndBob(t)
	_, err := uc.Transfer(context.Background(), "alice", bob.ID, 300, "")
	if !errors.Is(err, domain.ErrIdempotencyKeyRequired) {
		t.Fatalf("err = %v, want %v", err, domain.ErrIdempotencyKeyRequired)
	}
	if got := wallets.byOwner["alice"].Balance; got != 1000 {
		t.Errorf("alice の残高 = %d, want 1000", got)
	}
	if len(txs.created) != 0 {
		t.Errorf("取引の記録数 = %d, want 0", len(txs.created))
	}
}

// 同じキーで2回送っても、送金は1回だけ。2回目は1回目の結果（今のウォレット）を返す
func TestTransfer_SameKeyTwice(t *testing.T) {
	uc, wallets, txs, bob := newAliceAndBob(t)
	ctx := context.Background()
	for i := 1; i <= 2; i++ {
		got, err := uc.Transfer(ctx, "alice", bob.ID, 300, "key-1")
		if err != nil {
			t.Fatalf("%d回目: err = %v", i, err)
		}
		if got.Balance != 700 {
			t.Errorf("%d回目: 返ってきた残高 = %d, want 700", i, got.Balance)
		}
	}
	if got := wallets.byOwner["alice"].Balance; got != 700 {
		t.Errorf("alice の残高 = %d, want 700（2回引かれていない）", got)
	}
	if got := wallets.byOwner["bob"].Balance; got != 300 {
		t.Errorf("bob の残高 = %d, want 300", got)
	}
	if len(txs.created) != 1 {
		t.Errorf("取引の記録数 = %d, want 1", len(txs.created))
	}
}

// 同じキーで、金額や送り先が1回目と違えばエラー（キーの使い回しの間違い）
func TestTransfer_SameKeyDifferentBody(t *testing.T) {
	uc, wallets, txs, bob := newAliceAndBob(t)
	ctx := context.Background()
	if _, err := uc.Transfer(ctx, "alice", bob.ID, 300, "key-1"); err != nil {
		t.Fatal(err)
	}
	_, err := uc.Transfer(ctx, "alice", bob.ID, 100, "key-1") // 金額だけ違う
	if !errors.Is(err, domain.ErrIdempotencyKeyMismatch) {
		t.Fatalf("err = %v, want %v", err, domain.ErrIdempotencyKeyMismatch)
	}
	if got := wallets.byOwner["alice"].Balance; got != 700 {
		t.Errorf("alice の残高 = %d, want 700（2回目は送っていない）", got)
	}
	if len(txs.created) != 1 {
		t.Errorf("取引の記録数 = %d, want 1", len(txs.created))
	}
}

// 違うキーなら、同じ金額でも別の送金として2回送る
func TestTransfer_DifferentKeys(t *testing.T) {
	uc, wallets, txs, bob := newAliceAndBob(t)
	ctx := context.Background()
	for _, key := range []string{"key-1", "key-2"} {
		if _, err := uc.Transfer(ctx, "alice", bob.ID, 300, key); err != nil {
			t.Fatal(err)
		}
	}
	if got := wallets.byOwner["alice"].Balance; got != 400 {
		t.Errorf("alice の残高 = %d, want 400", got)
	}
	if len(txs.created) != 2 {
		t.Errorf("取引の記録数 = %d, want 2", len(txs.created))
	}
}
