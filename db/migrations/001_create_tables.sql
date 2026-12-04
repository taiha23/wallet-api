-- ウォレット：1ユーザー1つ。所有者はKeycloakのユーザーID（sub）
CREATE TABLE wallets (
    id         BIGSERIAL   PRIMARY KEY,
    owner_sub  TEXT        NOT NULL UNIQUE,
    balance    BIGINT      NOT NULL DEFAULT 0 CHECK (balance >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 取引履歴：チャージは from_wallet_id が NULL
CREATE TABLE transactions (
    id             BIGSERIAL   PRIMARY KEY,
    type           TEXT        NOT NULL CHECK (type IN ('charge', 'transfer')),
    from_wallet_id BIGINT      REFERENCES wallets (id),
    to_wallet_id   BIGINT      NOT NULL REFERENCES wallets (id),
    amount         BIGINT      NOT NULL CHECK (amount > 0),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_transactions_from ON transactions (from_wallet_id);
CREATE INDEX idx_transactions_to   ON transactions (to_wallet_id);

-- 二重送金防止：同じウォレットで同じキーは1回だけ
CREATE TABLE idempotency_keys (
    wallet_id      BIGINT      NOT NULL REFERENCES wallets (id),
    key            TEXT        NOT NULL,
    transaction_id BIGINT      NOT NULL REFERENCES transactions (id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (wallet_id, key)
);
