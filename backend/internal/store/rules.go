package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Rule statuses.
const (
	RuleStatusDraft  = "draft"
	RuleStatusActive = "active"
	RuleStatusPaused = "paused"
)

// SplitRule is one saved destination rule.
type SplitRule struct {
	ID               string    `json:"id,omitempty"`
	Name             string    `json:"name"`
	Destination      string    `json:"destination"`
	AllocationMethod string    `json:"allocation_method"`
	ValueBps         int64     `json:"value_bps"`
	AmountKobo       int64     `json:"amount_kobo,omitempty"`
	Priority         int       `json:"priority"`
	AccountName      string    `json:"account_name,omitempty"`
	AccountNumber    string    `json:"account_number,omitempty"`
	BankCode         string    `json:"bank_code,omitempty"`
	BankName         string    `json:"bank_name,omitempty"`
	WalletID         string    `json:"wallet_id,omitempty"`
	Status           string    `json:"status"`
	Active           bool      `json:"active"`
	CreatedAt        time.Time `json:"created_at,omitempty"`
}

// ErrInvalidRuleStatus is returned for unknown status values.
var ErrInvalidRuleStatus = errors.New("store: invalid rule status")

// NormalizeRuleStatus maps user input to a stored status. Empty means "all".
func NormalizeRuleStatus(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "all":
		return "", nil
	case RuleStatusDraft:
		return RuleStatusDraft, nil
	case RuleStatusActive:
		return RuleStatusActive, nil
	case RuleStatusPaused:
		return RuleStatusPaused, nil
	default:
		return "", ErrInvalidRuleStatus
	}
}

// RuleStatusFromActive is the fallback for old callers that only send the boolean.
func RuleStatusFromActive(active bool) string {
	if active {
		return RuleStatusActive
	}
	return RuleStatusPaused
}

const ruleColumns = `id::text, name, destination, allocation_method, value_bps, fixed_amount_kobo, priority,
	COALESCE(account_name, ''), COALESCE(account_number, ''), COALESCE(bank_code, ''), COALESCE(bank_name, ''),
	COALESCE(wallet_id::text, ''), status, active, created_at`

func scanRule(row rowScanner) (SplitRule, error) {
	var r SplitRule
	err := row.Scan(&r.ID, &r.Name, &r.Destination, &r.AllocationMethod, &r.ValueBps, &r.AmountKobo, &r.Priority,
		&r.AccountName, &r.AccountNumber, &r.BankCode, &r.BankName,
		&r.WalletID, &r.Status, &r.Active, &r.CreatedAt)
	if isNotFound(err) {
		return SplitRule{}, ErrNotFound
	}
	return r, err
}

// ListRules returns every live rule in execution order.
func (s *Store) ListRules(ctx context.Context, userID string) ([]SplitRule, error) {
	return s.ListRulesFiltered(ctx, userID, "")
}

// ListRulesFiltered returns live rules, optionally filtered by status.
func (s *Store) ListRulesFiltered(ctx context.Context, userID, status string) ([]SplitRule, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+ruleColumns+` FROM split_rules
		WHERE user_id = $1::uuid AND deleted_at IS NULL
		  AND ($2::text = '' OR status = $2::text)
		ORDER BY priority ASC, created_at ASC, id ASC`, userID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SplitRule{}
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRule returns one live rule of the user.
func (s *Store) GetRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	return scanRule(s.pool.QueryRow(ctx, `
		SELECT `+ruleColumns+` FROM split_rules
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL`, ruleID, userID))
}

// RuleDestinationExists reports whether another live rule already targets the same place.
// A linked wallet or the same payout account counts as the same destination.
func (s *Store) RuleDestinationExists(ctx context.Context, userID string, r SplitRule) (bool, error) {
	return s.RuleDestinationExistsExcept(ctx, userID, r, "")
}

// RuleDestinationExistsExcept is RuleDestinationExists while ignoring one rule,
// so an update does not conflict with itself.
func (s *Store) RuleDestinationExistsExcept(ctx context.Context, userID string, r SplitRule, excludeID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM split_rules
			WHERE user_id = $1::uuid AND deleted_at IS NULL
			  AND ($6::text = '' OR id <> NULLIF($6, '')::uuid)
			  AND (
				($2::text <> '' AND wallet_id = NULLIF($2, '')::uuid)
				OR (
					destination = $3
					AND lower(COALESCE(account_number, '')) = lower($4)
					AND lower(COALESCE(bank_code, '')) = lower($5)
				)
			  )
		)`, userID, r.WalletID, r.Destination, r.AccountNumber, r.BankCode, excludeID).Scan(&exists)
	return exists, err
}

// WalletOwnedByUser reports whether a live wallet belongs to the user.
func (s *Store) WalletOwnedByUser(ctx context.Context, userID, walletID string) (bool, error) {
	if !validUUID(walletID) || !validUUID(userID) {
		return false, nil
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM wallets
			WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		)`, walletID, userID).Scan(&exists)
	return exists, err
}

