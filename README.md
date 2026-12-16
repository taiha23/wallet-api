# wallet-api

Go で作った、PayPay の残高送金を小さくしたウォレット API です。
ウォレットの作成、残高照会、チャージ、ユーザー間の送金ができます。

## 使った技術

- Go、Echo（Web フレームワーク）
- PostgreSQL、pgx（DB ドライバ）
- Docker Compose、VS Code Dev Container
- クリーンアーキテクチャ

## 見せどころ

1. **送金で残高が狂わない仕組み**
   - 2つのウォレットの残高の更新と、取引明細の記録を、1つのトランザクションで行う（途中で失敗したら全部取り消す）
   - 2つのウォレットを `SELECT … FOR UPDATE` で行ロックしてから更新する
   - ロックする順番をウォレットの ID の小さい順に固定し、A→B と B→A が同時に来てもデッドロックしない
   - 本物の DB に対して「同時に20回送金しても、残高と成功回数が合う」「逆向きに同時に送ってもデッドロックしない」ことをテストで確かめている（`internal/infra/postgres/transfer_test.go`）
2. **クリーンアーキテクチャ**
   - お金のルール（残高はマイナスにならない、チャージは1回10万円まで など）は domain と usecase に置き、DB や Echo を知らない
   - DB の読み書きはインターフェースを通すので、usecase のテストは DB なしで動く（偽物のリポジトリに差し替え）
3. **テストを書きながら開発**
   - domain・usecase は単体テスト、infra（PostgreSQL 実装）は docker の PostgreSQL に対する結合テスト
   - handler は httptest で、HTTP のリクエストから DB までを通して確かめる（ステータスコードと JSON）

## フォルダ構成

```
api/src/
├── cmd/api/main.go           … 起動。各層を組み立てる（依存性の注入）
└── internal/
    ├── domain/               … Wallet・Transaction とお金のルール
    ├── usecase/              … ウォレットの作成・残高照会・チャージ・送金の手順
    ├── repository/           … DB の読み書きの窓口（インターフェース）
    ├── infra/postgres/       … repository の PostgreSQL 実装
    └── handler/              … HTTP の受け口（Echo）
db/migrations/                … テーブル作成の SQL
```

依存の向きは handler → usecase → domain、infra/postgres → repository・domain で、すべて内側（domain）に向いています。

## API

| メソッド | パス | やること |
|---|---|---|
| POST | /wallets | 自分のウォレットを作る（1人1つまで、二重作成は 409） |
| GET | /wallets/me | 残高を見る |
| POST | /wallets/me/charges | チャージする（`{"amount": 1000}`、1円以上・1回10万円まで） |
| POST | /transfers | 送金する（`{"to_wallet_id": 16, "amount": 500}`、残高不足は 422、自分宛ては 400）。見出し `Idempotency-Key` が必須で、同じキーの2回目以降は送金せずに1回目の結果を返す（同じキーで内容が違えば 409） |

エラーは `{"code": "INSUFFICIENT_BALANCE", "message": "…"}` の形で返します。

現在、認証は開発用の仮の形です。`X-User-Sub` ヘッダーの値を「本人」とみなします（Keycloak の JWT 検証に置き換える予定）。

## 動かし方

```
docker compose up -d
docker compose exec api make run
```

別のターミナルから：

```
curl -i -X POST localhost:8080/wallets -H "X-User-Sub: alice"
curl -i -X POST localhost:8080/wallets/me/charges -H "X-User-Sub: alice" -H "Content-Type: application/json" -d '{"amount":1000}'
curl -i localhost:8080/wallets/me -H "X-User-Sub: alice"
```

VS Code の Dev Container（`.devcontainer/`）で api コンテナに入って開発できます。

## テスト

```
docker compose exec api make test
```

infra と handler のテストは docker の PostgreSQL を使います（`DATABASE_URL` が無い環境では飛ばします）。

## これから

- Keycloak を使った認証（JWT の検証）
- 取引明細の API、Swagger（OpenAPI）
- GitHub Actions でのテストの自動実行

## 開発の進め方

Claude を使った AI 駆動開発で進めました。仕様と設計方針の決定、テストが仕様どおりかの確認、コードのレビューと動作確認は、自分で担当しています。
