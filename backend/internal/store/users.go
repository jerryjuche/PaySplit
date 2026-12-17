package store

import (
	"context"
	"errors"
	"strings"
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

const userColumns = `id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, COALESCE(country, ''), COALESCE(expected_salary_day, 0), notify_salary, notify_splits, notify_transfers, notify_receipts, COALESCE(employer, ''), COALESCE(monthly_salary_kobo, 0), notify_push, notify_sms, biometrics_enabled, role, must_change_password, created_at`

// User is a PaySplit customer or admin.
type User struct {
	ID                   string    `json:"id"`
	Email                string    `json:"email"`
	PasswordHash         string    `json:"-"`
	FullName             string    `json:"full_name"`
	FirstName            string    `json:"first_name"`
	LastName             string    `json:"last_name"`
	Phone                string    `json:"phone,omitempty"`
	KYCStatus            string    `json:"kyc_status"`
	EmailVerified        bool      `json:"email_verified"`
	Country              string    `json:"country,omitempty"`
	ExpectedSalaryDay    int       `json:"expected_salary_day,omitempty"`
	NotifySalary         bool      `json:"notify_salary"`
	NotifySplits         bool      `json:"notify_splits"`
	NotifyTransfers      bool      `json:"notify_transfers"`
	NotifyReceipts       bool      `json:"notify_receipts"`
	Employer             string    `json:"employer"`
	MonthlySalaryKobo    int64     `json:"monthly_salary_kobo"`
	NotifyPush           bool      `json:"notify_push"`
	NotifySMS            bool      `json:"notify_sms"`
	BiometricsEnabled    bool      `json:"biometrics_enabled"`
	Role                 string    `json:"role"`
	MustChangePassword   bool      `json:"must_change_password"`
	CreatedAt            time.Time `json:"created_at"`
	VirtualAccountNumber string    `json:"virtual_account_number,omitempty"`
	VirtualBankName      string    `json:"virtual_bank_name,omitempty"`
	VirtualCurrency      string    `json:"virtual_currency,omitempty"`
}

// SplitFullName returns the display parts without adding database columns.
func SplitFullName(full string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(full))
	switch len(parts) {
	case 0:
		return "", ""
	case 1:
		return parts[0], ""
	default:
		return parts[0], strings.Join(parts[1:], " ")
	}
}

func (u *User) ensureNames() {
	if u.FirstName == "" && u.LastName == "" {
		u.FirstName, u.LastName = SplitFullName(u.FullName)
	}
}

// CreateUser inserts a user. A duplicate email gives ErrDuplicate.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash, fullName, phone string) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, phone, virtual_account_number, virtual_bank_name, virtual_currency)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULL, NULL, NULL)
		RETURNING id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, COALESCE(country, ''), COALESCE(expected_salary_day, 0), notify_salary, notify_splits, notify_transfers, notify_receipts, COALESCE(employer, ''), COALESCE(monthly_salary_kobo, 0), notify_push, notify_sms, biometrics_enabled, role, must_change_password, created_at,
			COALESCE(virtual_account_number, ''), COALESCE(virtual_bank_name, ''), COALESCE(virtual_currency, '')`,
		email, passwordHash, fullName, phone).
		Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.KYCStatus, &u.EmailVerified, &u.Country, &u.ExpectedSalaryDay, &u.NotifySalary, &u.NotifySplits, &u.NotifyTransfers, &u.NotifyReceipts, &u.Employer, &u.MonthlySalaryKobo, &u.NotifyPush, &u.NotifySMS, &u.BiometricsEnabled, &u.Role, &u.MustChangePassword, &u.CreatedAt, &u.VirtualAccountNumber, &u.VirtualBankName, &u.VirtualCurrency)
	if isUnique(err) {
		return User{}, ErrDuplicate
	}
	u.ensureNames()
	return u, err
}

// UserByEmail finds a user for login.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, COALESCE(country, ''), COALESCE(expected_salary_day, 0), notify_salary, notify_splits, notify_transfers, notify_receipts, COALESCE(employer, ''), COALESCE(monthly_salary_kobo, 0), notify_push, notify_sms, biometrics_enabled, role, must_change_password, created_at
		FROM users WHERE email = $1 AND deleted_at IS NULL`, email))
}

// UserByID finds a user by id.
func (s *Store) UserByID(ctx context.Context, id string) (User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, COALESCE(country, ''), COALESCE(expected_salary_day, 0), notify_salary, notify_splits, notify_transfers, notify_receipts, COALESCE(employer, ''), COALESCE(monthly_salary_kobo, 0), notify_push, notify_sms, biometrics_enabled, role, must_change_password, created_at
		FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, id))
}