// CreateRule adds one rule.
func (s *Store) CreateRule(ctx context.Context, userID string, r SplitRule) (SplitRule, error) {
	if r.Status == "" {
		r.Status = RuleStatusFromActive(r.Active)
	}
	r.Active = r.Status == RuleStatusActive
	if r.AllocationMethod == "" {
		if r.AmountKobo > 0 {
			r.AllocationMethod = "fixed"
		} else {
			r.AllocationMethod = "percentage"
		}
	}
	return scanRule(s.pool.QueryRow(ctx, `
		INSERT INTO split_rules (user_id, name, destination, allocation_method, value_bps, fixed_amount_kobo, priority,
			account_name, account_number, bank_code, bank_name, wallet_id, status, active)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''),
			NULLIF($12, '')::uuid, $13, $14)
		RETURNING `+ruleColumns,
		userID, r.Name, r.Destination, r.AllocationMethod, r.ValueBps, r.AmountKobo, r.Priority,
		r.AccountName, r.AccountNumber, r.BankCode, r.BankName,
		r.WalletID, r.Status, r.Active))
}

// ReplaceRules swaps the whole set in one transaction, so the sum is always valid.
func (s *Store) ReplaceRules(ctx context.Context, userID string, rules []SplitRule) ([]SplitRule, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE split_rules SET deleted_at = now(), status = 'paused', active = false, updated_at = now()
		WHERE user_id = $1::uuid AND deleted_at IS NULL`, userID); err != nil {
		return nil, err
	}

	for _, r := range rules {
		status := r.Status
		if status == "" {
			status = RuleStatusFromActive(r.Active)
		}
		active := status == RuleStatusActive
		method := r.AllocationMethod
		if method == "" {
			if r.AmountKobo > 0 {
				method = "fixed"
			} else {
				method = "percentage"
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO split_rules (user_id, name, destination, allocation_method, value_bps, fixed_amount_kobo, priority,
				account_name, account_number, bank_code, bank_name, wallet_id, status, active)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''),
				NULLIF($12, '')::uuid, $13, $14)`,
			userID, r.Name, r.Destination, method, r.ValueBps, r.AmountKobo, r.Priority,
			r.AccountName, r.AccountNumber, r.BankCode, r.BankName,
			r.WalletID, status, active); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListRules(ctx, userID)
}

// UpdateRule applies a partial update to a live rule.
func (s *Store) UpdateRule(ctx context.Context, userID, ruleID string, r SplitRule) (SplitRule, error) {
	method := r.AllocationMethod
	if method == "" && r.AmountKobo > 0 {
		method = "fixed"
	}
	return scanRule(s.pool.QueryRow(ctx, `
		UPDATE split_rules SET
			name = COALESCE(NULLIF($3, ''), name),
			value_bps = CASE
				WHEN $10 = 'fixed' THEN 0
				WHEN $4 > 0 THEN $4
				ELSE value_bps END,
			fixed_amount_kobo = CASE
				WHEN $10 = 'percentage' THEN 0
				WHEN $10 = 'fixed' THEN $11
				ELSE fixed_amount_kobo END,
			allocation_method = COALESCE(NULLIF($10, ''), allocation_method),
			priority = CASE WHEN $12 > 0 THEN $12 ELSE priority END,
			account_name = COALESCE(NULLIF($5, ''), account_name),
			account_number = COALESCE(NULLIF($6, ''), account_number),
			bank_code = COALESCE(NULLIF($7, ''), bank_code),
			bank_name = COALESCE(NULLIF($8, ''), bank_name),
			wallet_id = COALESCE(NULLIF($9, '')::uuid, wallet_id),
			updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING `+ruleColumns,
		ruleID, userID, r.Name, r.ValueBps, r.AccountName, r.AccountNumber,
		r.BankCode, r.BankName, r.WalletID, method, r.AmountKobo, r.Priority))
}

// RuleExecution is one recorded execution of a rule (FR-17).
type RuleExecution struct {
	RunID         string    `json:"run_id"`
	RunCreatedAt  time.Time `json:"run_created_at"`
	RunStatus     string    `json:"run_status"`
	Destination   string    `json:"destination"`
	Name          string    `json:"name"`
	AmountKobo    int64     `json:"amount_kobo"`
	RequestedKobo int64     `json:"requested_kobo"`
	AvailableKobo int64     `json:"available_kobo"`
	Status        string    `json:"status"`
	SkipReason    string    `json:"skip_reason,omitempty"`
	Priority      int       `json:"priority"`
}

