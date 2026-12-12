-- 003_wallets_lifecycle.sql: savings wallets, rule lifecycle, idempotency, audit.

CREATE TABLE IF NOT EXISTS wallets (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name               text NOT NULL CHECK (btrim(name) <> ''),
    category           text NOT NULL CHECK (btrim(category) <> ''),
    target_amount_kobo bigint NOT NULL DEFAULT 0 CHECK (target_amount_kobo >= 0),
    description        text NOT NULL DEFAULT '',
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);

CREATE INDEX IF NOT EXISTS wallets_user_active
    ON wallets (user_id, created_at) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS wallets_user_name_active
    ON wallets (user_id, lower(btrim(name))) WHERE deleted_at IS NULL;

ALTER TABLE split_rules ADD COLUMN IF NOT EXISTS wallet_id uuid REFERENCES wallets (id);
ALTER TABLE split_rules ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'active';
ALTER TABLE split_rules ADD COLUMN IF NOT EXISTS deleted_at timestamptz;

-- Old rows used the active boolean only.
UPDATE split_rules SET status = 'paused' WHERE active = false AND status = 'active';

ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS split_rules_status_check;
ALTER TABLE split_rules
    ADD CONSTRAINT split_rules_status_check CHECK (status IN ('draft', 'active', 'paused'));

CREATE INDEX IF NOT EXISTS split_rules_user_status
    ON split_rules (user_id, status, priority, created_at) WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS split_rules_one_per_wallet
    ON split_rules (user_id, wallet_id)
    WHERE wallet_id IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS idempotency_keys (
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint     text NOT NULL,
    key          text NOT NULL,
    request_hash text NOT NULL DEFAULT '',
    status       text NOT NULL DEFAULT 'processing' CHECK (status IN ('processing', 'completed')),
    response     jsonb,
    created_at   timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    PRIMARY KEY (user_id, endpoint, key)
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id           bigserial PRIMARY KEY,
    user_id      uuid REFERENCES users (id) ON DELETE SET NULL,
    action       text NOT NULL,
    subject_type text NOT NULL DEFAULT '',
    subject_id   text NOT NULL DEFAULT '',
    detail       jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS audit_logs_user
    ON audit_logs (user_id, created_at DESC);
