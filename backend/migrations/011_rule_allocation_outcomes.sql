-- 011_rule_allocation_outcomes.sql: fixed-amount rules, duplicate destination
-- protection and visible skipped/failed split outcomes.

-- Split rules: percentage or fixed amount --------------------------------

ALTER TABLE split_rules
    ADD COLUMN IF NOT EXISTS allocation_method text NOT NULL DEFAULT 'percentage';
ALTER TABLE split_rules
    ADD COLUMN IF NOT EXISTS fixed_amount_kobo bigint NOT NULL DEFAULT 0;

ALTER TABLE split_rules ALTER COLUMN value_bps SET DEFAULT 0;

UPDATE split_rules
SET allocation_method = 'percentage'
WHERE allocation_method IS NULL OR allocation_method = '';

ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS split_rules_value_bps_check;
ALTER TABLE split_rules DROP CONSTRAINT IF EXISTS split_rules_allocation_check;
ALTER TABLE split_rules
    ADD CONSTRAINT split_rules_allocation_check CHECK (
        (allocation_method = 'percentage'
            AND value_bps > 0 AND value_bps <= 10000
            AND fixed_amount_kobo = 0)
        OR
        (allocation_method = 'fixed'
            AND fixed_amount_kobo > 0
            AND value_bps = 0)
    );

CREATE UNIQUE INDEX IF NOT EXISTS split_rules_one_per_payout_account
    ON split_rules (user_id, lower(account_number), lower(bank_code))
    WHERE deleted_at IS NULL AND destination IN ('transfer', 'bills');

-- Split runs: PRD outcome vocabulary --------------------------------------

-- Map any existing statuses to the PRD vocabulary before adding the constraint
UPDATE split_runs SET status = 'successful' WHERE status NOT IN (
    'successful', 'partially_completed', 'failed', 'pending', 'reversed'
);

ALTER TABLE split_runs DROP CONSTRAINT IF EXISTS split_runs_status_check;
ALTER TABLE split_runs
    ADD CONSTRAINT split_runs_status_check
    CHECK (status IN ('successful', 'partially_completed', 'failed', 'pending', 'reversed'));
ALTER TABLE split_runs ALTER COLUMN status SET DEFAULT 'successful';

-- Split allocations: requested vs available and skip reason --------------

ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS requested_kobo bigint NOT NULL DEFAULT 0;
ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS available_kobo bigint NOT NULL DEFAULT 0;
ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT 'success';
ALTER TABLE split_allocations
    ADD COLUMN IF NOT EXISTS skip_reason text NOT NULL DEFAULT '';

UPDATE split_allocations
SET requested_kobo = amount_kobo,
    available_kobo = amount_kobo
WHERE requested_kobo = 0 OR available_kobo = 0;

ALTER TABLE split_allocations DROP CONSTRAINT IF EXISTS split_allocations_amount_kobo_check;
ALTER TABLE split_allocations
    ADD CONSTRAINT split_allocations_amount_kobo_check CHECK (amount_kobo >= 0);

ALTER TABLE split_allocations DROP CONSTRAINT IF EXISTS split_allocations_status_check;
ALTER TABLE split_allocations
    ADD CONSTRAINT split_allocations_status_check
    CHECK (status IN ('success', 'pending', 'failed', 'skipped'));
