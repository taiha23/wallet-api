package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/repository"
)

// TransactionRepository は repository.TransactionRepository の PostgreSQL 実装
type TransactionRepository struct {
	pool *pgxpool.Pool
}

var _ repository.TransactionRepository = (*TransactionRepository)(nil)

func NewTransactionRepository(pool *pgxpool.Pool) *TransactionRepository {
	return &TransactionRepository{pool: pool}
}

// Create は、取引明細を1行記録する。FromWalletID が nil（チャージ）なら DB には NULL が入る
func (r *TransactionRepository) Create(ctx context.Context, t *domain.Transaction) error {
	return conn(ctx, r.pool).QueryRow(ctx,
		`INSERT INTO transactions (type, from_wallet_id, to_wallet_id, amount)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at`,
		string(t.Type), t.FromWalletID, t.ToWalletID, t.Amount, // string(…) で TransactionType を文字列に変換
	).Scan(&t.ID, &t.CreatedAt)
}
