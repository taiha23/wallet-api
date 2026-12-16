package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/usecase"
)

// newUsecase は、本物の DB につながった usecase を作る（main.go と同じ組み立て）
func newUsecase(t *testing.T) *usecase.WalletUsecase {
	pool := newTestPool(t)
	return usecase.NewWalletUsecase(
		NewWalletRepository(pool),
		NewTransactionRepository(pool),
		NewTransactor(pool),
		NewIdempotencyRepository(pool),
	)
}

// newWalletWith は、残高 balance 円のウォレットを作り、そのウォレットを返す
func newWalletWith(t *testing.T, uc *usecase.WalletUsecase, owner string, balance int64) *domain.Wallet {
	ctx := context.Background()
	w, err := uc.CreateWallet(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if balance > 0 {
		if w, err = uc.Charge(ctx, owner, balance); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// 同時に20回、100円ずつ送る。FOR UPDATE のロックが効いていれば、ちょうど10回だけ成功し、
// 送り元は0円、送り先は1000円になる。
// （ロックが無いと、同じ残高を読んだ2つが上書きし合い、金額が合わなくなる）
func TestTransfer_Concurrent(t *testing.T) {
	uc := newUsecase(t)
	ctx := context.Background()
	from := newOwner()
	newWalletWith(t, uc, from, 1000)
	to := newWalletWith(t, uc, newOwner(), 0)

	const n = 20
	errs := make(chan error, n) // 20個の結果を受け取る入れ物（チャネル）
	var wg sync.WaitGroup       // 20個が全部終わるのを待つための数取り
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) { // go を付けると、この関数を別の流れで同時に動かす（ゴルーチン）
			defer wg.Done()
			_, err := uc.Transfer(ctx, from, to.ID, 100, fmt.Sprintf("key-%d", i)) // 20回とも別の送金なので、キーも別々
			errs <- err // 結果を入れ物に入れる
		}(i)
	}
	wg.Wait()   // 20個すべてが終わるまで待つ
	close(errs) // もう入れないので閉じる（下の range が終われるように）

	var ok, insufficient int
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, domain.ErrInsufficientBalance):
			insufficient++
		default:
			t.Errorf("想定外のエラー: %v", err)
		}
	}
	if ok != 10 || insufficient != 10 {
		t.Errorf("成功 %d 回・残高不足 %d 回, want 10 回・10 回", ok, insufficient)
	}

	fw, err := uc.GetWallet(ctx, from)
	if err != nil {
		t.Fatal(err)
	}
	tw, err := uc.GetWallet(ctx, to.OwnerSub)
	if err != nil {
		t.Fatal(err)
	}
	if fw.Balance != 0 || tw.Balance != 1000 {
		t.Errorf("送り元 %d 円・送り先 %d 円, want 0 円・1000 円", fw.Balance, tw.Balance)
	}
}

// A→B と B→A を同時に10回ずつ（100円）送る。ロックの順番（ID の小さい順）を決めているので、
// デッドロックのエラーは起きず、最後は2人とも1000円に戻る
func TestTransfer_NoDeadlock(t *testing.T) {
	uc := newUsecase(t)
	ctx := context.Background()
	a := newWalletWith(t, uc, newOwner(), 1000)
	b := newWalletWith(t, uc, newOwner(), 1000)

	errs := make(chan error, 20)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(2)
		go func(i int) { // A → B
			defer wg.Done()
			_, err := uc.Transfer(ctx, a.OwnerSub, b.ID, 100, fmt.Sprintf("a-%d", i))
			errs <- err
		}(i)
		go func(i int) { // B → A
			defer wg.Done()
			_, err := uc.Transfer(ctx, b.OwnerSub, a.ID, 100, fmt.Sprintf("b-%d", i))
			errs <- err
		}(i)
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("エラー: %v", err) // デッドロックならここに出る
		}
	}

	aw, err := uc.GetWallet(ctx, a.OwnerSub)
	if err != nil {
		t.Fatal(err)
	}
	bw, err := uc.GetWallet(ctx, b.OwnerSub)
	if err != nil {
		t.Fatal(err)
	}
	if aw.Balance != 1000 || bw.Balance != 1000 {
		t.Errorf("A %d 円・B %d 円, want 1000 円・1000 円", aw.Balance, bw.Balance)
	}
}

// 同じキーの送金が、ほぼ同時に10回届いても、送金は1回だけ。
// 10回ともエラーにならず、1回目の結果（今のウォレット）を返す
func TestTransfer_SameKeyConcurrent(t *testing.T) {
	uc := newUsecase(t)
	ctx := context.Background()
	from := newOwner()
	newWalletWith(t, uc, from, 1000)
	to := newWalletWith(t, uc, newOwner(), 0)

	const n = 10
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := uc.Transfer(ctx, from, to.ID, 300, "same-key") // 10回とも同じキー
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("エラー: %v", err)
		}
	}
	fw, err := uc.GetWallet(ctx, from)
	if err != nil {
		t.Fatal(err)
	}
	tw, err := uc.GetWallet(ctx, to.OwnerSub)
	if err != nil {
		t.Fatal(err)
	}
	if fw.Balance != 700 || tw.Balance != 300 {
		t.Errorf("送り元 %d 円・送り先 %d 円, want 700 円・300 円（1回だけ送る）", fw.Balance, tw.Balance)
	}
}
