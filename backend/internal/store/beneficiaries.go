package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

const (
	BeneficiaryCategoryFamily    = "Family"
	BeneficiaryCategoryPersonal  = "Personal"
	BeneficiaryCategoryRent      = "Rent"
	BeneficiaryCategoryUtilities = "Utilities"
	BeneficiaryCategoryEducation = "Education"
	BeneficiaryCategoryBills     = "Bills"
	BeneficiaryCategoryOther     = "Other"
)

// BeneficiaryCategories is the canonical order used by API clients.
var BeneficiaryCategories = []string{
	BeneficiaryCategoryFamily,
	BeneficiaryCategoryPersonal,
	BeneficiaryCategoryRent,
	BeneficiaryCategoryUtilities,
	BeneficiaryCategoryEducation,
	BeneficiaryCategoryBills,
	BeneficiaryCategoryOther,
}

// ErrInvalidBeneficiaryCategory is returned for unsupported category labels.
var ErrInvalidBeneficiaryCategory = errors.New("store: invalid beneficiary category")

// NormalizeBeneficiaryCategory accepts case-insensitive input and returns the
// canonical stored label.
func NormalizeBeneficiaryCategory(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	for _, category := range BeneficiaryCategories {
		if strings.EqualFold(value, category) {
			return category, nil
		}
	}
	return "", ErrInvalidBeneficiaryCategory
}

// Beneficiary is a saved payout account.
type Beneficiary struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Category      string     `json:"category"`
	Narration     string     `json:"narration,omitempty"`
	BankCode      string     `json:"bank_code"`
	BankName      string     `json:"bank_name"`
	AccountNumber string     `json:"account_number"`
	AccountName   string     `json:"account_name"`
	RecipientCode string     `json:"-"`
	CreatedAt     time.Time  `json:"created_at"`
	HasActiveRule bool       `json:"has_active_rule"`
	NextSplitDate *string    `json:"next_split_date,omitempty"`
	LinkedRule    *SplitRule `json:"linked_rule,omitempty"`
}

const beneficiaryColumns = `id::text, name, category, narration, bank_code, bank_name, account_number, account_name, recipient_code, created_at`

func scanBeneficiary(row rowScanner) (Beneficiary, error) {
	var b Beneficiary
	err := row.Scan(&b.ID, &b.Name, &b.Category, &b.Narration, &b.BankCode, &b.BankName, &b.AccountNumber, &b.AccountName, &b.RecipientCode, &b.CreatedAt)
	if isNotFound(err) {
		return Beneficiary{}, ErrNotFound
	}
	return b, err
}

// ListBeneficiaries returns live beneficiaries of a user.
func (s *Store) ListBeneficiaries(ctx context.Context, userID string) ([]Beneficiary, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+beneficiaryColumns+`
		FROM beneficiaries WHERE user_id = $1::uuid AND deleted_at IS NULL
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Beneficiary{}
	for rows.Next() {
		b, err := scanBeneficiary(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// GetBeneficiary returns one live beneficiary of the user.
func (s *Store) GetBeneficiary(ctx context.Context, userID, id string) (Beneficiary, error) {
	return scanBeneficiary(s.pool.QueryRow(ctx, `SELECT `+beneficiaryColumns+`
		FROM beneficiaries WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL`, id, userID))
}

// FindBeneficiaryByAccount finds a live beneficiary for a payout account.
func (s *Store) FindBeneficiaryByAccount(ctx context.Context, userID, accountNumber, bankCode string) (Beneficiary, error) {
	return scanBeneficiary(s.pool.QueryRow(ctx, `SELECT `+beneficiaryColumns+`
		FROM beneficiaries
		WHERE user_id = $1::uuid AND account_number = $2 AND bank_code = $3 AND deleted_at IS NULL`,
		userID, accountNumber, bankCode))
}

// CreateBeneficiary stores a payout account with its Paystack recipient code.
func (s *Store) CreateBeneficiary(ctx context.Context, userID string, b Beneficiary) (Beneficiary, error) {
	category := b.Category
	if category == "" {
		category = BeneficiaryCategoryOther
	}
	out, err := scanBeneficiary(s.pool.QueryRow(ctx, `
		INSERT INTO beneficiaries (user_id, name, category, narration, bank_code, bank_name, account_number, account_name, recipient_code)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+beneficiaryColumns,
		userID, b.Name, category, b.Narration, b.BankCode, b.BankName, b.AccountNumber, b.AccountName, b.RecipientCode))
	if isUnique(err) {
		return Beneficiary{}, ErrDuplicate
	}
	return out, err
}

// UpdateBeneficiary changes editable fields of a live beneficiary. Empty
// strings preserve the current value; a nil narration preserves it too.
func (s *Store) UpdateBeneficiary(ctx context.Context, userID, id, name, category, accountName string, narration *string) (Beneficiary, error) {
	var narrationArg any
	if narration != nil {
		narrationArg = *narration
	}
	return scanBeneficiary(s.pool.QueryRow(ctx, `
		UPDATE beneficiaries SET
			name = COALESCE(NULLIF($3, ''), name),
			category = COALESCE(NULLIF($4, ''), category),
			narration = CASE WHEN $5::text IS NULL THEN narration ELSE $5 END,
			account_name = COALESCE(NULLIF($6, ''), account_name),
			updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING `+beneficiaryColumns, id, userID, name, category, narrationArg, accountName))
}

// DeleteBeneficiary soft-deletes a beneficiary and pauses its split rules so
// existing money instructions stop executing (FR-12, 9.3).
func (s *Store) DeleteBeneficiary(ctx context.Context, userID, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accountNumber, bankCode string
	if err := tx.QueryRow(ctx, `
		UPDATE beneficiaries SET deleted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING account_number, bank_code`, id, userID).Scan(&accountNumber, &bankCode); err != nil {
		if isNotFound(err) {
			return ErrNotFound
		}
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE split_rules SET status = 'paused', active = false, updated_at = now()
		WHERE user_id = $1::uuid AND deleted_at IS NULL AND status = 'active'
		  AND destination IN ('transfer', 'bills')
		  AND lower(COALESCE(account_number, '')) = lower($2)
		  AND lower(COALESCE(bank_code, '')) = lower($3)`,
		userID, accountNumber, bankCode); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
