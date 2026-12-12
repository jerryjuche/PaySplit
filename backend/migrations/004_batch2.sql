-- 004_batch2.sql: beneficiaries, transactions, KYC sessions.

CREATE TABLE IF NOT EXISTS beneficiaries (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text NOT NULL CHECK (btrim(name) <> ''),
    bank_code      text NOT NULL,
    bank_name      text NOT NULL DEFAULT '',
    account_number text NOT NULL,
    account_name   text NOT NULL DEFAULT '',
    recipient_code text NOT NULL DEFAULT '',
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS beneficiaries_live_account
    ON beneficiaries (user_id, account_number, bank_code) WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS beneficiaries_user
    ON beneficiaries (user_id, created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS transactions (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type          text NOT NULL CHECK (type IN ('salary', 'split', 'wallet_to_salary', 'salary_to_wallet', 'transfer', 'bills')),
    status        text NOT NULL CHECK (status IN ('pending', 'success', 'failed')),
    amount_kobo   bigint NOT NULL CHECK (amount_kobo > 0),
    reference     text NOT NULL,
    memo          text NOT NULL DEFAULT '',
    wallet_id     uuid REFERENCES wallets (id),
    beneficiary_id uuid REFERENCES beneficiaries (id),
    split_run_id  uuid REFERENCES split_runs (id),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transactions_user_created
    ON transactions (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS transactions_user_type
    ON transactions (user_id, type, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS transactions_reference
    ON transactions (user_id, reference);

CREATE TABLE IF NOT EXISTS kyc_sessions (
    widget_ref   text PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    id_type      text NOT NULL CHECK (id_type IN ('bvn', 'nin')),
    status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'verified', 'failed')),
    id_last4     text NOT NULL DEFAULT '',
    id_verified  boolean NOT NULL DEFAULT false,
    liveness_ok  boolean NOT NULL DEFAULT false,
    provider_ref text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS kyc_sessions_user ON kyc_sessions (user_id, created_at DESC);

-- A run-now split has no incoming salary payment row.
ALTER TABLE split_runs ALTER COLUMN salary_payment_id DROP NOT NULL;
