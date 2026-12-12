package store

import "context"

// BeginWebhook records an event and says if it must be processed.
// A duplicate that finished before is skipped. A duplicate that failed
// before is processed again, so a provider retry can heal a failure.
func (s *Store) BeginWebhook(ctx context.Context, provider, eventID string, payload []byte) (bool, error) {
	var processed bool
	err := s.pool.QueryRow(ctx, `
		INSERT INTO webhook_events (provider, event_id, payload)
		VALUES ($1, $2, $3::jsonb)
		ON CONFLICT (provider, event_id) DO UPDATE SET received_at = now()
		RETURNING processed_at IS NOT NULL`, provider, eventID, string(payload)).Scan(&processed)
	if err != nil {
		return false, err
	}
	return !processed, nil
}

// MarkWebhookProcessed closes an event.
func (s *Store) MarkWebhookProcessed(ctx context.Context, provider, eventID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE webhook_events SET processed_at = now()
		WHERE provider = $1 AND event_id = $2`, provider, eventID)
	return err
}
