-- GRAM and TON are the same currency. Fold the legacy TON card
-- (ton_balances.balance_nanoton) into the single marketplace balance
-- (respegram_market_users.balance, stored in cents of GRAM) and zero the old
-- ledger so nothing is counted twice.
--
-- 1 whole GRAM = 1 whole TON = 1e9 nanotons, so one cent (1/100 GRAM) is
-- 1e7 nanotons. Values are rounded to the cent.

INSERT INTO respegram_market_history (user_id, kind, title, amount)
SELECT x.market_id, 'topup', 'Перенос TON в GRAM', x.cents
FROM (
    SELECT mu.id AS market_id,
           (tb.balance_nanoton + 5000000) / 10000000 AS cents
    FROM ton_balances tb
    JOIN LATERAL (
        SELECT id FROM respegram_market_users
        WHERE server_user_id = tb.user_id ORDER BY id LIMIT 1
    ) mu ON TRUE
    WHERE tb.balance_nanoton >= 5000000
) x
WHERE x.cents > 0;

UPDATE respegram_market_users mu
SET balance = mu.balance + x.cents
FROM (
    SELECT mu2.id AS market_id,
           (tb.balance_nanoton + 5000000) / 10000000 AS cents
    FROM ton_balances tb
    JOIN LATERAL (
        SELECT id FROM respegram_market_users
        WHERE server_user_id = tb.user_id ORDER BY id LIMIT 1
    ) mu2 ON TRUE
    WHERE tb.balance_nanoton >= 5000000
) x
WHERE mu.id = x.market_id AND x.cents > 0;

UPDATE ton_balances tb
SET balance_nanoton = 0, updated_at = now()
WHERE tb.balance_nanoton <> 0
  AND EXISTS (
      SELECT 1 FROM respegram_market_users mu
      WHERE mu.server_user_id = tb.user_id
  );
