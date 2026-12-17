package store

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/jerryjuche/paysplit/backend/internal/core/splitter"
)

// VirtualAccount is the salary collection account.
type VirtualAccount struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	Provider      string    `json:"provider"`
	ProviderRef   string    `json:"provider_ref,omitempty"`
	AccountNumber string    `json:"account_number"`
	AccountName   string    `json:"account_name"`
	BankName      string    `json:"bank_name"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// SaveVirtualAccount stores a new account. One account per user.
func (s *Store) SaveVirtualAccount(ctx context.Context, va VirtualAccount) (VirtualAccount, error) {
	var out VirtualAccount
	err := s.pool.QueryRow(ctx, `
		INSERT INTO virtual_accounts (user_id, provider, provider_ref, account_number, account_name, bank_name, status)
		VALUES ($1::uuid, $2, NULLIF($3, ''), $4, $5, $6, $7)
		RETURNING id::text, user_id::text, provider, COALESCE(provider_ref, ''), account_number, account_name, bank_name, status, created_at`,
		va.UserID, va.Provider, va.ProviderRef, va.AccountNumber, va.AccountName, va.BankName, va.Status).
		Scan(&out.ID, &out.UserID, &out.Provider, &out.ProviderRef, &out.AccountNumber,
			&out.AccountName, &out.BankName, &out.Status, &out.CreatedAt)
	if isUnique(err) {
		return VirtualAccount{}, ErrDuplicate
	}
	return out, err
}

// VirtualAccountByUser returns the user's account.
func (s *Store) VirtualAccountByUser(ctx context.Context, userID string) (VirtualAccount, error) {
	return s.scanVirtualAccount(s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, provider, COALESCE(provider_ref, ''), account_number, account_name, bank_name, status, created_at
		FROM virtual_accounts WHERE user_id = $1::uuid AND status = 'active'
		ORDER BY created_at DESC LIMIT 1`, userID))
}

