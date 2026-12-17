package store

import (
	"context"
	"fmt"
	"time"
)

// Transaction is one money event.
type Transaction struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	Status        string    `json:"status"`
	AmountKobo    int64     `json:"amount_kobo"`
	FeeKobo       int64     `json:"fee_kobo"`
	Reference     string    `json:"reference"`
	ProviderRef   string    `json:"provider_ref,omitempty"`
	FailureReason string    `json:"failure_reason,omitempty"`
	Memo          string    `json:"memo"`
	WalletID      string    `json:"wallet_id,omitempty"`
	BeneficiaryID string    `json:"beneficiary_id,omitempty"`
	SplitRunID    string    `json:"split_run_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// TransactionFilter holds list filters.
type TransactionFilter struct {
	Type          string
	Status        string
	WalletID      string
	BeneficiaryID string
	From          time.Time
	To            time.Time
	Query         string
	Limit         int
	Offset        int
}

const transactionColumns = `id::text, type, status, amount_kobo, fee_kobo, reference, provider_ref, failure_reason, memo,
	COALESCE(wallet_id::text, ''), COALESCE(beneficiary_id::text, ''), COALESCE(split_run_id::text, ''), created_at`

func scanTransaction(row rowScanner) (Transaction, error) {
	var t Transaction
	err := row.Scan(&t.ID, &t.Type, &t.Status, &t.AmountKobo, &t.FeeKobo, &t.Reference, &t.ProviderRef, &t.FailureReason, &t.Memo,
		&t.WalletID, &t.BeneficiaryID, &t.SplitRunID, &t.CreatedAt)
	if isNotFound(err) {
		return Transaction{}, ErrNotFound
	}
	return t, err
}

// ListTransactions returns a filtered page of transactions.
func (s *Store) ListTransactions(ctx context.Context, userID string, f TransactionFilter) ([]Transaction, error) {
	args := []any{userID}
	where := []string{}

	clause := func(format string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(format, len(args)))
	}

	if f.Type != "" {
		clause("type = $%d", f.Type)
	}
	if f.Status != "" {
		clause("status = $%d", f.Status)
	}
	if f.WalletID != "" {
		clause("wallet_id = $%d::uuid", f.WalletID)
	}
	if f.BeneficiaryID != "" {
		clause("beneficiary_id = $%d::uuid", f.BeneficiaryID)
	}
	if !f.From.IsZero() {
		clause("created_at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		clause("created_at < $%d", f.To.Add(24*time.Hour))
	}
	if f.Query != "" {
		args = append(args, "%"+f.Query+"%")
		first := len(args)
		args = append(args, "%"+f.Query+"%")
		where = append(where, fmt.Sprintf("(memo ILIKE $%d OR reference ILIKE $%d)", first, first+1))
	}

	sql := `SELECT ` + transactionColumns + ` FROM transactions WHERE user_id = $1::uuid`
	if len(where) > 0 {
		sql += " AND " + joinAnd(where)
	}
	sql += " ORDER BY created_at DESC"
	args = append(args, f.Limit, f.Offset)
	sql += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTransaction returns one transaction of the user.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (s *Store) GetTransaction(ctx context.Context, userID, id string) (Transaction, error) {
	if !validUUID(id) || !validUUID(userID) {
		return Transaction{}, ErrNotFound
	}
	return scanTransaction(s.pool.QueryRow(ctx, `SELECT `+transactionColumns+`
		FROM transactions WHERE id = $1::uuid AND user_id = $2::uuid`, id, userID))
}

// StatementRow is one reconciled ledger line.
type StatementRow struct {
	ID         int64     `json:"id"`
	TxnID      string    `json:"txn_id"`
	Account    string    `json:"account"`
	AmountKobo int64     `json:"amount_kobo"`
	Memo       string    `json:"memo"`
	CreatedAt  time.Time `json:"created_at"`
}

// StatementBetween returns ledger lines in a date range.
func (s *Store) StatementBetween(ctx context.Context, userID string, from, to time.Time) ([]StatementRow, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.txn_id::text, a.code, e.amount_kobo, COALESCE(e.memo, ''), e.created_at
		FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.user_id = $1::uuid AND e.created_at >= $2 AND e.created_at < $3
		ORDER BY e.id`, userID, from, to.Add(24*time.Hour))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []StatementRow{}
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.ID, &r.TxnID, &r.Account, &r.AmountKobo, &r.Memo, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func joinAnd(parts []string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += " AND "
		}
		out += p
	}
	return out
}