// ListRuleHistory returns recent split executions for one rule of a user.
func (s *Store) ListRuleHistory(ctx context.Context, userID, ruleID string, limit int) ([]RuleExecution, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.created_at, r.status, a.destination, a.name,
			a.amount_kobo, a.requested_kobo, a.available_kobo, a.status,
			COALESCE(a.skip_reason, ''), a.priority
		FROM split_allocations a
		JOIN split_runs r ON r.id = a.split_run_id
		WHERE r.user_id = $1::uuid AND a.split_rule_id = $2::uuid
		ORDER BY r.created_at DESC LIMIT $3`, userID, ruleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RuleExecution{}
	for rows.Next() {
		var e RuleExecution
		if err := rows.Scan(&e.RunID, &e.RunCreatedAt, &e.RunStatus, &e.Destination, &e.Name,
			&e.AmountKobo, &e.RequestedKobo, &e.AvailableKobo, &e.Status, &e.SkipReason, &e.Priority); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ActiveRuleBpsTotal sums active rule percentages, optionally leaving one rule out.
func (s *Store) ActiveRuleBpsTotal(ctx context.Context, userID, excludeRuleID string) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(value_bps), 0) FROM split_rules
		WHERE user_id = $1::uuid AND deleted_at IS NULL AND status = 'active'
		  AND ($2 = '' OR id <> $2::uuid)`, userID, excludeRuleID).Scan(&total)
	return total, err
}

func (s *Store) setRuleStatus(ctx context.Context, userID, ruleID, status string) (SplitRule, error) {
	if status == RuleStatusActive {
		// The sum check and the write must see the same rows.
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return SplitRule{}, err
		}
		defer tx.Rollback(ctx)

		var valueBps int64
		err = tx.QueryRow(ctx, `
			SELECT value_bps FROM split_rules
			WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
			FOR UPDATE`, ruleID, userID).Scan(&valueBps)
		if isNotFound(err) {
			return SplitRule{}, ErrNotFound
		}
		if err != nil {
			return SplitRule{}, err
		}

		rows, err := tx.Query(ctx, `
			SELECT value_bps FROM split_rules
			WHERE user_id = $1::uuid AND deleted_at IS NULL AND status = 'active'
			  AND id <> $2::uuid
			FOR UPDATE`, userID, ruleID)
		if err != nil {
			return SplitRule{}, err
		}
		var total int64
		for rows.Next() {
			var bps int64
			if err := rows.Scan(&bps); err != nil {
				rows.Close()
				return SplitRule{}, err
			}
			total += bps
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return SplitRule{}, err
		}
		if total+valueBps > 10000 {
			return SplitRule{}, ErrPercentTotalExceeded
		}

		var out SplitRule
		err = tx.QueryRow(ctx, `
			UPDATE split_rules SET status = $3, active = true, updated_at = now()
			WHERE id = $1::uuid AND user_id = $2::uuid
			RETURNING `+ruleColumns, ruleID, userID, status).Scan(
			&out.ID, &out.Name, &out.Destination, &out.AllocationMethod, &out.ValueBps, &out.AmountKobo, &out.Priority,
			&out.AccountName, &out.AccountNumber, &out.BankCode, &out.BankName,
			&out.WalletID, &out.Status, &out.Active, &out.CreatedAt)
		if err != nil {
			return SplitRule{}, err
		}
		return out, tx.Commit(ctx)
	}

	return scanRule(s.pool.QueryRow(ctx, `
		UPDATE split_rules SET status = $3, active = false, updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		RETURNING `+ruleColumns, ruleID, userID, status))
}

// ActivateRule sets a rule to active after the 100% check.
func (s *Store) ActivateRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	return s.setRuleStatus(ctx, userID, ruleID, RuleStatusActive)
}

// PauseRule sets a rule to paused.
func (s *Store) PauseRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	return s.setRuleStatus(ctx, userID, ruleID, RuleStatusPaused)
}

// ResumeRule sets a paused rule back to active after the 100% check.
func (s *Store) ResumeRule(ctx context.Context, userID, ruleID string) (SplitRule, error) {
	return s.setRuleStatus(ctx, userID, ruleID, RuleStatusActive)
}

// SoftDeleteRule marks a rule as deleted and keeps split_run_items history.
func (s *Store) SoftDeleteRule(ctx context.Context, userID, ruleID string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE split_rules SET deleted_at = now(), status = 'paused', active = false, updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL`, ruleID, userID)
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
		WHERE user_id = $1::uuid AND status = 'active' AND deleted_at IS NULL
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
