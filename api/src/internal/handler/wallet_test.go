package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/taiha23/wallet-api/internal/infra/postgres"
	"github.com/taiha23/wallet-api/internal/usecase"
)

// handler のテスト。ステップ7で curl で確かめた内容を、自動で確かめる。
// サーバーは起動せず、httptest でリクエストを1回ずつ Echo に直接渡す。
// usecase の先は本物の DB（docker の PostgreSQL）。DATABASE_URL がないとき（コンテナの外など）は飛ばす

// newTestPool は、本物の DB（docker の PostgreSQL）への接続を作る。DATABASE_URL がなければ飛ばす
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
	t.Cleanup(pool.Close) // テストが終わったら接続を閉じる（閉じ済みでも問題ない）
	return pool
}

// newServer は、渡された接続を使う Echo を作る。組み立て方は main.go と同じ
func newServer(pool *pgxpool.Pool) *echo.Echo {
	uc := usecase.NewWalletUsecase(
		postgres.NewWalletRepository(pool),
		postgres.NewTransactionRepository(pool),
		postgres.NewTransactor(pool),
		postgres.NewIdempotencyRepository(pool),
	)
	e := echo.New()
	NewWalletHandler(uc).Register(e, DevAuth)
	return e
}

// newTestServer は、本物の DB につないだ Echo を作る
func newTestServer(t *testing.T) *echo.Echo {
	t.Helper()
	return newServer(newTestPool(t))
}

// newOwner は、テストごとにちがう人の名前を作る（前回のテストのデータが DB に残っているため）
func newOwner() string {
	return fmt.Sprintf("handler-test-%d", time.Now().UnixNano())
}

// call は、リクエストを1回送って、返ってきた結果（ステータスと本文）を返す。
// owner が空なら X-User-Sub を付けない（＝本人が分からないリクエスト）。
// key が空なら Idempotency-Key を付けない
func call(e *echo.Echo, method, path, owner, body, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if owner != "" {
		req.Header.Set("X-User-Sub", owner)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	rec := httptest.NewRecorder() // 返ってきた結果を書き留める入れ物
	e.ServeHTTP(rec, req)         // サーバーを起動せずに、Echo に直接リクエストを渡す
	return rec
}

// apiResponse は、返ってきた JSON を読み込む形。成功（id・balance）とエラー（code）の両方の項目を持つ
type apiResponse struct {
	ID      int64  `json:"id"`
	Balance int64  `json:"balance"`
	Code    string `json:"code"`
}

// mustCreate は、ウォレットを作って ID を返す（送金のテストの準備用）
func mustCreate(t *testing.T, e *echo.Echo, owner string) int64 {
	t.Helper()
	rec := call(e, http.MethodPost, "/wallets", owner, "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("ウォレットを作れない: status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var got apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	return got.ID
}

// apiCase は、表の1行分（1回のリクエストと、期待する結果）
type apiCase struct {
	name        string
	method      string
	path        string
	owner       string
	body        string
	wantStatus  int
	wantBalance int64  // 成功のときの残高
	wantCode    string // エラーのときの code（成功なら空）
	key         string // Idempotency-Key（送金のときに使う。空なら付けない）
}

// runCases は、表の行を上から順に実行して確かめる
func runCases(t *testing.T, e *echo.Echo, tests []apiCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := call(e, tt.method, tt.path, tt.owner, tt.body, tt.key)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d（body = %s）", rec.Code, tt.wantStatus, rec.Body.String())
			}
			var got apiResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", got.Code, tt.wantCode)
			}
			if tt.wantCode == "" && got.Balance != tt.wantBalance {
				t.Errorf("balance = %d, want %d", got.Balance, tt.wantBalance)
			}
		})
	}
}

