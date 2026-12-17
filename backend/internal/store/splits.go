package store

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jerryjuche/paysplit/backend/internal/core/splitter"
)

// PreviewItem is one planned allocation.
type PreviewItem struct {
	RuleID           string `json:"rule_id,omitempty"`
	Name             string `json:"name"`
	Destination      string `json:"destination"`
	AllocationMethod string `json:"allocation_method"`
	ValueBps         int64  `json:"value_bps"`
	AmountKobo       int64  `json:"amount_kobo"`
	RequestedKobo    int64  `json:"requested_kobo"`
	AvailableKobo    int64  `json:"available_kobo"`
	Status           string `json:"status"`
	SkipReason       string `json:"skip_reason,omitempty"`
	Priority         int    `json:"priority"`
	WalletID         string `json:"wallet_id,omitempty"`
	AccountNumber    string `json:"account_number,omitempty"`
	BankCode         string `json:"bank_code,omitempty"`
}

// SplitPreview is a read-only simulation of run-now.
type SplitPreview struct {
	SalaryAvailableKobo int64         `json:"salary_available_kobo"`
	AllocatedKobo       int64         `json:"allocated_kobo"`
	RemainderKobo       int64         `json:"remainder_kobo"`
	Items               []PreviewItem `json:"items"`
}

// PendingPayout is a transfer that must go to Paystack after commit.
type PendingPayout struct {
	TransactionID string `json:"transaction_id"`
	Reference     string `json:"reference"`
	RecipientCode string `json:"recipient_code,omitempty"`
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
	AccountName   string `json:"account_name"`
	AmountKobo    int64  `json:"amount_kobo"`
}

// RunNowResult summarises one run-now execution.
type RunNowResult struct {
	RunID         string          `json:"split_run_id"`
	TotalKobo     int64           `json:"total_kobo"`
	AllocatedKobo int64           `json:"allocated_kobo"`
	RemainderKobo int64           `json:"remainder_kobo"`
	Allocations   int             `json:"allocations"`
	Skipped       int             `json:"skipped"`
	Status        string          `json:"status"`
	Payouts       []PendingPayout `json:"-"`
	Replayed      bool            `json:"replayed"`
}

