-- 019_transaction_failure_reason.sql: show why a transaction failed (FR-23).

ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS failure_reason text NOT NULL DEFAULT '';
