package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// SplitRule is one saved destination rule.
type SplitRule struct {
	ID            string    `json:"id,omitempty"`
	Name          string    `json:"name"`
	Destination   string    `json:"destination"`
	ValueBps      int64     `json:"value_bps"`
	Priority      int       `json:"priority"`
	AccountName   string    `json:"account_name,omitempty"`
	AccountNumber string    `json:"account_number,omitempty"`
	BankCode      string    `json:"bank_code,omitempty"`
	BankName      string    `json:"bank_name,omitempty"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"created_at,omitempty"`
}

const ruleColumns = `id::text, name, destination, value_bps, priority,
	COALESCE(account_name, ''), COALESCE(account_number, ''), COALESCE(bank_code, ''), COALESCE(bank_name, ''),
	active, created_at`

func scanRule(row rowScanner) (SplitRule, error) {
	var r SplitRule
	err := row.Scan(&r.ID, &r.Name, &r.Destination, &r.ValueBps, &r.Priority,
		&r.AccountName, &r.AccountNumber, &r.BankCode, &r.BankName, &r.Active, &r.CreatedAt)
	if isNotFound(err) {
		return SplitRule{}, ErrNotFound
	}
	return r, err
}

// ListRules returns active and inactive rules in execution order.
func (s *Store) ListRules(ctx context.Context, userID string) ([]SplitRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+ruleColumns+` FROM split_rules
		WHERE user_id = $1::uuid ORDER BY priority, created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SplitRule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReplaceRules swaps the whole set in one transaction, so the sum is always valid.
func (s *Store) ReplaceRules(ctx context.Context, userID string, rules []SplitRule) ([]SplitRule, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM split_rules WHERE user_id = $1::uuid`, userID); err != nil {
		return nil, err
	}

	for _, r := range rules {
		if _, err := tx.Exec(ctx, `
			INSERT INTO split_rules (user_id, name, destination, value_bps, priority,
				account_name, account_number, bank_code, bank_name, active)
			VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), $10)`,
			userID, r.Name, r.Destination, r.ValueBps, r.Priority,
			r.AccountName, r.AccountNumber, r.BankCode, r.BankName, r.Active); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return s.ListRules(ctx, userID)
}

// CreateRule adds one rule.
func (s *Store) CreateRule(ctx context.Context, userID string, r SplitRule) (SplitRule, error) {
	var out SplitRule
	err := s.pool.QueryRow(ctx, `
		INSERT INTO split_rules (user_id, name, destination, value_bps, priority,
			account_name, account_number, bank_code, bank_name, active)
		VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6, ''), NULLIF($7, ''), NULLIF($8, ''), NULLIF($9, ''), $10)
		RETURNING `+ruleColumns,
		userID, r.Name, r.Destination, r.ValueBps, r.Priority,
		r.AccountName, r.AccountNumber, r.BankCode, r.BankName, r.Active).
		Scan(&out.ID, &out.Name, &out.Destination, &out.ValueBps, &out.Priority,
			&out.AccountName, &out.AccountNumber, &out.BankCode, &out.BankName, &out.Active, &out.CreatedAt)
	return out, err
}

// DeleteRule removes one rule.
func (s *Store) DeleteRule(ctx context.Context, userID, ruleID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM split_rules WHERE id = $1::uuid AND user_id = $2::uuid`, ruleID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// activeRulesTx loads the rules used by one salary split, inside the money tx.
func activeRulesTx(ctx context.Context, tx pgx.Tx, userID string) ([]SplitRule, error) {
	rows, err := tx.Query(ctx, `
		SELECT `+ruleColumns+` FROM split_rules
		WHERE user_id = $1::uuid AND active = true
		ORDER BY priority, created_at
		FOR SHARE`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []SplitRule
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRule returns a split rule by userID and ruleID.
func (s *Store) GetRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	var r SplitRule
	err := s.pool.QueryRow(ctx, `
		SELECT `+ruleColumns+` FROM split_rules WHERE id = $1::uuid AND user_id = $2::uuid`, ruleID, userID).
		Scan(&r.ID, &r.Name, &r.Destination, &r.ValueBps, &r.Priority,
		&r.AccountName, &r.AccountNumber, &r.BankCode, &r.BankName, &r.Active, &r.CreatedAt)
	if isNotFound(err) || err != nil {
		return SplitRule{}, ErrNotFound
	}
	return r, nil
}

// UpdateRule updates a split rule by userID and ruleID.
func (s *Store) UpdateRule(ctx context.Context, userID string, r SplitRule) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE split_rules SET name = COALESCE($1, name),
			value_bps = COALESCE($2, value_bps),
			account_name = COALESCE($3, account_name),
			account_number = COALESCE($4, account_number),
			bank_code = COALESCE($5, bank_code),
			bank_name = COALESCE($6, bank_name),
			active = $7
		WHERE id = $8::uuid AND user_id = $9::uuid`, r.Name, r.ValueBps,
		r.AccountName, r.AccountNumber, r.BankCode, r.BankName, r.Active, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDeleteRule marks a rule as deleted (preserves historical split_run_items).
func (s *Store) SoftDeleteRule(ctx context.Context, userID, ruleID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE split_rules SET deleted_at = now() WHERE id = $1::uuid AND user_id = $2::uuid`, ruleID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
