package store

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrEmailTokenTooSoon means the resend throttle is still active.
var ErrEmailTokenTooSoon = errors.New("store: email token requested too soon")

const EmailPurposeVerify = "email_verify"

// CreateEmailToken stores one hashed OTP and invalidates older tokens.
// It returns false when the 60 second resend throttle is active.
func (s *Store) CreateEmailToken(ctx context.Context, userID, purpose, codeHash string, ttl time.Duration) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, userID); err != nil {
		return false, err
	}

	var tooSoon bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM auth_tokens
			WHERE user_id = $1::uuid AND purpose = $2
			  AND created_at > now() - interval '60 seconds'
		)`, userID, purpose).Scan(&tooSoon); err != nil {
		return false, err
	}
	if tooSoon {
		return false, nil
	}

	if _, err := tx.Exec(ctx, `
		UPDATE auth_tokens SET consumed_at = now()
		WHERE user_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL`,
		userID, purpose); err != nil {
		return false, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO auth_tokens (user_id, purpose, code_hash, expires_at)
		VALUES ($1::uuid, $2, $3, now() + $4::interval)`,
		userID, purpose, codeHash, ttl.String()); err != nil {
		return false, err
	}

	return true, tx.Commit(ctx)
}

// VerifyEmailToken checks the latest token, enforces the attempt cap and marks
// the user's email verified on success.
func (s *Store) VerifyEmailToken(ctx context.Context, userID, purpose, codeHash string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	var (
		id       string
		stored   string
		expires  time.Time
		attempts int
	)
	err = tx.QueryRow(ctx, `
		SELECT id::text, code_hash, expires_at, attempts
		FROM auth_tokens
		WHERE user_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL
		ORDER BY created_at DESC LIMIT 1
		FOR UPDATE`, userID, purpose).Scan(&id, &stored, &expires, &attempts)
	if isNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	if time.Now().After(expires) || attempts >= 5 {
		_, _ = tx.Exec(ctx, `UPDATE auth_tokens SET consumed_at = now() WHERE id = $1::uuid`, id)
		return false, tx.Commit(ctx)
	}

	if subtle.ConstantTimeCompare([]byte(stored), []byte(codeHash)) != 1 {
		attempts++
		if attempts >= 5 {
			_, err = tx.Exec(ctx, `UPDATE auth_tokens SET attempts = $2, consumed_at = now() WHERE id = $1::uuid`, id, attempts)
		} else {
			_, err = tx.Exec(ctx, `UPDATE auth_tokens SET attempts = $2 WHERE id = $1::uuid`, id, attempts)
		}
		if err != nil {
			return false, err
		}
		return false, tx.Commit(ctx)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE auth_tokens SET consumed_at = now()
		WHERE user_id = $1::uuid AND purpose = $2 AND consumed_at IS NULL`,
		userID, purpose); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()), updated_at = now()
		WHERE id = $1::uuid`, userID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// OutboxEmail is one queued transactional email.
type OutboxEmail struct {
	ID       string
	To       string
	Subject  string
	HTML     string
	Attempts int
}

// EnqueueEmail adds a durable email delivery job.
func (s *Store) EnqueueEmail(ctx context.Context, to, subject, html string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO email_outbox (to_email, subject, html)
		VALUES ($1, $2, $3)`, to, subject, html)
	return err
}

// ClaimEmails locks a batch for delivery, recovering stale "sending" rows.
func (s *Store) ClaimEmails(ctx context.Context, limit int) ([]OutboxEmail, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE email_outbox SET status = 'pending', updated_at = now()
		WHERE status = 'sending' AND updated_at < now() - interval '5 minutes'`); err != nil {
		return nil, err
	}

	rows, err := tx.Query(ctx, `
		WITH picked AS (
			SELECT id FROM email_outbox
			WHERE status = 'pending' AND next_attempt_at <= now()
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE email_outbox e SET status = 'sending', updated_at = now()
		FROM picked WHERE e.id = picked.id
		RETURNING e.id::text, e.to_email::text, e.subject, e.html, e.attempts`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []OutboxEmail
	for rows.Next() {
		var m OutboxEmail
		if err := rows.Scan(&m.ID, &m.To, &m.Subject, &m.HTML, &m.Attempts); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}

// MarkEmailSent finalises a delivery.
func (s *Store) MarkEmailSent(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE email_outbox SET status = 'sent', updated_at = now(), last_error = ''
		WHERE id = $1::uuid`, id)
	return err
}

// queueEmailTx inserts a transactional email when the user's preference allows it.
// It must run inside the same transaction as the event that caused the email.
func (s *Store) queueEmailTx(ctx context.Context, tx pgx.Tx, userID, prefColumn, subject, html string) error {
	switch prefColumn {
	case "notify_salary", "notify_splits", "notify_transfers", "notify_receipts":
	default:
		return fmt.Errorf("store: invalid notification preference %q", prefColumn)
	}

	var email, fullName string
	var allowed bool
	query := fmt.Sprintf(`SELECT email::text, full_name, %s FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, prefColumn)
	if err := tx.QueryRow(ctx, query, userID).Scan(&email, &fullName, &allowed); err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	if !allowed {
		return nil
	}

	body := html
	if fullName != "" {
		body = "<p>Hi " + fullName + ",</p>" + body
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO email_outbox (to_email, subject, html)
		VALUES ($1, $2, $3)`, email, subject, body)
	return err
}

// MarkEmailFailed schedules a retry or gives up after five attempts.
func (s *Store) MarkEmailFailed(ctx context.Context, id string, attempts int, message string, retryIn time.Duration) error {
	next := attempts + 1
	if next >= 5 {
		_, err := s.pool.Exec(ctx, `
			UPDATE email_outbox SET status = 'failed', attempts = $2, updated_at = now(), last_error = $3
			WHERE id = $1::uuid`, id, next, message)
		return err
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE email_outbox
		SET status = 'pending', attempts = $2, next_attempt_at = now() + $3::interval,
			updated_at = now(), last_error = $4
		WHERE id = $1::uuid`, id, next, retryIn.String(), message)
	return err
}