// SalaryBalance is the unallocated salary of a user.
func (s *Store) SalaryBalance(ctx context.Context, userID string) (int64, error) {
	var balance int64
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount_kobo), 0)
		FROM ledger_entries e
		JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.code = $1`, SalaryCollectionAccount(userID)).Scan(&balance)
	return balance, err
}

func planItems(balance int64, rules []SplitRule) ([]PreviewItem, int64) {
	coreRules := make([]splitter.Rule, 0, len(rules))
	byID := make(map[string]SplitRule, len(rules))
	for _, r := range rules {
		byID[r.ID] = r
		coreRules = append(coreRules, splitter.Rule{
			ID:               r.ID,
			Name:             r.Name,
			Priority:         r.Priority,
			ValueBps:         r.ValueBps,
			AllocationMethod: r.AllocationMethod,
			AmountKobo:       r.AmountKobo,
			Destination:      splitter.Destination(r.Destination),
			AccountName:      r.AccountName,
			AccountNumber:    r.AccountNumber,
			BankCode:         r.BankCode,
			CreatedAt:        r.CreatedAt,
		})
	}
	plan, err := splitter.Build(balance, coreRules, splitter.Name{Type: splitter.Save, Label: "Savings"})
	if err != nil {
		return []PreviewItem{}, 0
	}

	items := make([]PreviewItem, 0, len(plan.Allocations))
	for _, a := range plan.Allocations {
		if a.Kind == "remainder" {
			continue
		}
		r := byID[a.RuleID]
		method := r.AllocationMethod
		if method == "" {
			method = "percentage"
		}
		items = append(items, PreviewItem{
			RuleID: a.RuleID, Name: a.Name, Destination: string(a.Type),
			AllocationMethod: method, ValueBps: r.ValueBps, AmountKobo: a.AmountKobo,
			RequestedKobo: a.RequestedKobo, AvailableKobo: a.AvailableKobo,
			Status: a.Status, SkipReason: a.SkipReason, Priority: a.Priority, WalletID: r.WalletID,
			AccountNumber: a.AccountNumber, BankCode: a.BankCode,
		})
	}
	return items, plan.AllocatedKobo
}

// PreviewSplit simulates run-now without writing anything.
func (s *Store) PreviewSplit(ctx context.Context, userID string) (SplitPreview, error) {
	balance, err := s.SalaryBalance(ctx, userID)
	if err != nil {
		return SplitPreview{}, err
	}
	rules, err := s.ListRulesFiltered(ctx, userID, RuleStatusActive)
	if err != nil {
		return SplitPreview{}, err
	}
	items, allocated := planItems(balance, rules)
	return SplitPreview{
		SalaryAvailableKobo: balance,
		AllocatedKobo:       allocated,
		RemainderKobo:       balance - allocated,
		Items:               items,
	}, nil
}

// RunNow splits the unallocated salary using the active rules.
func (s *Store) RunNow(ctx context.Context, userID, key string) (RunNowResult, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return RunNowResult{}, errors.New("store: idempotency key is required")
	}
	endpoint := "splits:run-now"
	hash := sha256.Sum256([]byte(endpoint + ":" + key))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RunNowResult{}, err
	}
	defer tx.Rollback(ctx)

	var inserted bool
	err = tx.QueryRow(ctx, `
		INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT DO NOTHING
		RETURNING true`, userID, endpoint, key, fmt.Sprintf("%x", hash[:])).Scan(&inserted)
	if err != nil {
		if !isNotFound(err) {
			return RunNowResult{}, err
		}
		var status string
		var body []byte
		if err := tx.QueryRow(ctx, `
			SELECT status, COALESCE(response, 'null'::jsonb) FROM idempotency_keys
			WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`, userID, endpoint, key).Scan(&status, &body); err != nil {
			return RunNowResult{}, err
		}
		if status != "completed" {
			return RunNowResult{}, ErrMovementBusy
		}
		var prior RunNowResult
		if err := json.Unmarshal(body, &prior); err != nil {
			return RunNowResult{}, err
		}
		prior.Replayed = true
		return prior, nil
	}

	salaryAccount := SalaryCollectionAccount(userID)
	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger_accounts (code, kind, user_id)
		VALUES ($1, 'user', $2::uuid) ON CONFLICT (code) DO NOTHING`, salaryAccount, userID); err != nil {
		return RunNowResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		SELECT 1 FROM ledger_accounts WHERE code = $1 FOR UPDATE`, salaryAccount); err != nil {
		return RunNowResult{}, err
	}
	var balance int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount_kobo), 0)
		FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.code = $1`, salaryAccount).Scan(&balance); err != nil {
		return RunNowResult{}, err
	}
	if balance <= 0 {
		return RunNowResult{}, ErrInsufficientFunds
	}

	rules, err := activeRulesTx(ctx, tx, userID)
	if err != nil {
		return RunNowResult{}, err
	}
	items, allocated := planItems(balance, rules)
	if len(items) == 0 {
		return RunNowResult{}, errors.New("store: no active split rules")
	}

	successful, skipped, pendingPayouts := 0, 0, 0
	for _, item := range items {
		if item.Status == "skipped" || item.AmountKobo <= 0 {
			skipped++
			continue
		}
		successful++
		if item.Destination != "save" {
			pendingPayouts++
		}
	}
	runStatus := "successful"
	switch {
	case pendingPayouts > 0:
		runStatus = "pending"
	case skipped > 0 && successful == 0:
		runStatus = "failed"
	case skipped > 0:
		runStatus = "partially_completed"
	}

	var runID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO split_runs (salary_payment_id, user_id, total_kobo, allocated_kobo, remainder_kobo, status)
		VALUES (NULL, $1::uuid, $2, $3, $4, $5)
		RETURNING id::text`, userID, balance, allocated, balance-allocated, runStatus).Scan(&runID); err != nil {
		return RunNowResult{}, err
	}

	credits := map[string]int64{}
	result := RunNowResult{RunID: runID, TotalKobo: balance, AllocatedKobo: allocated,
		RemainderKobo: balance - allocated, Allocations: successful, Skipped: skipped,
		Status: runStatus, Payouts: []PendingPayout{}}

	for _, item := range items {
		allocStatus := item.Status
		if allocStatus == "success" && item.Destination != "save" {
			allocStatus = "pending"
		}
		var allocID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO split_allocations (split_run_id, split_rule_id, destination, name, amount_kobo,
				requested_kobo, available_kobo, status, skip_reason, kind, priority, account_number, bank_code, wallet_id)
			VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, 'rule', $10, NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, '')::uuid)
			RETURNING id::text`,
			runID, item.RuleID, item.Destination, item.Name, item.AmountKobo,
			item.RequestedKobo, item.AvailableKobo, allocStatus, item.SkipReason, item.Priority,
			item.AccountNumber, item.BankCode, item.WalletID).Scan(&allocID); err != nil {
			return RunNowResult{}, err
		}
		if item.Status == "skipped" || item.AmountKobo <= 0 {
			continue
		}

		reference := transferReference(allocID)
		if item.Destination == "save" {
			account := SavingsAccount(userID)
			if item.WalletID != "" {
				var owner string
				if err := tx.QueryRow(ctx, `
					SELECT user_id::text FROM wallets
					WHERE id = $1::uuid AND deleted_at IS NULL FOR UPDATE`, item.WalletID).Scan(&owner); err != nil {
					if isNotFound(err) {
						return RunNowResult{}, ErrWalletNotFound
					}
					return RunNowResult{}, err
				}
				if owner != userID {
					return RunNowResult{}, ErrWalletNotFound
				}
				account = WalletLedgerAccount(userID, item.WalletID)
				if _, err := tx.Exec(ctx, `
					INSERT INTO ledger_accounts (code, kind, user_id) VALUES ($1, 'user', $2::uuid)
					ON CONFLICT (code) DO NOTHING`, account, userID); err != nil {
					return RunNowResult{}, err
				}
			}
			credits[account] += item.AmountKobo
			if _, err := insertTransaction(ctx, tx, userID, "split", "success", item.AmountKobo, reference,
				"", "Split to "+item.Name, item.WalletID, "", runID); err != nil {
				return RunNowResult{}, err
			}
			continue
		}

		// transfer or bills
		credits[AccountPayoutPending] += item.AmountKobo

		recipientCode, accountName, beneficiaryID := "", "", ""
		if b, err := findBeneficiaryTx(ctx, tx, userID, item.AccountNumber, item.BankCode); err == nil {
			recipientCode, accountName, beneficiaryID = b.RecipientCode, b.AccountName, b.ID
		} else if !errors.Is(err, ErrNotFound) {
			return RunNowResult{}, err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO transfers (split_run_id, allocation_id, user_id, idempotency_ref, provider,
				amount_kobo, account_number, bank_code, account_name, recipient_code, source_account)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'paystack', $5, $6, $7, NULLIF($8, ''), $9, $10)`,
			runID, allocID, userID, reference, item.AmountKobo,
			item.AccountNumber, item.BankCode, accountName, recipientCode, salaryAccount); err != nil {
			return RunNowResult{}, err
		}

		txnID, err := insertTransaction(ctx, tx, userID, item.Destination, "pending", item.AmountKobo,
			reference, "", "Payout to "+item.Name, "", beneficiaryID, runID)
		if err != nil {
			return RunNowResult{}, err
		}
		result.Payouts = append(result.Payouts, PendingPayout{
			TransactionID: txnID, Reference: reference, RecipientCode: recipientCode,
			AccountNumber: item.AccountNumber, BankCode: item.BankCode,
			AccountName: accountName, AmountKobo: item.AmountKobo,
		})
	}

	if allocated > 0 {
		entries := []ledgerEntry{{AccountCode: salaryAccount, AmountKobo: -allocated, Memo: "Run now " + runID}}
		for code, amount := range credits {
			entries = append(entries, ledgerEntry{AccountCode: code, AmountKobo: amount, Memo: "Run now " + runID})
		}
		if err := applyLedgerTx(ctx, tx, ledgerTxn{Ref: runID, Memo: "Run now split", Entries: entries}); err != nil {
			return RunNowResult{}, err
		}
	}

	body, err := json.Marshal(result)
	if err != nil {
		return RunNowResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE idempotency_keys SET status = 'completed', response = $4, completed_at = now()
		WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`, userID, endpoint, key, body); err != nil {
		return RunNowResult{}, err
	}
	if err := insertEventTx(ctx, tx, userID, "user", "money.updated", map[string]any{
		"reason": "run_now", "run_id": runID, "status": runStatus,
	}); err != nil {
		return RunNowResult{}, err
	}
	if err := insertEventTx(ctx, tx, userID, "admin", "admin.updated", map[string]any{
		"reason": "run_now", "user_id": userID, "run_id": runID,
	}); err != nil {
		return RunNowResult{}, err
	}

	money := func(kobo int64) string { return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100) }
	var emailBody strings.Builder
	emailBody.WriteString("<p>Your manual split is complete:</p><ul>")
	for _, item := range items {
		if item.Status == "skipped" || item.AmountKobo <= 0 {
			continue
		}
		fmt.Fprintf(&emailBody, "<li>%s: %s</li>", html.EscapeString(item.Name), money(item.AmountKobo))
	}
	emailBody.WriteString("</ul>")
	fmt.Fprintf(&emailBody, "<p>Total: %s. Status: %s.</p>", money(balance), html.EscapeString(runStatus))
	if err := s.queueEmailTx(ctx, tx, userID, "notify_splits", "Your split is complete", emailBody.String()); err != nil {
		return RunNowResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return RunNowResult{}, err
	}
	return result, nil
}

