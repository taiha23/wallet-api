package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/repository"
)

// WalletRepository は repository.WalletRepository の PostgreSQL 実装。
// 覚えておく役目は DB が持つので、フィールドは DB への接続（プール）だけ
type WalletRepository struct {
	pool *pgxpool.Pool
}

var _ repository.WalletRepository = (*WalletRepository)(nil)

func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

func (r *WalletRepository) Create(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	w := &domain.Wallet{OwnerSub: ownerSub}
	// RETURNING で、INSERT した行の id と balance を返してもらう。
	// Scan は結果の列を順に変数へ書き込む。書き込むので & で場所を渡す
	err := conn(ctx, r.pool).QueryRow(ctx,
		`INSERT INTO wallets (owner_sub) VALUES ($1) RETURNING id, balance`,
		ownerSub,
	).Scan(&w.ID, &w.Balance)
	if err != nil {
		// errors.As は「err がこの型なら取り出す」（errors.Is は「同じエラーか」）。
		// 23505 = 一意制約違反（owner_sub がすでにある）→ domain のエラーに変換する
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, domain.ErrWalletAlreadyExists
		}
		return nil, err
	}
	return w, nil
}

func (r *WalletRepository) FindByOwnerSub(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return r.find(ctx,
		`SELECT id, owner_sub, balance FROM wallets WHERE owner_sub = $1`, ownerSub)
}

// FOR UPDATE で行ロック。トランザクションが終わるまで、ほかの人はこの行を書き換えられない
func (r *WalletRepository) FindByOwnerSubForUpdate(ctx context.Context, ownerSub string) (*domain.Wallet, error) {
	return r.find(ctx,
		`SELECT id, owner_sub, balance FROM wallets WHERE owner_sub = $1 FOR UPDATE`, ownerSub)
}

// FindByIDForUpdate は ID で探して行ロック。送金で2つのウォレットをロックするときに使う
func (r *WalletRepository) FindByIDForUpdate(ctx context.Context, id int64) (*domain.Wallet, error) {
	return r.find(ctx,
		`SELECT id, owner_sub, balance FROM wallets WHERE id = $1 FOR UPDATE`, id)
}

// find は検索の共通部分。小文字で始まる名前はパッケージの外から見えない（内部用）。
// arg any は、ownerSub（文字列）でも id（数値）でも渡せるようにするため。
// SQL の $1 に合う型を渡すこと（組み合わせの間違いはコンパイルでは見つからず、実行時に DB のエラーになる）
func (r *WalletRepository) find(ctx context.Context, sql string, arg any) (*domain.Wallet, error) {
	w := &domain.Wallet{}
	err := conn(ctx, r.pool).QueryRow(ctx, sql, arg).Scan(&w.ID, &w.OwnerSub, &w.Balance)
	if errors.Is(err, pgx.ErrNoRows) { // 行がない → domain のエラーに変換する
		return nil, domain.ErrWalletNotFound
	}
	if err != nil {
		return nil, err
	}
	return w, nil
}

func (r *WalletRepository) UpdateBalance(ctx context.Context, w *domain.Wallet) error {
	_, err := conn(ctx, r.pool).Exec(ctx,
		`UPDATE wallets SET balance = $1, updated_at = now() WHERE id = $2`,
		w.Balance, w.ID)
	return err
}