// ステップ7の curl と同じ流れ。行は上から順に実行し、前の行の結果（作った・チャージした）を次の行が使う
func TestWalletAPI(t *testing.T) {
	e := newTestServer(t)
	owner := newOwner()

	runCases(t, e, []apiCase{
		{"本人が分からない", http.MethodGet, "/wallets/me", "", "", http.StatusUnauthorized, 0, "UNAUTHORIZED", ""},
		{"作る前は見つからない", http.MethodGet, "/wallets/me", owner, "", http.StatusNotFound, 0, "WALLET_NOT_FOUND", ""},
		{"ウォレットを作る", http.MethodPost, "/wallets", owner, "", http.StatusCreated, 0, "", ""},
		{"2回目はもうある", http.MethodPost, "/wallets", owner, "", http.StatusConflict, 0, "WALLET_ALREADY_EXISTS", ""},
		{"残高を見る", http.MethodGet, "/wallets/me", owner, "", http.StatusOK, 0, "", ""},
		{"1000円チャージ", http.MethodPost, "/wallets/me/charges", owner, `{"amount": 1000}`, http.StatusOK, 1000, "", ""},
		{"0円はエラー", http.MethodPost, "/wallets/me/charges", owner, `{"amount": 0}`, http.StatusBadRequest, 0, "INVALID_AMOUNT", ""},
		{"JSON の形が違う", http.MethodPost, "/wallets/me/charges", owner, `{"amount": "abc"}`, http.StatusBadRequest, 0, "INVALID_REQUEST", ""},
	})
}

// 送金の API。alice（1000円）から bob へ送る
func TestTransferAPI(t *testing.T) {
	e := newTestServer(t)
	alice, bob := newOwner()+"-alice", newOwner()+"-bob"
	aliceID := mustCreate(t, e, alice)
	bobID := mustCreate(t, e, bob)
	if rec := call(e, http.MethodPost, "/wallets/me/charges", alice, `{"amount": 1000}`, ""); rec.Code != http.StatusOK {
		t.Fatalf("チャージできない: status = %d", rec.Code)
	}

	// body を作る。%d に送り先の ID と金額が入る
	transfer := func(to, amount int64) string {
		return fmt.Sprintf(`{"to_wallet_id": %d, "amount": %d}`, to, amount)
	}

	runCases(t, e, []apiCase{
		{"500円送る", http.MethodPost, "/transfers", alice, transfer(bobID, 500), http.StatusOK, 500, "", "key-1"},
		{"同じキーでもう一度（送金しない）", http.MethodPost, "/transfers", alice, transfer(bobID, 500), http.StatusOK, 500, "", "key-1"},
		{"同じキーで金額が違う", http.MethodPost, "/transfers", alice, transfer(bobID, 100), http.StatusConflict, 0, "IDEMPOTENCY_KEY_MISMATCH", "key-1"},
		{"キーがない", http.MethodPost, "/transfers", alice, transfer(bobID, 100), http.StatusBadRequest, 0, "IDEMPOTENCY_KEY_REQUIRED", ""},
		{"残高不足", http.MethodPost, "/transfers", alice, transfer(bobID, 1000), http.StatusUnprocessableEntity, 0, "INSUFFICIENT_BALANCE", "key-2"},
		{"自分には送れない", http.MethodPost, "/transfers", alice, transfer(aliceID, 100), http.StatusBadRequest, 0, "SELF_TRANSFER", "key-3"},
		{"送り先がいない", http.MethodPost, "/transfers", alice, transfer(-1, 100), http.StatusNotFound, 0, "WALLET_NOT_FOUND", "key-4"},
		{"JSON の形が違う", http.MethodPost, "/transfers", alice, `{"to_wallet_id": "abc"}`, http.StatusBadRequest, 0, "INVALID_REQUEST", "key-5"},
	})
}

// 想定外のエラー（DB が使えないなど）は 500 を返し、中身は利用者に見せない（handler/errors.go の default）
func TestInternalError(t *testing.T) {
	pool := newTestPool(t)
	pool.Close() // 先に接続を閉じて、DB が使えない状態を作る
	e := newServer(pool)

	runCases(t, e, []apiCase{
		{"DB が使えない", http.MethodGet, "/wallets/me", newOwner(), "", http.StatusInternalServerError, 0, "INTERNAL_ERROR", ""},
	})
}
