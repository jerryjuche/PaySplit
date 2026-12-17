package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrPercentTotalExceeded means the active rules would pass 100%.
	ErrPercentTotalExceeded = errors.New("store: active rule percentages exceed 10000 bps")
	// ErrIdempotencyConflict means the same key was used with a different body.
	ErrIdempotencyConflict = errors.New("store: idempotency key reused with a different request")
	// ErrMovementBusy means the same idempotency key is still in flight.
	ErrMovementBusy = errors.New("store: movement with this idempotency key is still processing")
)

// Wallet categories supported by FR-09 and the existing forms.
var WalletCategories = []string{
	"Savings", "Emergency", "Rent", "Bills", "Education", "Travel", "Investment", "Utilities", "Family", "Personal", "Other",
}

// ErrInvalidWalletCategory is returned for an unsupported wallet category.
var ErrInvalidWalletCategory = errors.New("store: invalid wallet category")

// NormalizeWalletCategory accepts case-insensitive input and returns the
// canonical stored label.
func NormalizeWalletCategory(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	for _, category := range WalletCategories {
		if strings.EqualFold(value, category) {
			return category, nil
		}
	}
	return "", ErrInvalidWalletCategory
}

// Wallet is a savings wallet. BalanceKobo is derived from the ledger, never stored.
type Wallet struct {
	ID                 string    `json:"id"`
	UserID             string    `json:"user_id"`
	Name               string    `json:"name"`
	Category           string    `json:"category"`
	TargetAmountKobo   int64     `json:"target_amount_kobo"`
	Description        string    `json:"description"`
	BalanceKobo        int64     `json:"balance_kobo"`
	TotalAllocatedKobo int64     `json:"total_allocated_kobo"`
	TotalMovedBackKobo int64     `json:"total_moved_back_kobo"`
	LinkedRuleID       string    `json:"linked_split_rule_id,omitempty"`
	LinkedRuleName     string    `json:"linked_split_rule_name,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

// WalletPatch holds optional fields for PATCH.
type WalletPatch struct {
	Name             *string
	Category         *string
	TargetAmountKobo *int64
	Description      *string
}

// WalletLedgerAccount is the ledger account for one wallet.
// It keeps the three-part USER:<uuid>:<label> shape so the account cannot go negative.
func WalletLedgerAccount(userID, walletID string) string {
	return "USER:" + userID + ":WALLET-" + walletID
}

// SalaryCollectionAccount holds unallocated salary that Run Now can spend.
func SalaryCollectionAccount(userID string) string { return "USER:" + userID + ":SALARY" }

const walletColumns = `w.id::text, w.user_id::text, w.name, w.category, w.target_amount_kobo, w.description,
	COALESCE(b.balance_kobo, 0),
	COALESCE((SELECT SUM(t.amount_kobo) FROM transactions t
		WHERE t.user_id = w.user_id AND t.wallet_id = w.id AND t.type = 'split' AND t.status = 'success'), 0),
	COALESCE((SELECT SUM(t.amount_kobo) FROM transactions t
		WHERE t.user_id = w.user_id AND t.wallet_id = w.id AND t.type = 'wallet_to_salary' AND t.status = 'success'), 0),
	COALESCE(r.id::text, ''), COALESCE(r.name, ''), w.created_at`

const walletJoins = `
	FROM wallets w
	LEFT JOIN account_balances b
	       ON b.code = 'USER:' || w.user_id::text || ':WALLET-' || w.id::text
	LEFT JOIN LATERAL (
		SELECT id, name FROM split_rules
		WHERE user_id = w.user_id AND wallet_id = w.id AND deleted_at IS NULL
		ORDER BY created_at DESC LIMIT 1
	) r ON true`

func scanWallet(row rowScanner) (Wallet, error) {
	var w Wallet
	err := row.Scan(&w.ID, &w.UserID, &w.Name, &w.Category, &w.TargetAmountKobo, &w.Description,
		&w.BalanceKobo, &w.TotalAllocatedKobo, &w.TotalMovedBackKobo, &w.LinkedRuleID, &w.LinkedRuleName, &w.CreatedAt)
	if isNotFound(err) {
		return Wallet{}, ErrWalletNotFound
	}
	return w, err
}

// ListWallets returns every live wallet of a user with its derived balance.
func (s *Store) ListWallets(ctx context.Context, userID string) ([]Wallet, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+walletColumns+walletJoins+`
		WHERE w.user_id = $1::uuid AND w.deleted_at IS NULL
		ORDER BY w.created_at, w.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Wallet{}
	for rows.Next() {
		w, err := scanWallet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// GetWalletForUser returns one live wallet that belongs to the user.
func (s *Store) GetWalletForUser(ctx context.Context, userID, walletID string) (Wallet, error) {
	return scanWallet(s.pool.QueryRow(ctx, `SELECT `+walletColumns+walletJoins+`
		WHERE w.user_id = $1::uuid AND w.id = $2::uuid AND w.deleted_at IS NULL`, userID, walletID))
}

// CreateWallet inserts the wallet and its ledger account in one transaction.
func (s *Store) CreateWallet(ctx context.Context, w Wallet) (Wallet, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Wallet{}, err
	}
	defer tx.Rollback(ctx)

	var out Wallet
	err = tx.QueryRow(ctx, `
		INSERT INTO wallets (user_id, name, category, target_amount_kobo, description)
		VALUES ($1::uuid, $2, $3, $4, $5)
		RETURNING id::text, user_id::text, name, category, target_amount_kobo, description, created_at`,
		w.UserID, w.Name, w.Category, w.TargetAmountKobo, w.Description).
		Scan(&out.ID, &out.UserID, &out.Name, &out.Category, &out.TargetAmountKobo, &out.Description, &out.CreatedAt)
	if isUnique(err) {
		return Wallet{}, ErrDuplicate
	}
	if err != nil {
		return Wallet{}, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger_accounts (code, kind, user_id)
		VALUES ($1, 'user', $2::uuid)
		ON CONFLICT (code) DO NOTHING`,
		WalletLedgerAccount(out.UserID, out.ID), out.UserID); err != nil {
		return Wallet{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Wallet{}, err
	}
	return out, nil
}

// UpdateWallet applies a partial update to a live wallet of the user.
func (s *Store) UpdateWallet(ctx context.Context, userID, walletID string, p WalletPatch) (Wallet, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE wallets SET
			name = COALESCE($1, name),
			category = COALESCE($2, category),
			target_amount_kobo = COALESCE($3, target_amount_kobo),
			description = COALESCE($4, description),
			updated_at = now()
		WHERE id = $5::uuid AND user_id = $6::uuid AND deleted_at IS NULL`,
		p.Name, p.Category, p.TargetAmountKobo, p.Description, walletID, userID)
	if isUnique(err) {
		return Wallet{}, ErrDuplicate
	}
	if err != nil {
		return Wallet{}, err
	}
	if tag.RowsAffected() == 0 {
		return Wallet{}, ErrWalletNotFound
	}
	return s.GetWalletForUser(ctx, userID, walletID)
}

// DeleteWallet soft-deletes a wallet only when it holds no money and no movement runs.
func (s *Store) DeleteWallet(ctx context.Context, userID, walletID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT true FROM wallets
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		FOR UPDATE`, walletID, userID).Scan(&exists); err != nil {
		if isNotFound(err) {
			return ErrWalletNotFound
		}
		return err
	}

	var busy bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM idempotency_keys
			WHERE user_id = $1::uuid AND status = 'processing'
			  AND endpoint IN ('wallets:'||$2, 'wallets:'||$2||':allocate')
		)`, userID, walletID).Scan(&busy); err != nil {
		return err
	}
	if busy {
		return ErrWalletHasBalance
	}

	var balance int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount_kobo), 0)
		FROM ledger_accounts a
		LEFT JOIN ledger_entries e ON e.account_id = a.id
		WHERE a.code = $1`, WalletLedgerAccount(userID, walletID)).Scan(&balance); err != nil {
		return err
	}
	if balance != 0 {
		return ErrWalletHasBalance
	}

	// FR-09 / 9.3: do not silently redirect or break rules when a wallet is
	// removed. Pause its rules so they stop executing; history stays intact.
	if _, err := tx.Exec(ctx, `
		UPDATE split_rules SET status = 'paused', active = false, updated_at = now()
		WHERE user_id = $1::uuid AND wallet_id = $2::uuid AND deleted_at IS NULL AND status = 'active'`,
		userID, walletID); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE wallets SET deleted_at = now(), updated_at = now()
		WHERE id = $1::uuid AND user_id = $2::uuid`, walletID, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// MovementResult is the body of a wallet movement.
