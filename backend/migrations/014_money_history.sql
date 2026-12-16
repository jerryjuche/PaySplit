-- 014_money_history.sql: link allocations to their destination and remove any
-- legacy full identity numbers stored as provider references.

ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS wallet_id uuid REFERENCES wallets (id);
ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS beneficiary_id uuid REFERENCES beneficiaries (id);

CREATE INDEX IF NOT EXISTS split_allocations_wallet
    ON split_allocations (wallet_id) WHERE wallet_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS split_allocations_beneficiary
    ON split_allocations (beneficiary_id) WHERE beneficiary_id IS NOT NULL;

-- The full BVN/NIN must never be stored. Clear any legacy 11-digit value.
UPDATE kyc_sessions SET provider_ref = '' WHERE provider_ref ~ '^[0-9]{11}$';
UPDATE kyc_records SET provider_ref = NULL WHERE provider_ref ~ '^[0-9]{11}$';
