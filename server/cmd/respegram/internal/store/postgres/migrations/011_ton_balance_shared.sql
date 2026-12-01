-- RespeGram rewards now live in the same TON ledger the native client reads
-- through payments.getStarsStatus (ton_balances). Move any balance that was
-- accrued in the marketplace-only table once, then stop writing it so the two
-- services cannot drift.

-- The marketplace ledger tables used to be provisioned outside these
-- migrations, so a clean database had no respegram_balances and the shared
-- ledger migration failed. Create them here before moving the balance.
CREATE TABLE IF NOT EXISTS respegram_balances (
    user_id            BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    stars_balance      BIGINT NOT NULL DEFAULT 0,
    ton_balance_nanoton BIGINT NOT NULL DEFAULT 0,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS respegram_balance_transactions (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    currency   TEXT NOT NULL,
    amount     BIGINT NOT NULL,
    reason     TEXT NOT NULL,
    asset      TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS respegram_balance_transactions_user
    ON respegram_balance_transactions (user_id, currency, id DESC);

INSERT INTO ton_balances (user_id, balance_nanoton, granted)
SELECT user_id, ton_balance_nanoton, true
FROM respegram_balances
WHERE ton_balance_nanoton > 0
ON CONFLICT (user_id) DO UPDATE
SET balance_nanoton = ton_balances.balance_nanoton + EXCLUDED.balance_nanoton,
    updated_at = now();

UPDATE respegram_balances SET ton_balance_nanoton = 0 WHERE ton_balance_nanoton <> 0;