// UpdateProfile updates customer profile fields. Empty strings preserve the
// current value; a nil expected day preserves it and zero clears it.
func (s *Store) UpdateProfile(ctx context.Context, userID, fullName, phone, country string, expectedSalaryDay *int) error {
	var day any
	if expectedSalaryDay != nil {
		day = *expectedSalaryDay
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET
			full_name = COALESCE(NULLIF($2, ''), full_name),
			phone = COALESCE(NULLIF($3, ''), phone),
			country = COALESCE(NULLIF($4, ''), country),
			expected_salary_day = CASE
				WHEN $5::int IS NULL THEN expected_salary_day
				WHEN $5 = 0 THEN NULL
				ELSE $5
			END,
			updated_at = now()
		WHERE id = $1::uuid`, userID, fullName, phone, country, day)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateProfileSettings stores employer, monthly salary and biometrics.
// Nil values keep the current value.
func (s *Store) UpdateProfileSettings(ctx context.Context, userID string, employer *string, monthlySalaryKobo *int64, biometricsEnabled *bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET
			employer = COALESCE($2, employer),
			monthly_salary_kobo = COALESCE($3, monthly_salary_kobo),
			biometrics_enabled = COALESCE($4, biometrics_enabled),
			updated_at = now()
		WHERE id = $1::uuid`, userID, employer, monthlySalaryKobo, biometricsEnabled)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateNotificationPrefs stores the email, push and SMS switches. Nil values
// keep the current preference so a settings form can save one switch at a time.
func (s *Store) UpdateNotificationPrefs(ctx context.Context, userID string, salary, splits, transfers, receipts, push, sms *bool) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET
			notify_salary = COALESCE($2, notify_salary),
			notify_splits = COALESCE($3, notify_splits),
			notify_transfers = COALESCE($4, notify_transfers),
			notify_receipts = COALESCE($5, notify_receipts),
			notify_push = COALESCE($6, notify_push),
			notify_sms = COALESCE($7, notify_sms),
			updated_at = now()
		WHERE id = $1::uuid`, userID, salary, splits, transfers, receipts, push, sms)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteUser closes an account while retaining financial records. Personal data
// and payment instruments are removed, but ledger, transaction and salary
// history remain for audit and reconciliation.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE users SET
			deleted_at = now(),
			email = 'deleted-' || id::text || '@deleted.local',
			password_hash = '',
			full_name = 'Deleted user',
			phone = NULL,
			updated_at = now()
		WHERE id = $1::uuid AND deleted_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}

	// Remove payment instruments and mutable rules, but keep money history.
	if _, err := tx.Exec(ctx, `UPDATE wallets SET deleted_at = now() WHERE user_id = $1::uuid AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE split_rules SET deleted_at = now() WHERE user_id = $1::uuid AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE beneficiaries SET deleted_at = now() WHERE user_id = $1::uuid AND deleted_at IS NULL`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE virtual_accounts SET status = 'closed' WHERE user_id = $1::uuid AND status = 'active'`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1::uuid AND revoked_at IS NULL`, id); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanUser(row rowScanner) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.FullName, &u.Phone, &u.KYCStatus, &u.EmailVerified, &u.Country, &u.ExpectedSalaryDay, &u.NotifySalary, &u.NotifySplits, &u.NotifyTransfers, &u.NotifyReceipts, &u.Employer, &u.MonthlySalaryKobo, &u.NotifyPush, &u.NotifySMS, &u.BiometricsEnabled, &u.Role, &u.MustChangePassword, &u.CreatedAt)
	if isNotFound(err) {
		return User{}, ErrNotFound
	}
	u.ensureNames()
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

// RevokeAllRefreshTokens ends every live session for one user. It is used
// after a password reset so stolen refresh tokens cannot keep rotating.
func (s *Store) RevokeAllRefreshTokens(ctx context.Context, userID string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE user_id = $1::uuid AND revoked_at IS NULL`, userID)
	return err
}

// ErrUserNotVerified is returned when KYC is missing.
var ErrUserNotVerified = errors.New("store: user is not KYC verified")

// UpdateUserVirtualAccount updates the virtual account fields for a user.
func (s *Store) UpdateUserVirtualAccount(ctx context.Context, userID string, accountNumber, bankName, currency string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE users SET virtual_account_number = $1, virtual_bank_name = $2, virtual_currency = $3
		WHERE id = $4::uuid`, accountNumber, bankName, currency, userID)
	return err
}
