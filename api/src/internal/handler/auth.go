package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// ownerSubKey は、echo.Context に「誰のリクエストか」を入れるときの名前
const ownerSubKey = "ownerSub"

// DevAuth は開発用の仮の認証。X-User-Sub ヘッダーの値を「本人」とみなす。
// ステップ11で、Keycloak の JWT を検証するミドルウェアに置き換える。
//
// ミドルウェアは「次の処理（next）を受け取り、その前に一手間足した新しい処理を返す」関数。
// ここでは、本人を確かめてから next（create・get・charge）を呼ぶ
func DevAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		sub := c.Request().Header.Get("X-User-Sub")
		if sub == "" {
			return c.JSON(http.StatusUnauthorized, errorResponse{Code: "UNAUTHORIZED", Message: "認証が必要です"}) // 401
		}
		c.Set(ownerSubKey, sub) // このリクエストの間だけ覚えておく
		return next(c)
	}
}

// ownerSub は、DevAuth が覚えた「本人」を取り出す
func ownerSub(c echo.Context) string {
	sub, _ := c.Get(ownerSubKey).(string)
	return sub
}