type MovementResult struct {
	WalletID   string `json:"wallet_id"`
	AmountKobo int64  `json:"amount_kobo"`
	Status     string `json:"status"`
	Replayed   bool   `json:"replayed"`
}

// MoveToSalary debits the wallet and credits the salary collection account.
func (s *Store) MoveToSalary(ctx context.Context, userID, walletID, idempotencyKey string, amountKobo int64) (MovementResult, error) {
	return s.moveBetweenWalletAndSalary(ctx, userID, walletID, idempotencyKey, amountKobo, true)
}

// FundWallet debits the salary collection account and credits the wallet.
func (s *Store) FundWallet(ctx context.Context, userID, walletID, idempotencyKey string, amountKobo int64) (MovementResult, error) {
	return s.moveBetweenWalletAndSalary(ctx, userID, walletID, idempotencyKey, amountKobo, false)
}

func (s *Store) moveBetweenWalletAndSalary(ctx context.Context, userID, walletID, key string, amountKobo int64, toSalary bool) (MovementResult, error) {
	if amountKobo <= 0 {
		return MovementResult{}, errors.New("store: amount must be positive")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return MovementResult{}, errors.New("store: idempotency key is required")
	}

	endpoint := "wallets:" + walletID
	if !toSalary {
		endpoint += ":allocate"
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%d", endpoint, walletID, amountKobo)))
	requestHash := hex.EncodeToString(hash[:])

	result := MovementResult{WalletID: walletID, AmountKobo: amountKobo, Status: "success"}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return MovementResult{}, err
	}
	defer tx.Rollback(ctx)

	var inserted bool
	if err := tx.QueryRow(ctx, `
		INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT DO NOTHING
		RETURNING true`, userID, endpoint, key, requestHash).Scan(&inserted); err != nil {
		if !isNotFound(err) {
			return MovementResult{}, err
		}

		// The key already exists: replay a finished result or reject a conflicting body.
		var gotHash, status string
		var body []byte
		if err := tx.QueryRow(ctx, `
			SELECT request_hash, status, COALESCE(response, 'null'::jsonb)
			FROM idempotency_keys
			WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`,
			userID, endpoint, key).Scan(&gotHash, &status, &body); err != nil {
			return MovementResult{}, err
		}
		if gotHash != requestHash {
			return MovementResult{}, ErrIdempotencyConflict
		}
		if status != "completed" {
			return MovementResult{}, ErrMovementBusy
		}
		var prior MovementResult
		if err := json.Unmarshal(body, &prior); err != nil {
			return MovementResult{}, err
		}
		prior.Replayed = true
		return prior, nil
	}

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT true FROM wallets
		WHERE id = $1::uuid AND user_id = $2::uuid AND deleted_at IS NULL
		FOR UPDATE`, walletID, userID).Scan(&exists); err != nil {
		if isNotFound(err) {
			return MovementResult{}, ErrWalletNotFound
		}
		return MovementResult{}, err
	}

	walletAccount := WalletLedgerAccount(userID, walletID)
	salaryAccount := SalaryCollectionAccount(userID)

	for _, code := range []string{walletAccount, salaryAccount} {
		kind, owner, allowNegative := describeAccount(code)
		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger_accounts (code, kind, user_id, allow_negative)
			VALUES ($1, $2, NULLIF($3, '')::uuid, $4)
			ON CONFLICT (code) DO NOTHING`, code, kind, owner, allowNegative); err != nil {
			return MovementResult{}, err
		}
	}

	// Lock both accounts in a stable order.
	if _, err := tx.Exec(ctx, `
		SELECT id FROM ledger_accounts
		WHERE code = ANY($1::text[])
		ORDER BY id
		FOR UPDATE`, []string{walletAccount, salaryAccount}); err != nil {
		return MovementResult{}, err
	}

	source := walletAccount
	if !toSalary {
		source = salaryAccount
	}
	var balance int64
	if err := tx.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount_kobo), 0)
		FROM ledger_entries e
		JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.code = $1`, source).Scan(&balance); err != nil {
		return MovementResult{}, err
	}
	if balance < amountKobo {
		return MovementResult{}, ErrInsufficientFunds
	}

	entries := []ledgerEntry{
		{AccountCode: walletAccount, AmountKobo: -amountKobo, Memo: "Wallet debit " + key},
		{AccountCode: salaryAccount, AmountKobo: amountKobo, Memo: "Salary credit " + key},
	}
	if !toSalary {
		entries = []ledgerEntry{
			{AccountCode: salaryAccount, AmountKobo: -amountKobo, Memo: "Salary debit " + key},
			{AccountCode: walletAccount, AmountKobo: amountKobo, Memo: "Wallet credit " + key},
		}
	}

	if err := applyLedgerTx(ctx, tx, ledgerTxn{
		Ref:     "wallet_movement:" + key,
		Memo:    "Move between wallet and salary",
		Entries: entries,
	}); err != nil {
		return MovementResult{}, err
	}

	txType, memo := "wallet_to_salary", "Moved from wallet to salary"
	if !toSalary {
		txType, memo = "salary_to_wallet", "Moved from salary to wallet"
	}
	if _, err := insertTransaction(ctx, tx, userID, txType, "success", amountKobo,
		"wallet_movement:"+endpoint+":"+key, "", memo, walletID, "", ""); err != nil {
		return MovementResult{}, err
	}

	body, err := json.Marshal(result)
	if err != nil {
		return MovementResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE idempotency_keys
		SET status = 'completed', response = $4, completed_at = now()
		WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`,
		userID, endpoint, key, body); err != nil {
		return MovementResult{}, err
	}
	if err := insertEventTx(ctx, tx, userID, "user", "money.updated", map[string]any{
		"reason": "wallet_movement", "wallet_id": walletID, "amount_kobo": amountKobo, "direction": txType,
	}); err != nil {
		return MovementResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return MovementResult{}, err
	}
	return result, nil
}

// Audit writes one audit log row.
func (s *Store) Audit(ctx context.Context, userID, action, subjectType, subjectID string, detail map[string]any) error {
	if detail == nil {
		detail = map[string]any{}
	}
	body, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO audit_logs (user_id, action, subject_type, subject_id, detail)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5::jsonb)`,
		userID, action, subjectType, subjectID, body)
	return err
}
