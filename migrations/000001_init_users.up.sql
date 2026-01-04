
BEGIN;

CREATE TABLE IF NOT EXISTS users (
                                     id              BIGSERIAL PRIMARY KEY,
                                     login           TEXT NOT NULL UNIQUE,
                                     password_hash   TEXT NOT NULL,

                                     current_balance NUMERIC(18,2) NOT NULL DEFAULT 0,
                                     withdrawn_total NUMERIC(18,2) NOT NULL DEFAULT 0,

                                     created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
                                     updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_users_login ON users(login);

CREATE TABLE IF NOT EXISTS orders (
                                      number      TEXT PRIMARY KEY,
                                      user_id     BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

                                      status      TEXT NOT NULL,
                                      accrual     NUMERIC(18,2),

                                      uploaded_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_orders_user_uploaded_at
    ON orders(user_id, uploaded_at DESC);

CREATE INDEX IF NOT EXISTS idx_orders_status
    ON orders(status);


CREATE TABLE IF NOT EXISTS withdrawals (
                                           id           BIGSERIAL PRIMARY KEY,
                                           user_id      BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

                                           order_number TEXT NOT NULL UNIQUE,
                                           amount       NUMERIC(18,2) NOT NULL CHECK (amount > 0),

                                           processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_withdrawals_user_processed_at
    ON withdrawals(user_id, processed_at DESC);

COMMIT;