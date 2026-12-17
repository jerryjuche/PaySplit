-- 017_profile_signals_settings.sql: employer, monthly salary, push/SMS
-- notification switches, and biometrics preference.

ALTER TABLE users ADD COLUMN IF NOT EXISTS employer text NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS monthly_salary_kobo bigint NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_push boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_sms boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS biometrics_enabled boolean NOT NULL DEFAULT false;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_monthly_salary_kobo_check;
ALTER TABLE users ADD CONSTRAINT users_monthly_salary_kobo_check
    CHECK (monthly_salary_kobo >= 0);
