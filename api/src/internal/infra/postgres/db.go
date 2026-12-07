package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/taiha23/wallet-api/internal/repository"
)

// querier は、接続プール（pgxpool.Pool）とトランザクション（pgx.Tx）の共通部分。
// どちらもこの2つのメソッドを持つので、どちらが来ても同じ書き方で SQL を実行できる。
// args ...any は「何個でも、どんな型でも」の引数（SQL の $1, $2 … に入る値）
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// txKey は、ctx にトランザクションを入れるときの目印（キー）。中身は不要なので空の構造体
type txKey struct{}

// conn は、ctx にトランザクションがあればそれを、なければ接続プールを返す
func conn(ctx context.Context, pool *pgxpool.Pool) querier {
	// ctx から目印で値を取り出し、pgx.Tx 型かを確かめる（型アサーション）。ok はその結果
	if tx, ok := ctx.Value(txKey{}).(pgx.Tx); ok {
		return tx
	}
	return pool
}

// Transactor は repository.Transactor の PostgreSQL 実装
type Transactor struct {
	pool *pgxpool.Pool
}

// 形がインターフェースどおりかを、コンパイル時に確かめる（足りなければコンパイルエラー）
var _ repository.Transactor = (*Transactor)(nil)

func NewTransactor(pool *pgxpool.Pool) *Transactor {
	return &Transactor{pool: pool}
}

// WithinTx は、BEGIN → fn（コールバック）→ COMMIT。fn がエラーなら ROLLBACK
func (t *Transactor) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := t.pool.Begin(ctx) // BEGIN
	if err != nil {
		return err
	}
	// defer は「この関数を抜けるときに必ず実行する」予約。
	// 途中で return したらロールバックになる。Commit 済みなら何もしない
	defer tx.Rollback(ctx)

	// トランザクションを入れた新しい ctx を作って fn に渡す。
	// fn の中の各リポジトリは conn(ctx, …) で同じトランザクションを使う
	if err := fn(context.WithValue(ctx, txKey{}, tx)); err != nil {
		return err
	}
	return tx.Commit(ctx) // COMMIT
}
