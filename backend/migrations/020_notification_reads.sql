-- 020_notification_reads.sql: per-user read state for dashboard notifications.

CREATE TABLE IF NOT EXISTS notification_reads (
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notification_id text NOT NULL,
    read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, notification_id)
);

CREATE INDEX IF NOT EXISTS notification_reads_user_idx ON notification_reads (user_id);
