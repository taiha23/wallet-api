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

// IdempotencyRepository は repository.IdempotencyRepository の PostgreSQL 実装。
// テーブル idempotency_keys は、ステップ3で作成済み（主キーは wallet_id と key の組み合わせ）
type IdempotencyRepository struct {
	pool *pgxpool.Pool
}

var _ repository.IdempotencyRepository = (*IdempotencyRepository)(nil)

func NewIdempotencyRepository(pool *pgxpool.Pool) *IdempotencyRepository {
	return &IdempotencyRepository{pool: pool}
}

// Find は、そのウォレットでそのキーを使った取引を返す。まだ使っていなければ nil を返す
func (r *IdempotencyRepository) Find(ctx context.Context, walletID int64, key string) (*domain.Transaction, error) {
	t := &domain.Transaction{}
	var typ string // DB の type 列は文字列なので、いったん string で受けてから TransactionType に変える
	err := conn(ctx, r.pool).QueryRow(ctx,
		`SELECT t.id, t.type, t.from_wallet_id, t.to_wallet_id, t.amount, t.created_at
		   FROM idempotency_keys k
		   JOIN transactions t ON t.id = k.transaction_id
		  WHERE k.wallet_id = $1 AND k.key = $2`,
		walletID, key,
	).Scan(&t.ID, &typ, &t.FromWalletID, &t.ToWalletID, &t.Amount, &t.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) { // まだ使っていないキー
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t.Type = domain.TransactionType(typ)
	return t, nil
}

// Create は、キーと取引を結び付けて記録する
func (r *IdempotencyRepository) Create(ctx context.Context, walletID int64, key string, transactionID int64) error {
	_, err := conn(ctx, r.pool).Exec(ctx,
		`INSERT INTO idempotency_keys (wallet_id, key, transaction_id) VALUES ($1, $2, $3)`,
		walletID, key, transactionID,
	)
	// 23505 = 一意制約違反（同じウォレットで同じキーがすでにある）→ domain のエラーに変換する
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return domain.ErrIdempotencyKeyDuplicated
	}
	return err
}
