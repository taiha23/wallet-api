package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/taiha23/wallet-api/internal/domain"
	"github.com/taiha23/wallet-api/internal/usecase"
)

// WalletHandler は、HTTP のリクエストを受けて usecase を呼び、結果を JSON で返す
type WalletHandler struct {
	uc *usecase.WalletUsecase
}

func NewWalletHandler(uc *usecase.WalletUsecase) *WalletHandler {
	return &WalletHandler{uc: uc}
}

// Register は、この handler が受け持つ URL を Echo に登録する。
// auth は「本人を確かめる」ミドルウェア。各 URL の前に必ず通す
func (h *WalletHandler) Register(e *echo.Echo, auth echo.MiddlewareFunc) {
	e.POST("/wallets", h.create, auth)
	e.GET("/wallets/me", h.get, auth)
	e.POST("/wallets/me/charges", h.charge, auth)
	e.POST("/transfers", h.transfer, auth)
}

// walletResponse は、返す JSON の形。`json:"id"` は JSON での項目名
type walletResponse struct {
	ID      int64 `json:"id"`
	Balance int64 `json:"balance"`
}

// toResponse は、domain の Wallet を返す JSON の形に詰め替える（OwnerSub は返さない）
func toResponse(w *domain.Wallet) walletResponse {
	return walletResponse{ID: w.ID, Balance: w.Balance}
}

// POST /wallets：自分のウォレットを作る
func (h *WalletHandler) create(c echo.Context) error {
	// c.Request().Context() は、このリクエストの ctx（利用者が通信を切ったら止まる）
	w, err := h.uc.CreateWallet(c.Request().Context(), ownerSub(c))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusCreated, toResponse(w)) // 201 Created
}

// GET /wallets/me：自分の残高を見る
func (h *WalletHandler) get(c echo.Context) error {
	w, err := h.uc.GetWallet(c.Request().Context(), ownerSub(c))
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(w))
}

// chargeRequest は、チャージで受け取る JSON の形（例：{"amount": 1000}）
type chargeRequest struct {
	Amount int64 `json:"amount"`
}

// POST /wallets/me/charges：チャージする
func (h *WalletHandler) charge(c echo.Context) error {
	var req chargeRequest
	// Bind は、リクエストの JSON を req に読み込む。形が違えばエラー
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, errorResponse{Code: "INVALID_REQUEST", Message: "リクエストの形が正しくありません"})
	}
	w, err := h.uc.Charge(c.Request().Context(), ownerSub(c), req.Amount)
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(w))
}

// transferRequest は、送金で受け取る JSON の形（例：{"to_wallet_id": 16, "amount": 500}）
type transferRequest struct {
	ToWalletID int64 `json:"to_wallet_id"`
	Amount     int64 `json:"amount"`
}

// POST /transfers：送金する。返すのは送ったあとの自分のウォレット。
// 見出し Idempotency-Key（二重送金を防ぐ使い捨てのキー）が必須。同じキーなら、2回目以降は送金しない
func (h *WalletHandler) transfer(c echo.Context) error {
	var req transferRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, errorResponse{Code: "INVALID_REQUEST", Message: "リクエストの形が正しくありません"})
	}
	key := c.Request().Header.Get("Idempotency-Key")
	w, err := h.uc.Transfer(c.Request().Context(), ownerSub(c), req.ToWalletID, req.Amount, key)
	if err != nil {
		return writeError(c, err)
	}
	return c.JSON(http.StatusOK, toResponse(w))
}
