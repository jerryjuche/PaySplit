package store

import (
	"context"
	"time"
)

// Beneficiary is a saved payout account.
type Beneficiary struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	BankCode      string    `json:"bank_code"`
	BankName      string    `json:"bank_name"`
	AccountNumber string    `json:"account_number"`
	AccountName   string    `json:"account_name"`
	RecipientCode string    `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
}

const beneficiaryColumns = `id::text, name, bank_code, bank_name, account_number, account_name, recipient_code, created_at`

func scanBeneficiary(row rowScanner) (Beneficiary, error) {
	var b Beneficiary
	err := row.Scan(&b.ID, &b.Name, &b.BankCode, &b.BankName, &b.AccountNumber, &b.AccountName, &b.RecipientCode, &b.CreatedAt)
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
	out, err := scanBeneficiary(s.pool.QueryRow(ctx, `
		INSERT INTO beneficiaries (user_id, name, bank_code, bank_name, account_number, account_name, recipient_code)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7)
		RETURNING `+beneficiaryColumns,
		userID, b.Name, b.BankCode, b.BankName, b.AccountNumber, b.AccountName, b.RecipientCode))
	if isUnique(err) {
		return Beneficiary{}, ErrDuplicate
	}
	return out, err
}

// UpdateBeneficiary changes the name and account name of a live beneficiary.
func (s *Store) UpdateBeneficiary(ctx context.Context, userID, id, name, accountName string) (Beneficiary, error) {
	return scanBeneficiary(s.pool.QueryRow(ctx, `
		UPDATE beneficiaries SET
			name = COALESCE(NULLIF($3, ''), name),
			account_name = COALESCE(NULLIF($4, ''), account_name),
			updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING `+beneficiaryColumns, id, userID, name, accountName))
}

// DeleteBeneficiary soft-deletes a beneficiary.
func (s *Store) DeleteBeneficiary(ctx context.Context, userID, id string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE beneficiaries SET deleted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL`, id, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
