package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// LiveEvent is one row of the event feed.
type LiveEvent struct {
	ID        int64           `json:"id"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"created_at"`
}

func eventBody(payload map[string]any) ([]byte, error) {
	if payload == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(payload)
}

// PublishEvent adds an event for one user or for admins.
func (s *Store) PublishEvent(ctx context.Context, userID, audience, typ string, payload map[string]any) error {
	body, err := eventBody(payload)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO live_events (user_id, audience, type, payload)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4::jsonb)`, userID, audience, typ, body)
	return err
}

// insertEventTx adds an event inside a money transaction so it is only visible
// after the transaction commits.
func insertEventTx(ctx context.Context, tx pgx.Tx, userID, audience, typ string, payload map[string]any) error {
	body, err := eventBody(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO live_events (user_id, audience, type, payload)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4::jsonb)`, userID, audience, typ, body)
	return err
}

// LatestEventID returns the newest event id for a feed.
func (s *Store) LatestEventID(ctx context.Context, userID, audience string) (int64, error) {
	var id int64
	var err error
	switch audience {
	case "admin":
		err = s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) FROM live_events WHERE audience = 'admin'`).Scan(&id)
	default:
		err = s.pool.QueryRow(ctx, `
			SELECT COALESCE(MAX(id), 0) FROM live_events
			WHERE audience = 'user' AND user_id = $1::uuid`, userID).Scan(&id)
	}
	return id, err
}

// EventsAfter returns events newer than afterID for a feed.
func (s *Store) EventsAfter(ctx context.Context, userID, audience string, afterID int64, limit int) ([]LiveEvent, error) {
	var rows pgx.Rows
	var err error
	if audience == "admin" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, type, payload, created_at FROM live_events
			WHERE audience = 'admin' AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, type, payload, created_at FROM live_events
			WHERE audience = 'user' AND user_id = $1::uuid AND id > $2 ORDER BY id LIMIT $3`,
			userID, afterID, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []LiveEvent{}
	for rows.Next() {
		var ev LiveEvent
		if err := rows.Scan(&ev.ID, &ev.Type, &ev.Payload, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

// PruneLiveEvents removes feed rows older than two days.
func (s *Store) PruneLiveEvents(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM live_events WHERE created_at < now() - interval '2 days'`)
	return err
}
