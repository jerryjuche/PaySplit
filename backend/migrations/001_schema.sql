-- 001_schema.sql: core PaySplit tables.
-- Money is always int64 kobo in BIGINT columns. No floats.

CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         citext NOT NULL UNIQUE,
    password_hash text   NOT NULL,
    full_name     text   NOT NULL,
    phone         text,
    kyc_status    text   NOT NULL DEFAULT 'unverified'
                  CHECK (kyc_status IN ('unverified', 'pending', 'verified', 'failed')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash text NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS kyc_records (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider     text NOT NULL,
    id_type      text NOT NULL CHECK (id_type IN ('bvn', 'nin')),
    id_last4     text NOT NULL,
    status       text NOT NULL,
    provider_ref text,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS virtual_accounts (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider       text NOT NULL,
    provider_ref   text,
    account_number text NOT NULL,
    account_name   text NOT NULL,
    bank_name      text NOT NULL,
    status         text NOT NULL DEFAULT 'active',
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, account_number)
);

CREATE TABLE IF NOT EXISTS split_rules (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name           text NOT NULL,
    destination    text NOT NULL CHECK (destination IN ('save', 'transfer', 'bills')),
    value_bps      bigint NOT NULL CHECK (value_bps > 0 AND value_bps <= 10000),
    priority       integer NOT NULL CHECK (priority >= 1),
    account_name   text,
    account_number text,
    bank_code      text,
    bank_name      text,
    active         boolean NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CHECK (
        destination = 'save'
        OR (account_number IS NOT NULL AND bank_code IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS split_rules_user_order
    ON split_rules (user_id, priority, created_at);

CREATE TABLE IF NOT EXISTS salary_payments (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users (id),
    virtual_account_id uuid REFERENCES virtual_accounts (id),
    provider           text NOT NULL,
    provider_ref       text NOT NULL,
    amount_kobo        bigint NOT NULL CHECK (amount_kobo > 0),
    sender_name        text,
    status             text NOT NULL DEFAULT 'received'
                       CHECK (status IN ('received', 'split', 'failed')),
    received_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_ref)
);

CREATE TABLE IF NOT EXISTS split_runs (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    salary_payment_id uuid NOT NULL UNIQUE REFERENCES salary_payments (id),
    user_id           uuid NOT NULL REFERENCES users (id),
    total_kobo        bigint NOT NULL,
    allocated_kobo    bigint NOT NULL,
    remainder_kobo    bigint NOT NULL,
    status            text NOT NULL DEFAULT 'completed'
                      CHECK (status IN ('completed', 'reversed')),
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS split_allocations (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    split_run_id   uuid NOT NULL REFERENCES split_runs (id) ON DELETE CASCADE,
    split_rule_id  uuid REFERENCES split_rules (id),
    destination    text NOT NULL CHECK (destination IN ('save', 'transfer', 'bills')),
    name           text NOT NULL,
    amount_kobo    bigint NOT NULL CHECK (amount_kobo > 0),
    kind           text NOT NULL CHECK (kind IN ('rule', 'remainder')),
    priority       integer NOT NULL DEFAULT 0,
    account_number text,
    bank_code      text,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS split_allocations_run
    ON split_allocations (split_run_id);

CREATE TABLE IF NOT EXISTS transfers (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    split_run_id      uuid NOT NULL REFERENCES split_runs (id),
    allocation_id     uuid NOT NULL UNIQUE REFERENCES split_allocations (id),
    user_id           uuid NOT NULL REFERENCES users (id),
    idempotency_ref   text NOT NULL UNIQUE,
    provider          text NOT NULL,
    provider_ref      text,
    amount_kobo       bigint NOT NULL CHECK (amount_kobo > 0),
    account_number    text NOT NULL,
    bank_code         text NOT NULL,
    account_name      text,
    status            text NOT NULL DEFAULT 'pending'
                      CHECK (status IN ('pending', 'processing', 'succeeded', 'failed', 'reversed')),
    failure_reason    text,
    attempts          integer NOT NULL DEFAULT 0,
    next_attempt_at   timestamptz NOT NULL DEFAULT now(),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS transfers_work_queue
    ON transfers (status, next_attempt_at)
    WHERE status IN ('pending', 'processing');

CREATE TABLE IF NOT EXISTS ledger_accounts (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code           text NOT NULL UNIQUE,
    kind           text NOT NULL CHECK (kind IN ('user', 'system')),
    user_id        uuid REFERENCES users (id),
    allow_negative boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS ledger_entries (
    id          bigserial PRIMARY KEY,
    txn_id      uuid NOT NULL,
    account_id  uuid NOT NULL REFERENCES ledger_accounts (id),
    amount_kobo bigint NOT NULL CHECK (amount_kobo <> 0),
    memo        text,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS ledger_entries_txn ON ledger_entries (txn_id);
CREATE INDEX IF NOT EXISTS ledger_entries_account ON ledger_entries (account_id, id);

CREATE OR REPLACE VIEW account_balances AS
SELECT a.id,
       a.code,
       a.kind,
       a.user_id,
       a.allow_negative,
       COALESCE(SUM(e.amount_kobo), 0)::bigint AS balance_kobo
FROM ledger_accounts a
LEFT JOIN ledger_entries e ON e.account_id = a.id
GROUP BY a.id;

CREATE TABLE IF NOT EXISTS webhook_events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    provider     text NOT NULL,
    event_id     text NOT NULL,
    payload      jsonb NOT NULL DEFAULT '{}'::jsonb,
    received_at  timestamptz NOT NULL DEFAULT now(),
    processed_at timestamptz,
    UNIQUE (provider, event_id)
);
