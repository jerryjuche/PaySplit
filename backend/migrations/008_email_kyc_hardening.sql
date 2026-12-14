-- 008_email_kyc_hardening.sql: email verification, durable email outbox and
-- the two-stage KYC status model from FR-01/FR-04/FR-05.

-- Email verification -------------------------------------------------------

ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified_at timestamptz;

-- Grandfather accounts that existed before email verification shipped.
UPDATE users SET email_verified_at = now() WHERE email_verified_at IS NULL;

CREATE TABLE IF NOT EXISTS auth_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL DEFAULT 'email_verify',
    code_hash   text NOT NULL,
    expires_at  timestamptz NOT NULL,
    attempts    int NOT NULL DEFAULT 0,
    consumed_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS auth_tokens_user_purpose
    ON auth_tokens (user_id, purpose, created_at DESC);

CREATE TABLE IF NOT EXISTS email_outbox (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    to_email        citext NOT NULL,
    subject         text NOT NULL,
    html            text NOT NULL,
    status          text NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'sending', 'sent', 'failed')),
    attempts        int NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text NOT NULL DEFAULT '',
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS email_outbox_dispatch
    ON email_outbox (status, next_attempt_at);

-- FR-05 overall KYC status --------------------------------------------------

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_kyc_status_check;

UPDATE users SET kyc_status = CASE kyc_status
    WHEN 'unverified' THEN 'not_started'
    WHEN 'pending'    THEN 'in_progress'
    WHEN 'verified'   THEN 'approved'
    WHEN 'failed'     THEN 'action_required'
    ELSE kyc_status
END;

ALTER TABLE users ALTER COLUMN kyc_status SET DEFAULT 'not_started';
ALTER TABLE users ADD CONSTRAINT users_kyc_status_check
    CHECK (kyc_status IN (
        'not_started', 'in_progress', 'pending_review', 'action_required',
        'approved', 'rejected', 'reverification_required'
    ));

-- Stage-level KYC checks ----------------------------------------------------

ALTER TABLE kyc_sessions ADD COLUMN IF NOT EXISTS id_check_status text NOT NULL DEFAULT 'not_started';
ALTER TABLE kyc_sessions ADD COLUMN IF NOT EXISTS liveness_status text NOT NULL DEFAULT 'not_started';

UPDATE kyc_sessions SET
    id_check_status = CASE
        WHEN id_verified THEN 'passed'
        WHEN status = 'failed' THEN 'failed'
        ELSE 'not_started'
    END,
    liveness_status = CASE
        WHEN liveness_ok THEN 'passed'
        ELSE 'not_started'
    END
WHERE id_check_status = 'not_started' AND liveness_status = 'not_started';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'kyc_sessions_id_check_status_check'
    ) THEN
        ALTER TABLE kyc_sessions ADD CONSTRAINT kyc_sessions_id_check_status_check
            CHECK (id_check_status IN ('not_started', 'pending', 'passed', 'failed'));
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'kyc_sessions_liveness_status_check'
    ) THEN
        ALTER TABLE kyc_sessions ADD CONSTRAINT kyc_sessions_liveness_status_check
            CHECK (liveness_status IN ('not_started', 'in_progress', 'pending_review', 'passed', 'failed'));
    END IF;
END $$;
