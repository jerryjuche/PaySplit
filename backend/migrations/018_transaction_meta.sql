-- 018_transaction_meta.sql: transaction detail fields required by FR-22/FR-23.
-- provider_ref is the payment provider reference where one exists.
-- fee_kobo is the fee charged for the movement (zero when no fee applies).

ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS provider_ref text NOT NULL DEFAULT '';
ALTER TABLE transactions
    ADD COLUMN IF NOT EXISTS fee_kobo bigint NOT NULL DEFAULT 0;

ALTER TABLE transactions
    DROP CONSTRAINT IF EXISTS transactions_fee_kobo_check;
ALTER TABLE transactions
    ADD CONSTRAINT transactions_fee_kobo_check CHECK (fee_kobo >= 0);

-- Backfill salary provider references.
UPDATE transactions t
SET provider_ref = sp.provider_ref
FROM salary_payments sp
WHERE t.type = 'salary'
  AND t.provider_ref = ''
  AND t.reference = sp.provider_ref;

-- Backfill payout provider references from settled transfers.
UPDATE transactions t
SET provider_ref = tr.provider_ref
FROM transfers tr
WHERE t.provider_ref = ''
  AND tr.provider_ref IS NOT NULL
  AND tr.provider_ref <> ''
  AND t.reference = tr.idempotency_ref;
