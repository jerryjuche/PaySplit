-- 016_account_deletion_retention.sql: retain financial records after account closure.

ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at timestamptz;

CREATE INDEX IF NOT EXISTS users_deleted_at ON users (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS users_active_email ON users (email) WHERE deleted_at IS NULL;