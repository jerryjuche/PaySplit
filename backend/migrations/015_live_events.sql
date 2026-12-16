-- 015_live_events.sql: event feed for server-sent live updates.
-- The server pushes new rows to open /events connections.

CREATE TABLE IF NOT EXISTS live_events (
    id         bigserial PRIMARY KEY,
    user_id    uuid REFERENCES users (id) ON DELETE CASCADE,
    audience   text NOT NULL CHECK (audience IN ('user', 'admin')),
    type       text NOT NULL,
    payload    jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS live_events_user_feed
    ON live_events (user_id, id) WHERE audience = 'user';
CREATE INDEX IF NOT EXISTS live_events_admin_feed
    ON live_events (id) WHERE audience = 'admin';