// VirtualAccountByNumber finds the owner of an incoming payment.
func (s *Store) VirtualAccountByNumber(ctx context.Context, provider, number string) (VirtualAccount, error) {
	return s.scanVirtualAccount(s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, provider, COALESCE(provider_ref, ''), account_number, account_name, bank_name, status, created_at
		FROM virtual_accounts WHERE provider = $1 AND account_number = $2 AND status = 'active'`, provider, number))
}

// VirtualAccountByCustomerCode finds the account by Paystack customer code.
func (s *Store) VirtualAccountByCustomerCode(ctx context.Context, provider, customerCode string) (VirtualAccount, error) {
	return s.scanVirtualAccount(s.pool.QueryRow(ctx, `
		SELECT id::text, user_id::text, provider, COALESCE(provider_ref, ''), account_number, account_name, bank_name, status, created_at
		FROM virtual_accounts WHERE provider = $1 AND provider_ref = $2 AND status = 'active'`, provider, customerCode))
}

func (s *Store) scanVirtualAccount(row rowScanner) (VirtualAccount, error) {
	var va VirtualAccount
	err := row.Scan(&va.ID, &va.UserID, &va.Provider, &va.ProviderRef, &va.AccountNumber,
		&va.AccountName, &va.BankName, &va.Status, &va.CreatedAt)
	if isNotFound(err) {
		return VirtualAccount{}, ErrNotFound
	}
	return va, err
}

// SalaryInput is one incoming salary.
type SalaryInput struct {
	UserID           string
	VirtualAccountID string
	Provider         string
	ProviderRef      string
	AmountKobo       int64
	SenderName       string
}

// Allocation is one line of a split run.
type Allocation struct {
	ID            string `json:"id"`
	SplitRuleID   string `json:"split_rule_id,omitempty"`
	Destination   string `json:"destination"`
	Name          string `json:"name"`
	AmountKobo    int64  `json:"amount_kobo"`
	RequestedKobo int64  `json:"requested_kobo"`
	AvailableKobo int64  `json:"available_kobo"`
	Status        string `json:"status"`
	SkipReason    string `json:"skip_reason,omitempty"`
	Kind          string `json:"kind"`
	Priority      int    `json:"priority"`
	AccountNumber string `json:"account_number,omitempty"`
	BankCode      string `json:"bank_code,omitempty"`
	WalletID      string `json:"wallet_id,omitempty"`
	BeneficiaryID string `json:"beneficiary_id,omitempty"`
}

// SplitRun is the result of one salary split.
type SplitRun struct {
	ID            string       `json:"id"`
	SalaryPayment string       `json:"salary_payment_id"`
	UserID        string       `json:"user_id"`
	TotalKobo     int64        `json:"total_kobo"`
	AllocatedKobo int64        `json:"allocated_kobo"`
	RemainderKobo int64        `json:"remainder_kobo"`
	WalletKobo    int64        `json:"wallet_kobo"`
	TransfersKobo int64        `json:"transfers_kobo"`
	Status        string       `json:"status"`
	Source        string       `json:"source,omitempty"`
	ProviderRef   string       `json:"provider_ref,omitempty"`
	AdminID       string       `json:"admin_id,omitempty"`
	AdminEmail    string       `json:"admin_email,omitempty"`
	UserEmail     string       `json:"user_email,omitempty"`
	UserName      string       `json:"user_name,omitempty"`
	CreatedAt     time.Time    `json:"created_at"`
	Allocations   []Allocation `json:"allocations"`
}

// ProcessSalary runs the split for one salary inside a single transaction.
// A duplicate provider reference returns ErrDuplicate and moves no money.
func (s *Store) ProcessSalary(ctx context.Context, in SalaryInput) (SplitRun, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return SplitRun{}, err
	}
	defer tx.Rollback(ctx)

	var paymentID string
	err = tx.QueryRow(ctx, `
		INSERT INTO salary_payments (user_id, virtual_account_id, provider, provider_ref, amount_kobo, sender_name)
		VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, NULLIF($6, ''))
		RETURNING id::text`,
		in.UserID, in.VirtualAccountID, in.Provider, in.ProviderRef, in.AmountKobo, in.SenderName).Scan(&paymentID)
	if isUnique(err) {
		return SplitRun{}, ErrDuplicate
	}
	if err != nil {
		return SplitRun{}, err
	}

	// FR-06 / 9.5: saved configurations must not execute while required
	// verification is missing. The salary is still recorded and stays in the
	// salary account until the customer is eligible.
	var emailVerified, kycApproved bool
	if err := tx.QueryRow(ctx, `
		SELECT email_verified_at IS NOT NULL, kyc_status = 'approved'
		FROM users WHERE id = $1::uuid`, in.UserID).Scan(&emailVerified, &kycApproved); err != nil {
		return SplitRun{}, err
	}
	var rules []SplitRule
	if emailVerified && kycApproved {
		rules, err = activeRulesTx(ctx, tx, in.UserID)
		if err != nil {
			return SplitRun{}, err
		}
	}

	// planItems keeps each rule's wallet id, so save rules credit the right wallet.
	items, allocated := planItems(in.AmountKobo, rules)
	remainder := in.AmountKobo - allocated

	successfulRules, skippedRules, pendingPayouts := 0, 0, 0
	for _, item := range items {
		if item.Status == "skipped" || item.AmountKobo <= 0 {
			skippedRules++
			continue
		}
		successfulRules++
		if item.Destination != string(splitter.Save) {
			pendingPayouts++
		}
	}
	runStatus := "successful"
	switch {
	case pendingPayouts > 0:
		runStatus = "pending"
	case skippedRules > 0 && successfulRules == 0:
		runStatus = "failed"
	case skippedRules > 0:
		runStatus = "partially_completed"
	}

	var run SplitRun
	err = tx.QueryRow(ctx, `
		INSERT INTO split_runs (salary_payment_id, user_id, total_kobo, allocated_kobo, remainder_kobo, status)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING id::text, salary_payment_id::text, user_id::text, total_kobo, allocated_kobo, remainder_kobo, status, created_at`,
		paymentID, in.UserID, in.AmountKobo, allocated, remainder, runStatus).
		Scan(&run.ID, &run.SalaryPayment, &run.UserID, &run.TotalKobo, &run.AllocatedKobo,
			&run.RemainderKobo, &run.Status, &run.CreatedAt)
	if err != nil {
		return SplitRun{}, err
	}

	// Salary received is a first-class transaction so history and receipts show it.
	memo := "Salary received"
	if sender := strings.TrimSpace(in.SenderName); sender != "" {
		memo = "Salary from " + sender
	}
	if _, err := insertTransaction(ctx, tx, in.UserID, "salary", "success", in.AmountKobo,
		in.ProviderRef, in.ProviderRef, memo, "", "", run.ID); err != nil {
		return SplitRun{}, err
	}

	credits := make(map[string]int64, 4)
	salaryAccount := SalaryCollectionAccount(in.UserID)
	// The remainder stays in the salary account; it is not an allocation row.
	if remainder > 0 {
		credits[salaryAccount] += remainder
	}

	for _, a := range items {
		allocStatus := a.Status
		if allocStatus == "success" && a.Destination != string(splitter.Save) {
			allocStatus = "pending"
		}
		var allocID string
		err := tx.QueryRow(ctx, `
			INSERT INTO split_allocations (split_run_id, split_rule_id, destination, name, amount_kobo,
				requested_kobo, available_kobo, status, skip_reason, kind, priority, account_number, bank_code, wallet_id)
			VALUES ($1::uuid, NULLIF($2, '')::uuid, $3, $4, $5, $6, $7, $8, $9, 'rule', $10, NULLIF($11, ''), NULLIF($12, ''), NULLIF($13, '')::uuid)
			RETURNING id::text`,
			run.ID, a.RuleID, a.Destination, a.Name, a.AmountKobo,
			a.RequestedKobo, a.AvailableKobo, allocStatus, a.SkipReason, a.Priority,
			a.AccountNumber, a.BankCode, a.WalletID).Scan(&allocID)
		if err != nil {
			return SplitRun{}, err
		}

		run.Allocations = append(run.Allocations, Allocation{
			ID:            allocID,
			SplitRuleID:   a.RuleID,
			Destination:   a.Destination,
			Name:          a.Name,
			AmountKobo:    a.AmountKobo,
			RequestedKobo: a.RequestedKobo,
			AvailableKobo: a.AvailableKobo,
			Status:        allocStatus,
			SkipReason:    a.SkipReason,
			Kind:          "rule",
			Priority:      a.Priority,
			AccountNumber: a.AccountNumber,
			BankCode:      a.BankCode,
			WalletID:      a.WalletID,
		})
		if a.Status == "skipped" || a.AmountKobo <= 0 {
			continue
		}

		if a.Destination == string(splitter.Save) {
			account := SavingsAccount(in.UserID)
			if a.WalletID != "" {
				var owner string
				if err := tx.QueryRow(ctx, `
					SELECT user_id::text FROM wallets
					WHERE id = $1::uuid AND deleted_at IS NULL FOR UPDATE`, a.WalletID).Scan(&owner); err != nil {
					if isNotFound(err) {
						return SplitRun{}, ErrWalletNotFound
					}
					return SplitRun{}, err
				}
				if owner != in.UserID {
					return SplitRun{}, ErrWalletNotFound
				}
				account = WalletLedgerAccount(in.UserID, a.WalletID)
				if _, err := tx.Exec(ctx, `
					INSERT INTO ledger_accounts (code, kind, user_id) VALUES ($1, 'user', $2::uuid)
					ON CONFLICT (code) DO NOTHING`, account, in.UserID); err != nil {
					return SplitRun{}, err
				}
			}
			credits[account] += a.AmountKobo
			if _, err := insertTransaction(ctx, tx, in.UserID, "split", "success", a.AmountKobo,
				transferReference(allocID), "", "Split to "+a.Name, a.WalletID, "", run.ID); err != nil {
				return SplitRun{}, err
			}
			continue
		}

		// transfer or bills
		credits[AccountPayoutPending] += a.AmountKobo
		recipientCode, accountName, beneficiaryID := "", "", ""
		if b, err := findBeneficiaryTx(ctx, tx, in.UserID, a.AccountNumber, a.BankCode); err == nil {
			recipientCode, accountName, beneficiaryID = b.RecipientCode, b.AccountName, b.ID
		} else if !errors.Is(err, ErrNotFound) {
			return SplitRun{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO transfers (split_run_id, allocation_id, user_id, idempotency_ref, provider,
				amount_kobo, account_number, bank_code, account_name, recipient_code, source_account)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, 'paystack', $5, $6, $7, NULLIF($8, ''), $9, $10)`,
			run.ID, allocID, in.UserID, transferReference(allocID), a.AmountKobo,
			a.AccountNumber, a.BankCode, accountName, recipientCode, salaryAccount); err != nil {
			return SplitRun{}, err
		}
		if _, err := insertTransaction(ctx, tx, in.UserID, a.Destination, "pending", a.AmountKobo,
			transferReference(allocID), "", "Payout to "+a.Name, "", beneficiaryID, run.ID); err != nil {
			return SplitRun{}, err
		}
	}

	txn := ledgerTxn{Ref: run.ID, Memo: "Salary split " + run.ID}
	txn.Entries = append(txn.Entries, ledgerEntry{
		AccountCode: AccountClearing,
		AmountKobo:  -in.AmountKobo,
		Memo:        "Salary received " + in.ProviderRef,
	})
	for account, amount := range credits {
		txn.Entries = append(txn.Entries, ledgerEntry{
			AccountCode: account,
			AmountKobo:  amount,
			Memo:        "Split " + run.ID,
		})
	}

	if err := applyLedgerTx(ctx, tx, txn); err != nil {
		return SplitRun{}, err
	}

	if _, err := tx.Exec(ctx, `UPDATE salary_payments SET status = 'split' WHERE id = $1::uuid`, paymentID); err != nil {
		return SplitRun{}, err
	}

	if err := insertEventTx(ctx, tx, in.UserID, "user", "money.updated", map[string]any{
		"reason":      "salary_split",
		"run_id":      run.ID,
		"status":      runStatus,
		"amount_kobo": in.AmountKobo,
	}); err != nil {
		return SplitRun{}, err
	}
	if err := insertEventTx(ctx, tx, in.UserID, "admin", "admin.updated", map[string]any{
		"reason": "salary_split", "user_id": in.UserID, "run_id": run.ID,
	}); err != nil {
		return SplitRun{}, err
	}

	money := func(kobo int64) string { return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100) }
	senderName := strings.TrimSpace(in.SenderName)
	if senderName == "" {
		senderName = "your employer"
	}
	if err := s.queueEmailTx(ctx, tx, in.UserID, "notify_salary", "Salary received",
		fmt.Sprintf("<p>Your salary of %s was received from %s.</p>", money(in.AmountKobo), html.EscapeString(senderName))); err != nil {
		return SplitRun{}, err
	}

	var splitBody strings.Builder
	splitBody.WriteString("<p>Your salary was split into these destinations:</p><ul>")
	for _, item := range items {
		if item.Status == "skipped" || item.AmountKobo <= 0 {
			continue
		}
		fmt.Fprintf(&splitBody, "<li>%s: %s</li>", html.EscapeString(item.Name), money(item.AmountKobo))
	}
	splitBody.WriteString("</ul>")
	if remainder > 0 {
		fmt.Fprintf(&splitBody, "<p>%s remains in your salary account.</p>", money(remainder))
	}
	fmt.Fprintf(&splitBody, "<p>Run status: %s.</p>", html.EscapeString(runStatus))
	if err := s.queueEmailTx(ctx, tx, in.UserID, "notify_splits", "Your salary was split", splitBody.String()); err != nil {
		return SplitRun{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return SplitRun{}, err
	}

	return run, nil
}

