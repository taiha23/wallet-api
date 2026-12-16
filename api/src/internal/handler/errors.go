package handler

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/taiha23/wallet-api/internal/domain"
)

// errorResponse は、エラーのときに返す JSON の形（例：{"code": "WALLET_NOT_FOUND", "message": "…"}）
type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// writeError は、domain のエラーを HTTP のステータスと JSON に変換する。
// どのエラーをどの番号にするかは、ここ1か所で決める
func writeError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrWalletNotFound):
		return c.JSON(http.StatusNotFound, errorResponse{Code: "WALLET_NOT_FOUND", Message: "ウォレットがありません"}) // 404
	case errors.Is(err, domain.ErrWalletAlreadyExists):
		return c.JSON(http.StatusConflict, errorResponse{Code: "WALLET_ALREADY_EXISTS", Message: "ウォレットはすでにあります"}) // 409
	case errors.Is(err, domain.ErrInvalidAmount):
		return c.JSON(http.StatusBadRequest, errorResponse{Code: "INVALID_AMOUNT", Message: "金額が正しくありません（1円以上、上限あり）"}) // 400
	case errors.Is(err, domain.ErrSelfTransfer):
		return c.JSON(http.StatusBadRequest, errorResponse{Code: "SELF_TRANSFER", Message: "自分のウォレットには送れません"}) // 400
	case errors.Is(err, domain.ErrIdempotencyKeyRequired):
		return c.JSON(http.StatusBadRequest, errorResponse{Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "Idempotency-Key が必要です"}) // 400
	case errors.Is(err, domain.ErrIdempotencyKeyMismatch):
		return c.JSON(http.StatusConflict, errorResponse{Code: "IDEMPOTENCY_KEY_MISMATCH", Message: "同じ Idempotency-Key で、内容の違うリクエストは受け付けられません"}) // 409
	case errors.Is(err, domain.ErrInsufficientBalance):
		return c.JSON(http.StatusUnprocessableEntity, errorResponse{Code: "INSUFFICIENT_BALANCE", Message: "残高が足りません"}) // 422（ステップ8の送金で使う）
	default:
		// 想定していないエラー（DB が落ちているなど）。中身はログにだけ出し、利用者には詳しく見せない
		c.Logger().Error(err)
		return c.JSON(http.StatusInternalServerError, errorResponse{Code: "INTERNAL_ERROR", Message: "サーバーでエラーが起きました"}) // 500
	}
}
