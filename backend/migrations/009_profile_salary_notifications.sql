-- 009_profile_salary_notifications.sql: FR-03 profile country, FR-08 expected
-- salary day, FR-12 beneficiary category/narration and FR-24 preferences.

ALTER TABLE users ADD COLUMN IF NOT EXISTS country text;
ALTER TABLE users ADD COLUMN IF NOT EXISTS expected_salary_day smallint;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_salary boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_splits boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_transfers boolean NOT NULL DEFAULT true;
ALTER TABLE users ADD COLUMN IF NOT EXISTS notify_receipts boolean NOT NULL DEFAULT true;

-- Existing accounts were created before country capture; grandfather Nigeria.
UPDATE users SET country = 'NG' WHERE country IS NULL;

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_expected_salary_day_check;
ALTER TABLE users ADD CONSTRAINT users_expected_salary_day_check
    CHECK (expected_salary_day IS NULL OR expected_salary_day BETWEEN 1 AND 31);

ALTER TABLE beneficiaries ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT 'Other';
ALTER TABLE beneficiaries ADD COLUMN IF NOT EXISTS narration text NOT NULL DEFAULT '';

ALTER TABLE beneficiaries DROP CONSTRAINT IF EXISTS beneficiaries_category_check;
ALTER TABLE beneficiaries ADD CONSTRAINT beneficiaries_category_check
    CHECK (category IN ('Family', 'Personal', 'Rent', 'Utilities', 'Education', 'Bills', 'Other'));