// SalaryPayment is one incoming salary row.
type SalaryPayment struct {
	ID          string    `json:"id"`
	ProviderRef string    `json:"provider_ref"`
	AmountKobo  int64     `json:"amount_kobo"`
	SenderName  string    `json:"sender_name,omitempty"`
	Status      string    `json:"status"`
	ReceivedAt  time.Time `json:"received_at"`
}

// ListSalaryPayments returns recent salaries for a user.
func (s *Store) ListSalaryPayments(ctx context.Context, userID string, limit int) ([]SalaryPayment, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, provider_ref, amount_kobo, COALESCE(sender_name, ''), status, received_at
		FROM salary_payments WHERE user_id = $1::uuid
		ORDER BY received_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []SalaryPayment{}
	for rows.Next() {
		var p SalaryPayment
		if err := rows.Scan(&p.ID, &p.ProviderRef, &p.AmountKobo, &p.SenderName, &p.Status, &p.ReceivedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SplitRunByID returns a run and its allocations for its owner.
func (s *Store) SplitRunByID(ctx context.Context, userID, runID string) (SplitRun, error) {
	var run SplitRun
	err := s.pool.QueryRow(ctx, `
		SELECT r.id::text, COALESCE(r.salary_payment_id::text, ''), r.user_id::text,
			r.total_kobo, r.allocated_kobo, r.remainder_kobo,
			COALESCE(a.wallet_kobo, 0), COALESCE(a.transfers_kobo, 0),
			r.status, CASE WHEN r.salary_payment_id IS NULL THEN 'manual' ELSE 'salary' END,
			COALESCE(sp.provider_ref, ''), r.created_at
		FROM split_runs r
		LEFT JOIN salary_payments sp ON sp.id = r.salary_payment_id
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination = 'save' AND status = 'success' AND kind = 'rule'), 0) AS wallet_kobo,
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination IN ('transfer', 'bills') AND status = 'success'), 0) AS transfers_kobo
			FROM split_allocations WHERE split_run_id = r.id
		) a ON true
		WHERE r.id = $1::uuid AND r.user_id = $2::uuid`, runID, userID).
		Scan(&run.ID, &run.SalaryPayment, &run.UserID, &run.TotalKobo, &run.AllocatedKobo,
			&run.RemainderKobo, &run.WalletKobo, &run.TransfersKobo, &run.Status, &run.Source,
			&run.ProviderRef, &run.CreatedAt)
	if isNotFound(err) {
		return SplitRun{}, ErrNotFound
	}
	if err != nil {
		return SplitRun{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(split_rule_id::text, ''), destination, name, amount_kobo,
		       requested_kobo, available_kobo, status, skip_reason, kind, priority,
		       COALESCE(account_number, ''), COALESCE(bank_code, ''),
		       COALESCE(wallet_id::text, ''), COALESCE(beneficiary_id::text, '')
		FROM split_allocations WHERE split_run_id = $1::uuid ORDER BY priority, created_at`, runID)
	if err != nil {
		return SplitRun{}, err
	}
	defer rows.Close()

	for rows.Next() {
		var a Allocation
		if err := rows.Scan(&a.ID, &a.SplitRuleID, &a.Destination, &a.Name, &a.AmountKobo,
			&a.RequestedKobo, &a.AvailableKobo, &a.Status, &a.SkipReason, &a.Kind,
			&a.Priority, &a.AccountNumber, &a.BankCode, &a.WalletID, &a.BeneficiaryID); err != nil {
			return SplitRun{}, err
		}
		run.Allocations = append(run.Allocations, a)
	}

	return run, rows.Err()
}

// Transfer is one pending payout.
type Transfer struct {
	ID            string `json:"id"`
	UserID        string `json:"user_id"`
	Reference     string `json:"reference"`
	ProviderRef   string `json:"provider_ref,omitempty"`
	AmountKobo    int64  `json:"amount_kobo"`
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
	AccountName   string `json:"account_name,omitempty"`
	RecipientCode string `json:"-"`
	SourceAccount string `json:"-"`
	Status        string `json:"status"`
	Attempts      int    `json:"attempts"`
	SplitRunID    string `json:"split_run_id"`
	AllocationID  string `json:"allocation_id"`
}

const transferColumns = `id::text, user_id::text, idempotency_ref, COALESCE(provider_ref, ''), amount_kobo,
	account_number, bank_code, COALESCE(account_name, ''), COALESCE(recipient_code, ''),
	COALESCE(source_account, ''), status, attempts, split_run_id::text, allocation_id::text`

func transferReference(allocationID string) string {
	return "ps_tr_" + strings.ReplaceAll(allocationID, "-", "")
}

func scanTransfer(row rowScanner) (Transfer, error) {
	var t Transfer
	err := row.Scan(&t.ID, &t.UserID, &t.Reference, &t.ProviderRef, &t.AmountKobo, &t.AccountNumber,
		&t.BankCode, &t.AccountName, &t.RecipientCode, &t.SourceAccount, &t.Status, &t.Attempts,
		&t.SplitRunID, &t.AllocationID)
	if isNotFound(err) {
		return Transfer{}, ErrNotFound
	}
	return t, err
}

// PendingTransfers returns work for the sender.
func (s *Store) PendingTransfers(ctx context.Context, limit int) ([]Transfer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+transferColumns+` FROM transfers
		WHERE status = 'pending' AND next_attempt_at <= now()
		ORDER BY created_at LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ProcessingTransfers returns accepted transfers still waiting for a provider
// answer, so the worker can re-verify when a webhook is lost.
func (s *Store) ProcessingTransfers(ctx context.Context, minAge time.Duration, limit int) ([]Transfer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+transferColumns+` FROM transfers
		WHERE status = 'processing' AND updated_at <= now() - make_interval(secs => $1)
		ORDER BY updated_at LIMIT $2`, int64(minAge/time.Second), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// TouchTransfer moves a processing transfer to the back of the re-check queue.
func (s *Store) TouchTransfer(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `UPDATE transfers SET updated_at = now() WHERE id = $1::uuid`, id)
	return err
}

// TransfersByRun lists payouts created for one split run.
func (s *Store) TransfersByRun(ctx context.Context, runID string) ([]Transfer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+transferColumns+` FROM transfers
		WHERE split_run_id = $1::uuid ORDER BY created_at`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ClaimTransfer moves a pending transfer to processing.
func (s *Store) ClaimTransfer(ctx context.Context, id string) (Transfer, error) {
	return scanTransfer(s.pool.QueryRow(ctx, `
		UPDATE transfers
		SET status = 'processing', attempts = attempts + 1, updated_at = now()
		WHERE id = $1::uuid AND status = 'pending'
		RETURNING `+transferColumns, id))
}

// CompleteTransfer marks a payout as sent and moves the ledger to paid out.
func (s *Store) CompleteTransfer(ctx context.Context, id, providerRef string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var current string
	if err := tx.QueryRow(ctx, `SELECT status FROM transfers WHERE id = $1::uuid FOR UPDATE`, id).Scan(&current); err != nil {
		if isNotFound(err) {
			return ErrNotFound
		}
		return err
	}
	if current == "succeeded" {
		return nil
	}
	if current != "pending" && current != "processing" {
		return ErrNotFound
	}

	transfer, err := scanTransfer(tx.QueryRow(ctx, `
		UPDATE transfers SET status = 'succeeded', provider_ref = NULLIF($2, ''), updated_at = now()
		WHERE id = $1::uuid AND status IN ('pending', 'processing')
		RETURNING `+transferColumns, id, providerRef))
	if isNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if err := applyLedgerTx(ctx, tx, ledgerTxn{
		Ref:  "transfer:" + transfer.ID,
		Memo: "Transfer sent " + transfer.Reference,
		Entries: []ledgerEntry{
			{AccountCode: AccountPayoutPending, AmountKobo: -transfer.AmountKobo},
			{AccountCode: AccountPaidOut, AmountKobo: transfer.AmountKobo},
		},
	}); err != nil {
		return err
	}

	// Keep the transaction, allocation and run in step with the transfer.
	if _, err := tx.Exec(ctx, `
		UPDATE transactions
		SET status = 'success', provider_ref = COALESCE(NULLIF($3, ''), provider_ref)
		WHERE user_id = $1::uuid AND reference = $2`, transfer.UserID, transfer.Reference, transfer.ProviderRef); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE split_allocations SET status = 'success'
		WHERE id = $1::uuid`, transfer.AllocationID); err != nil {
		return err
	}
	if err := recomputeRunStatusTx(ctx, tx, transfer.SplitRunID); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "user", "money.updated", map[string]any{
		"reason":      "transfer_succeeded",
		"run_id":      transfer.SplitRunID,
		"status":      "succeeded",
		"reference":   transfer.Reference,
		"amount_kobo": transfer.AmountKobo,
	}); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "admin", "admin.updated", map[string]any{
		"reason": "transfer_succeeded", "user_id": transfer.UserID, "run_id": transfer.SplitRunID,
	}); err != nil {
		return err
	}

	money := func(kobo int64) string { return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100) }
	account := transfer.AccountNumber
	if len(account) > 4 {
		account = strings.Repeat("*", len(account)-4) + account[len(account)-4:]
	}
	recipient := transfer.AccountName
	if strings.TrimSpace(recipient) == "" {
		recipient = "beneficiary"
	}
	receiptBody := fmt.Sprintf(
		"<p>A payment of %s was sent to %s (%s).</p><p>Reference: %s</p>",
		money(transfer.AmountKobo), html.EscapeString(recipient), html.EscapeString(account), html.EscapeString(transfer.Reference))
	if err := s.queueEmailTx(ctx, tx, transfer.UserID, "notify_receipts", "Payment receipt", receiptBody); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// FailTransfer retries with backoff, or refunds the wallet when it gives up.
func (s *Store) FailTransfer(ctx context.Context, id, reason string, retryIn time.Duration) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var current string
	if err := tx.QueryRow(ctx, `SELECT status FROM transfers WHERE id = $1::uuid FOR UPDATE`, id).Scan(&current); err != nil {
		if isNotFound(err) {
			return ErrNotFound
		}
		return err
	}
	// A paid transfer is never refunded. A terminal failure is never repeated.
	if current == "succeeded" || current == "failed" || current == "reversed" {
		return nil
	}

	if retryIn > 0 {
		tag, err := tx.Exec(ctx, `
			UPDATE transfers SET status = 'pending', failure_reason = $2,
				next_attempt_at = now() + $3::interval, updated_at = now()
			WHERE id = $1::uuid AND status = 'processing'`,
			id, reason, fmt.Sprintf("%d seconds", int(retryIn.Seconds())))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return tx.Commit(ctx)
	}

	transfer, err := scanTransfer(tx.QueryRow(ctx, `
		UPDATE transfers SET status = 'failed', failure_reason = $2, updated_at = now()
		WHERE id = $1::uuid AND status IN ('pending', 'processing')
		RETURNING `+transferColumns, id, reason))
	if isNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	refundAccount := transfer.SourceAccount
	if refundAccount == "" {
		refundAccount = WalletAccount(transfer.UserID)
	}

	// Give the money back to the account it came from.
	if err := applyLedgerTx(ctx, tx, ledgerTxn{
		Ref:  "refund:" + transfer.ID,
		Memo: "Transfer failed, refunded: " + reason,
		Entries: []ledgerEntry{
			{AccountCode: AccountPayoutPending, AmountKobo: -transfer.AmountKobo},
			{AccountCode: refundAccount, AmountKobo: transfer.AmountKobo},
		},
	}); err != nil {
		return err
	}

	// Keep the transaction, allocation and run in step with the refund.
	if _, err := tx.Exec(ctx, `
		UPDATE transactions SET status = 'failed', failure_reason = $3
		WHERE user_id = $1::uuid AND reference = $2`, transfer.UserID, transfer.Reference, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE split_allocations SET status = 'failed', skip_reason = $2
		WHERE id = $1::uuid`, transfer.AllocationID, reason); err != nil {
		return err
	}
	if err := recomputeRunStatusTx(ctx, tx, transfer.SplitRunID); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "user", "money.updated", map[string]any{
		"reason":      "transfer_failed",
		"run_id":      transfer.SplitRunID,
		"status":      "failed",
		"reference":   transfer.Reference,
		"amount_kobo": transfer.AmountKobo,
		"message":     reason,
	}); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "admin", "admin.updated", map[string]any{
		"reason": "transfer_failed", "user_id": transfer.UserID, "run_id": transfer.SplitRunID,
	}); err != nil {
		return err
	}

	money := func(kobo int64) string { return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100) }
	account := transfer.AccountNumber
	if len(account) > 4 {
		account = strings.Repeat("*", len(account)-4) + account[len(account)-4:]
	}
	recipient := transfer.AccountName
	if strings.TrimSpace(recipient) == "" {
		recipient = "beneficiary"
	}
	failedBody := fmt.Sprintf(
		"<p>A transfer of %s to %s (%s) failed.</p><p>Reason: %s</p><p>The amount was returned to your salary account.</p>",
		money(transfer.AmountKobo), html.EscapeString(recipient), html.EscapeString(account), html.EscapeString(reason))
	if err := s.queueEmailTx(ctx, tx, transfer.UserID, "notify_transfers", "Transfer failed", failedBody); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// recomputeRunStatusTx derives the run status from its allocation outcomes.
func recomputeRunStatusTx(ctx context.Context, tx pgx.Tx, runID string) error {
	if runID == "" {
		return nil
	}
	var pending, succeeded, failed, skipped int
	if err := tx.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status = 'pending'),
			COUNT(*) FILTER (WHERE status = 'success'),
			COUNT(*) FILTER (WHERE status = 'failed'),
			COUNT(*) FILTER (WHERE status = 'skipped')
		FROM split_allocations WHERE split_run_id = $1::uuid`, runID).
		Scan(&pending, &succeeded, &failed, &skipped); err != nil {
		return err
	}
	status := "successful"
	switch {
	case pending > 0:
		status = "pending"
	case (failed > 0 || skipped > 0) && succeeded == 0:
		status = "failed"
	case failed > 0 || skipped > 0:
		status = "partially_completed"
	}
	_, err := tx.Exec(ctx, `UPDATE split_runs SET status = $2 WHERE id = $1::uuid`, runID, status)
	return err
}

// ReverseTransfer records a provider reversal of an already paid transfer.
// It creates matching ledger entries instead of overwriting history (FR-27).
func (s *Store) ReverseTransfer(ctx context.Context, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "Reversed by provider"
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var current string
	if err := tx.QueryRow(ctx, `SELECT status FROM transfers WHERE id = $1::uuid FOR UPDATE`, id).Scan(&current); err != nil {
		if isNotFound(err) {
			return ErrNotFound
		}
		return err
	}
	if current == "reversed" {
		return nil
	}
	// Only a paid transfer can be reversed here. Unpaid ones use FailTransfer.
	if current != "succeeded" {
		return ErrNotFound
	}

	transfer, err := scanTransfer(tx.QueryRow(ctx, `
		UPDATE transfers SET status = 'reversed', failure_reason = $2, updated_at = now()
		WHERE id = $1::uuid AND status = 'succeeded'
		RETURNING `+transferColumns, id, reason))
	if isNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	refundAccount := transfer.SourceAccount
	if refundAccount == "" {
		refundAccount = WalletAccount(transfer.UserID)
	}
	if err := applyLedgerTx(ctx, tx, ledgerTxn{
		Ref:  "reversal:" + transfer.ID,
		Memo: "Transfer reversed: " + reason,
		Entries: []ledgerEntry{
			{AccountCode: AccountPaidOut, AmountKobo: -transfer.AmountKobo},
			{AccountCode: refundAccount, AmountKobo: transfer.AmountKobo},
		},
	}); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE transactions SET status = 'failed', failure_reason = $3
		WHERE user_id = $1::uuid AND reference = $2`, transfer.UserID, transfer.Reference, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE split_allocations SET status = 'failed', skip_reason = $2
		WHERE id = $1::uuid`, transfer.AllocationID, reason); err != nil {
		return err
	}
	if err := recomputeRunStatusTx(ctx, tx, transfer.SplitRunID); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "user", "money.updated", map[string]any{
		"reason":      "transfer_reversed",
		"run_id":      transfer.SplitRunID,
		"status":      "reversed",
		"reference":   transfer.Reference,
		"amount_kobo": transfer.AmountKobo,
		"message":     reason,
	}); err != nil {
		return err
	}
	if err := insertEventTx(ctx, tx, transfer.UserID, "admin", "admin.updated", map[string]any{
		"reason": "transfer_reversed", "user_id": transfer.UserID, "run_id": transfer.SplitRunID,
	}); err != nil {
		return err
	}

	money := func(kobo int64) string { return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100) }
	account := transfer.AccountNumber
	if len(account) > 4 {
		account = strings.Repeat("*", len(account)-4) + account[len(account)-4:]
	}
	recipient := transfer.AccountName
	if strings.TrimSpace(recipient) == "" {
		recipient = "beneficiary"
	}
	alertBody := fmt.Sprintf(
		"<p>A transfer of %s to %s (%s) was reversed by the provider.</p><p>Reason: %s</p><p>The amount was returned to your salary account.</p>",
		money(transfer.AmountKobo), html.EscapeString(recipient), html.EscapeString(account), html.EscapeString(reason))
	if err := s.queueEmailTx(ctx, tx, transfer.UserID, "notify_transfers", "Transfer reversed", alertBody); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// SettleTransferByRef handles a provider webhook for a transfer.
func (s *Store) SettleTransferByRef(ctx context.Context, reference, status, reason string) error {
	var id, current string
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, status FROM transfers WHERE idempotency_ref = $1`, reference).Scan(&id, &current)
	if isNotFound(err) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	switch status {
	case "succeeded":
		return s.CompleteTransfer(ctx, id, "")
	case "reversed":
		if current == "succeeded" {
			return s.ReverseTransfer(ctx, id, reason)
		}
		return s.FailTransfer(ctx, id, reason, 0)
	case "failed":
		return s.FailTransfer(ctx, id, reason, 0)
	default:
		return nil
	}
}

// Balance is the user's money by bucket.
type Balance struct {
	WalletKobo  int64 `json:"wallet_kobo"`
	SavingsKobo int64 `json:"savings_kobo"`
	TotalKobo   int64 `json:"total_kobo"`
}

// Balance sums the user's ledger accounts.
func (s *Store) Balance(ctx context.Context, userID string) (Balance, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, balance_kobo FROM account_balances
		WHERE user_id = $1::uuid`, userID)
	if err != nil {
		return Balance{}, err
	}
	defer rows.Close()

	var b Balance
	for rows.Next() {
		var code string
		var amount int64
		if err := rows.Scan(&code, &amount); err != nil {
			return Balance{}, err
		}
		if code == SavingsAccount(userID) {
			b.SavingsKobo = amount
		} else {
			b.WalletKobo += amount
		}
	}
	if err := rows.Err(); err != nil {
		return Balance{}, err
	}
	b.TotalKobo = b.WalletKobo + b.SavingsKobo
	return b, nil
}

// StatementLine is one ledger line for the user.
type StatementLine struct {
	ID         int64     `json:"id"`
	TxnID      string    `json:"txn_id"`
	Account    string    `json:"account"`
	AmountKobo int64     `json:"amount_kobo"`
	Memo       string    `json:"memo"`
	CreatedAt  time.Time `json:"created_at"`
}

// Statement returns the newest ledger lines.
func (s *Store) Statement(ctx context.Context, userID string, limit int) ([]StatementLine, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT e.id, e.txn_id::text, a.code, e.amount_kobo, COALESCE(e.memo, ''), e.created_at
		FROM ledger_entries e
		JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.user_id = $1::uuid
		ORDER BY e.id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []StatementLine
	for rows.Next() {
		var l StatementLine
		if err := rows.Scan(&l.ID, &l.TxnID, &l.Account, &l.AmountKobo, &l.Memo, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// GlobalLedgerKobo is the sum of every entry. It must be zero.
func (s *Store) GlobalLedgerKobo(ctx context.Context) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_kobo), 0) FROM ledger_entries`).Scan(&total)
	return total, err
}
