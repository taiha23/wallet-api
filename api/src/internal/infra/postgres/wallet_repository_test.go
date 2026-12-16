package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/taiha23/wallet-api/internal/domain"
)

// 本物の DB（docker の PostgreSQL）につないで、SQL が正しく動くかを確かめる。
// DATABASE_URL がないとき（コンテナの外など）は飛ばす
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL が未設定のため飛ばす")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // テストが終わったら接続を閉じる
	return pool
}

func TestWalletRepository(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()
	repo := NewWalletRepository(pool)
	// 毎回ちがう人にする（前回のテストのウォレットが DB に残っているため）
	owner := fmt.Sprintf("test-%d", time.Now().UnixNano())

	// 作れる
	w, err := repo.Create(ctx, owner)
	if err != nil {
		t.Fatalf("作成: err = %v", err)
	}
	// 同じ人の2回目は「すでにある」（UNIQUE 違反 23505 の変換）
	if _, err := repo.Create(ctx, owner); !errors.Is(err, domain.ErrWalletAlreadyExists) {
		t.Errorf("2回目の作成: err = %v, want %v", err, domain.ErrWalletAlreadyExists)
	}

	// 残高を保存して、読み直すと反映されている
	w.Balance = 500
	if err := repo.UpdateBalance(ctx, w); err != nil {
		t.Fatalf("残高更新: err = %v", err)
	}
	got, err := repo.FindByOwnerSub(ctx, owner)
	if err != nil {
		t.Fatalf("検索: err = %v", err)
	}
	if got.Balance != 500 {
		t.Errorf("残高 = %d, want 500", got.Balance)
	}

	// いない人は「見つからない」（ErrNoRows の変換）
	if _, err := repo.FindByOwnerSub(ctx, "nobody-"+owner); !errors.Is(err, domain.ErrWalletNotFound) {
		t.Errorf("存在しない人: err = %v, want %v", err, domain.ErrWalletNotFound)
	}
}
