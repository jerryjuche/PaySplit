-- 007_p0_hardening.sql: Paystack-only money path hardening.

-- Payouts need the Paystack recipient code and the ledger account to refund to.
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS recipient_code text NOT NULL DEFAULT '';
ALTER TABLE transfers ADD COLUMN IF NOT EXISTS source_account text NOT NULL DEFAULT '';

-- Keep split history when a rule is replaced or deleted.
ALTER TABLE split_allocations DROP CONSTRAINT IF EXISTS split_allocations_split_rule_id_fkey;
ALTER TABLE split_allocations
    ADD CONSTRAINT split_allocations_split_rule_id_fkey
    FOREIGN KEY (split_rule_id) REFERENCES split_rules (id) ON DELETE SET NULL;

-- Admin pay-ins carry our own reference so a checkout can be correlated.
ALTER TABLE payin_intents ADD COLUMN IF NOT EXISTS reference text;
CREATE UNIQUE INDEX IF NOT EXISTS payin_intents_reference
    ON payin_intents (reference) WHERE reference IS NOT NULL;

-- The clearing account now names the real provider.
UPDATE ledger_accounts SET code = 'SYSTEM:PAYSTACK_CLEARING' WHERE code = 'SYSTEM:HEPAID_CLEARING';

-- Old HePaid accounts stop being served; Paystack provisions a fresh one.
UPDATE virtual_accounts SET status = 'inactive' WHERE provider = 'hepaid';
