package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/taiha23/wallet-api/internal/handler"
	"github.com/taiha23/wallet-api/internal/infra/postgres"
	"github.com/taiha23/wallet-api/internal/usecase"
)

func main() {
	ctx := context.Background()

	// DB につなぐ（DATABASE_URL は docker-compose.yml で設定済み）
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	// 組み立て（依存性の注入）：本物の repository を usecase に渡す。
	// たとえでは、販売店が条件に合う車種（PostgreSQL 版）を選んで納車するところ
	walletUC := usecase.NewWalletUsecase(
		postgres.NewWalletRepository(pool),
		postgres.NewTransactionRepository(pool),
		postgres.NewTransactor(pool),
	)
	walletH := handler.NewWalletHandler(walletUC)

	e := echo.New()

	// 動作確認用。サーバーが生きているかだけを返す（認証なし）
	e.GET("/health", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	// ウォレットの API（DevAuth を通してから処理する）
	walletH.Register(e, handler.DevAuth)

	if err := e.Start(":8080"); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
