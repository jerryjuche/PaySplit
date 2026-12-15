-- 010_kyc_hosted.sql: store the hosted Dojah session code and lookup by provider ref.

ALTER TABLE kyc_sessions ADD COLUMN IF NOT EXISTS provider_ucode text NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS kyc_sessions_provider_ref
    ON kyc_sessions (provider_ref) WHERE provider_ref <> '';