func findBeneficiaryTx(ctx context.Context, tx pgx.Tx, userID, accountNumber, bankCode string) (Beneficiary, error) {
	return scanBeneficiary(tx.QueryRow(ctx, `SELECT `+beneficiaryColumns+`
		FROM beneficiaries
		WHERE user_id = $1::uuid AND account_number = $2 AND bank_code = $3 AND deleted_at IS NULL`,
		userID, accountNumber, bankCode))
}

func insertTransaction(ctx context.Context, tx pgx.Tx, userID, typ, status string, amount int64, reference, providerRef, memo, walletID, beneficiaryID, runID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO transactions (user_id, type, status, amount_kobo, reference, provider_ref, memo, wallet_id, beneficiary_id, split_run_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::uuid, NULLIF($9, '')::uuid, NULLIF($10, '')::uuid)
		RETURNING id::text`, userID, typ, status, amount, reference, providerRef, memo, walletID, beneficiaryID, runID).Scan(&id)
	return id, err
}

// SplitRunSummary is one row of split history.
type SplitRunSummary struct {
	ID            string    `json:"id"`
	TotalKobo     int64     `json:"total_kobo"`
	AllocatedKobo int64     `json:"allocated_kobo"`
	RemainderKobo int64     `json:"remainder_kobo"`
	WalletKobo    int64     `json:"wallet_kobo"`
	TransfersKobo int64     `json:"transfers_kobo"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// ListSplitRuns returns recent runs of a user.
func (s *Store) ListSplitRuns(ctx context.Context, userID string, limit int) ([]SplitRunSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.total_kobo, r.allocated_kobo, r.remainder_kobo,
			COALESCE(a.wallet_kobo, 0), COALESCE(a.transfers_kobo, 0),
			r.status, r.created_at
		FROM split_runs r
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination = 'save' AND status = 'success' AND kind = 'rule'), 0) AS wallet_kobo,
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination IN ('transfer', 'bills') AND status = 'success'), 0) AS transfers_kobo
			FROM split_allocations WHERE split_run_id = r.id
		) a ON true
		WHERE r.user_id = $1::uuid ORDER BY r.created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SplitRunSummary{}
	for rows.Next() {
		var r SplitRunSummary
		if err := rows.Scan(&r.ID, &r.TotalKobo, &r.AllocatedKobo, &r.RemainderKobo,
			&r.WalletKobo, &r.TransfersKobo, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
