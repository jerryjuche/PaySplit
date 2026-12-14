package store

import (
	"context"
	"errors"
	"time"
)

// Overall KYC states from FR-05.
const (
	KYCStatusNotStarted             = "not_started"
	KYCStatusInProgress             = "in_progress"
	KYCStatusPendingReview          = "pending_review"
	KYCStatusActionRequired         = "action_required"
	KYCStatusApproved               = "approved"
	KYCStatusRejected               = "rejected"
	KYCStatusReverificationRequired = "reverification_required"

	// KYCStatusVerified is kept as an alias for existing callers.
	KYCStatusVerified = KYCStatusApproved
)

// User is a PaySplit customer or admin.
type User struct {
	ID                 string    `json:"id"`
	Email              string    `json:"email"`
	PasswordHash       string    `json:"-"`
	FullName           string    `json:"full_name"`
	Phone              string    `json:"phone,omitempty"`
	KYCStatus          string    `json:"kyc_status"`
	EmailVerified      bool      `json:"email_verified"`
	Role               string    `json:"role"`
	MustChangePassword bool      `json:"must_change_password"`
	CreatedAt          time.Time `json:"created_at"`
}

// CreateUser inserts a user. A duplicate email gives ErrDuplicate.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash, fullName, phone string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, phone)
		VALUES ($1, $2, $3, NULLIF($4, ''))
		RETURNING id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, role, must_change_password, created_at`,
		email, passwordHash, fullName, phone).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.KYCStatus, &u.EmailVerified, &u.Role, &u.MustChangePassword, &u.CreatedAt)
	if isUnique(err) {
		return User{}, ErrDuplicate
	}
	return u, err
}

// UserByEmail finds a user for login.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, role, must_change_password, created_at
		FROM users WHERE email = $1`, email))
}

// UserByID finds a user by id.
func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, role, must_change_password, created_at
		FROM users WHERE id = $1::uuid`, id))
}

// DeleteUser removes a user. Related rows cascade.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id)
	return err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanUser(row rowScanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.KYCStatus, &u.EmailVerified, &u.Role, &u.MustChangePassword, &u.CreatedAt)
	if isNotFound(err) {
		return User{}, ErrNotFound
	}
	return u, err
}

// SetKYCVerified approves a user and stores the KYC record.
func (s *Store) SetKYCVerified(ctx context.Context, userID, provider, idType, last4, providerRef string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		INSERT INTO kyc_records (user_id, provider, id_type, id_last4, status, provider_ref)
		VALUES ($1::uuid, $2, $3, $4, 'approved', NULLIF($5, ''))`,
		userID, provider, idType, last4, providerRef); err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE users SET kyc_status = 'approved', updated_at = now()
		WHERE id = $1::uuid`, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	return tx.Commit(ctx)
}

// SetKYCStatus updates the overall status without downgrading an approved user.
func (s *Store) SetKYCStatus(ctx context.Context, userID, status string) error {
	switch status {
	case KYCStatusNotStarted, KYCStatusInProgress, KYCStatusPendingReview,
		KYCStatusActionRequired, KYCStatusApproved, KYCStatusRejected,
		KYCStatusReverificationRequired:
	default:
		return errors.New("store: invalid kyc status")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET kyc_status = $2, updated_at = now()
		WHERE id = $1::uuid
		  AND (kyc_status <> 'approved' OR $2 IN ('approved', 'reverification_required'))`,
		userID, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RefreshToken is an opaque, hashed session token.
type RefreshToken struct {
	ID        string
	UserID    string
	TokenHash string
	ExpiresAt time.Time
}

// CreateRefreshToken stores the hash, never the token.
func (s *Store) CreateRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, $3)`, userID, tokenHash, expiresAt)
	return err
}

// UserIDByRefreshToken returns the owner of a live token.
func (s *Store) UserIDByRefreshToken(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := s.pool.QueryRow(ctx, `
		SELECT user_id::text FROM refresh_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > now()`, tokenHash).Scan(&userID)
	if isNotFound(err) {
		return "", ErrNotFound
	}
	return userID, err
}

// RevokeRefreshToken ends one session.
func (s *Store) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL`, tokenHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ErrUserNotVerified is returned when KYC is missing.
var ErrUserNotVerified = errors.New("store: user is not KYC verified")
