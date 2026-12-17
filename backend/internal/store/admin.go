package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// SeedAdmin creates or updates the seeded admin account.
func (s *Store) SeedAdmin(ctx context.Context, email, passwordHash string, mustChange bool) (User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || passwordHash == "" {
		return User{}, errors.New("store: admin seed needs email and password")
	}
	return s.scanUser(s.pool.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, full_name, role, must_change_password, email_verified_at)
		VALUES ($1, $2, 'Administrator', 'admin', $3, now())
		ON CONFLICT (email) DO UPDATE SET
			password_hash = EXCLUDED.password_hash,
			role = 'admin',
			must_change_password = EXCLUDED.must_change_password,
			email_verified_at = COALESCE(users.email_verified_at, now()),
			updated_at = now()
		RETURNING id::text, email::text, password_hash, full_name, COALESCE(phone, ''), kyc_status, email_verified_at IS NOT NULL, COALESCE(country, ''), COALESCE(expected_salary_day, 0), notify_salary, notify_splits, notify_transfers, notify_receipts, COALESCE(employer, ''), COALESCE(monthly_salary_kobo, 0), notify_push, notify_sms, biometrics_enabled, role, must_change_password, created_at`,
		email, passwordHash, mustChange))
}

// IsAdmin reports whether the user has the admin role.
func (s *Store) IsAdmin(ctx context.Context, userID string) (bool, error) {
	var role string
	err := s.pool.QueryRow(ctx, `SELECT role FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, userID).Scan(&role)
	if isNotFound(err) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return role == "admin", nil
}

// passwordResetCooldown stops one account from generating reset emails in a
// tight loop. The public endpoint still returns the same response either way.
const passwordResetCooldown = time.Minute

// SetPassword updates a user's password, clears the must-change flag, and
// retires every outstanding reset token for that account.
func (s *Store) SetPassword(ctx context.Context, userID, passwordHash string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, must_change_password = false, updated_at = now()
		WHERE id = $1::uuid`, userID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET used_at = now()
		WHERE user_id = $1::uuid AND used_at IS NULL`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CreatePasswordResetToken stores a hashed reset token and returns the raw token.
// Older unused tokens are retired so only the newest link works.
func (s *Store) CreatePasswordResetToken(ctx context.Context, userID string) (string, error) {
	var last time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT created_at FROM password_reset_tokens
		WHERE user_id = $1::uuid
		ORDER BY created_at DESC LIMIT 1`, userID).Scan(&last)
	if err != nil && !isNotFound(err) {
		return "", err
	}
	if err == nil && time.Since(last) < passwordResetCooldown {
		return "", ErrResetThrottled
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	hash := sha256.Sum256([]byte(token))

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET used_at = now()
		WHERE user_id = $1::uuid AND used_at IS NULL`, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1::uuid, $2, now() + interval '1 hour')`, userID, hex.EncodeToString(hash[:])); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return token, nil
}

// ConsumePasswordResetToken validates a reset token and returns the user id.
func (s *Store) ConsumePasswordResetToken(ctx context.Context, token string) (string, error) {
	hash := sha256.Sum256([]byte(token))
	var userID string
	err := s.pool.QueryRow(ctx, `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id::text`, hex.EncodeToString(hash[:])).Scan(&userID)
	if isNotFound(err) {
		return "", ErrNotFound
	}
	return userID, err
}

// ResetPassword consumes a reset token and atomically sets the new password,
// retires every other reset token, and revokes all refresh tokens.
func (s *Store) ResetPassword(ctx context.Context, token, passwordHash string) (string, error) {
	hash := sha256.Sum256([]byte(token))
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	var userID string
	err = tx.QueryRow(ctx, `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		RETURNING user_id::text`, hex.EncodeToString(hash[:])).Scan(&userID)
	if isNotFound(err) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE users SET password_hash = $2, must_change_password = false, updated_at = now()
		WHERE id = $1::uuid`, userID, passwordHash)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNotFound
	}
	if _, err := tx.Exec(ctx, `
		UPDATE refresh_tokens SET revoked_at = now()
		WHERE user_id = $1::uuid AND revoked_at IS NULL`, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE password_reset_tokens SET used_at = now()
		WHERE user_id = $1::uuid AND used_at IS NULL`, userID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return userID, nil
}

// PayinIntent is one admin test pay-in.
type PayinIntent struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	UserEmail   string    `json:"user_email,omitempty"`
	UserName    string    `json:"user_name,omitempty"`
	Source      string    `json:"source"`
	AmountKobo  int64     `json:"amount_kobo"`
	Status      string    `json:"status"`
	Reference   string    `json:"reference,omitempty"`
	ProviderRef string    `json:"provider_ref,omitempty"`
	CheckoutURL string    `json:"checkout_url,omitempty"`
	CreatedBy   string    `json:"created_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

const payinColumns = `p.id::text, p.user_id::text, COALESCE(u.email::text, ''), COALESCE(u.full_name, ''),
	p.source, p.amount_kobo, p.status, COALESCE(p.reference, ''), COALESCE(p.provider_ref, ''),
	COALESCE(p.checkout_url, ''), COALESCE(p.created_by::text, ''), p.created_at`

const payinFrom = `FROM payin_intents p LEFT JOIN users u ON u.id = p.user_id`

func scanPayin(row rowScanner) (PayinIntent, error) {
	var p PayinIntent
	err := row.Scan(&p.ID, &p.UserID, &p.UserEmail, &p.UserName, &p.Source, &p.AmountKobo, &p.Status,
		&p.Reference, &p.ProviderRef, &p.CheckoutURL, &p.CreatedBy, &p.CreatedAt)
	if isNotFound(err) {
		return PayinIntent{}, ErrNotFound
	}
	return p, err
}

// CreatePayinIntent records a new pay-in intent with our own checkout reference.
func (s *Store) CreatePayinIntent(ctx context.Context, userID, createdBy string, amountKobo int64) (PayinIntent, error) {
	var id string
	err := s.pool.QueryRow(ctx, `
		INSERT INTO payin_intents (user_id, source, amount_kobo, status, created_by, reference)
		VALUES ($1::uuid, 'admin_test_payin', $2, 'pending', NULLIF($3, '')::uuid,
			'pspi-' || replace(gen_random_uuid()::text, '-', ''))
		RETURNING id::text`, userID, amountKobo, createdBy).Scan(&id)
	if err != nil {
		return PayinIntent{}, err
	}
	return s.PayinIntentByID(ctx, id)
}

// UpdatePayinIntentCheckout stores the Paystack checkout result.
func (s *Store) UpdatePayinIntentCheckout(ctx context.Context, id, providerRef, checkoutURL string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE payin_intents SET provider_ref = $2, checkout_url = $3, status = 'initialized', updated_at = now()
		WHERE id = $1::uuid`, id, providerRef, checkoutURL)
	return err
}

// ListPayinIntents returns recent pay-in intents.
func (s *Store) ListPayinIntents(ctx context.Context, limit int) ([]PayinIntent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+payinColumns+` `+payinFrom+`
		ORDER BY p.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PayinIntent{}
	for rows.Next() {
		p, err := scanPayin(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PayinIntentByID finds one pay-in for a sandbox action.
func (s *Store) PayinIntentByID(ctx context.Context, id string) (PayinIntent, error) {
	return scanPayin(s.pool.QueryRow(ctx, `
		SELECT `+payinColumns+` `+payinFrom+`
		WHERE p.id = $1::uuid`, id))
}

// PayinIntentByReference finds a pay-in by our reference or the provider reference.
func (s *Store) PayinIntentByReference(ctx context.Context, reference string) (PayinIntent, error) {
	return scanPayin(s.pool.QueryRow(ctx, `
		SELECT `+payinColumns+` `+payinFrom+`
		WHERE p.reference = $1 OR p.provider_ref = $1
		ORDER BY p.created_at DESC LIMIT 1`, reference))
}

// MarkPayinIntentPaid flips a pay-in to paid once the charge is verified.
func (s *Store) MarkPayinIntentPaid(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE payin_intents SET status = 'paid', updated_at = now()
		WHERE id = $1::uuid AND status <> 'paid'`, id)
	return err
}

// MarkPayinIntentFailed closes a pay-in whose checkout could not start.
func (s *Store) MarkPayinIntentFailed(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE payin_intents SET status = 'failed', updated_at = now()
		WHERE id = $1::uuid AND status <> 'paid'`, id)
	return err
}

// PayinCheckout is the reply stored for an admin pay-in request.
type PayinCheckout struct {
	Payin       PayinIntent `json:"payin"`
	CheckoutURL string      `json:"checkout_url"`
}

const payinIdempotencyEndpoint = "admin:payins"

// ClaimPayinRequest reserves an Idempotency-Key for an admin pay-in. When the
// key already finished, the stored reply is returned instead of a new pay-in.
func (s *Store) ClaimPayinRequest(ctx context.Context, adminID, key, requestHash string) (PayinCheckout, bool, error) {
	var inserted bool
	err := s.pool.QueryRow(ctx, `
		INSERT INTO idempotency_keys (user_id, endpoint, key, request_hash)
		VALUES ($1::uuid, $2, $3, $4)
		ON CONFLICT DO NOTHING
		RETURNING true`, adminID, payinIdempotencyEndpoint, key, requestHash).Scan(&inserted)
	if err == nil {
		return PayinCheckout{}, false, nil
	}
	if !isNotFound(err) {
		return PayinCheckout{}, false, err
	}
	var gotHash, status string
	var body []byte
	if err := s.pool.QueryRow(ctx, `
		SELECT request_hash, status, COALESCE(response, 'null'::jsonb)
		FROM idempotency_keys
		WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`,
		adminID, payinIdempotencyEndpoint, key).Scan(&gotHash, &status, &body); err != nil {
		return PayinCheckout{}, false, err
	}
	if gotHash != requestHash {
		return PayinCheckout{}, false, ErrIdempotencyConflict
	}
	if status != "completed" {
		return PayinCheckout{}, false, ErrMovementBusy
	}
	var prior PayinCheckout
	if err := json.Unmarshal(body, &prior); err != nil {
		return PayinCheckout{}, false, err
	}
	return prior, true, nil
}

// CompletePayinRequest stores the finished reply for an Idempotency-Key.
func (s *Store) CompletePayinRequest(ctx context.Context, adminID, key string, result PayinCheckout) error {
	body, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE idempotency_keys
		SET status = 'completed', response = $4, completed_at = now()
		WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3`,
		adminID, payinIdempotencyEndpoint, key, body)
	return err
}

// ReleasePayinRequest frees a key whose request failed before creating a pay-in
// reply, so the administrator can retry with the same key.
func (s *Store) ReleasePayinRequest(ctx context.Context, adminID, key string) error {
	_, err := s.pool.Exec(ctx, `
		DELETE FROM idempotency_keys
		WHERE user_id = $1::uuid AND endpoint = $2 AND key = $3 AND status = 'processing'`,
		adminID, payinIdempotencyEndpoint, key)
	return err
}

// AdminTransfer is one beneficiary payout as seen by an administrator.
type AdminTransfer struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	UserEmail     string    `json:"user_email"`
	UserName      string    `json:"user_name"`
	Reference     string    `json:"reference"`
	ProviderRef   string    `json:"provider_ref,omitempty"`
	Status        string    `json:"status"`
	AmountKobo    int64     `json:"amount_kobo"`
	AccountNumber string    `json:"account_number"`
	BankCode      string    `json:"bank_code"`
	AccountName   string    `json:"account_name,omitempty"`
	FailureReason string    `json:"failure_reason,omitempty"`
	Attempts      int       `json:"attempts"`
	SplitRunID    string    `json:"split_run_id"`
	AllocationID  string    `json:"allocation_id"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// ListAdminTransfers returns recent beneficiary payouts across all customers.
func (s *Store) ListAdminTransfers(ctx context.Context, status string, limit int) ([]AdminTransfer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT t.id::text, t.user_id::text, COALESCE(u.email::text, ''), COALESCE(u.full_name, ''),
			t.idempotency_ref, COALESCE(t.provider_ref, ''), t.status, t.amount_kobo,
			t.account_number, t.bank_code, COALESCE(t.account_name, ''), COALESCE(t.failure_reason, ''),
			t.attempts, t.split_run_id::text, t.allocation_id::text, t.created_at, t.updated_at
		FROM transfers t LEFT JOIN users u ON u.id = t.user_id
		WHERE ($1::text = '' OR t.status = $1::text)
		ORDER BY t.created_at DESC LIMIT $2`, status, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminTransfer{}
	for rows.Next() {
		var t AdminTransfer
		if err := rows.Scan(&t.ID, &t.UserID, &t.UserEmail, &t.UserName, &t.Reference, &t.ProviderRef,
			&t.Status, &t.AmountKobo, &t.AccountNumber, &t.BankCode, &t.AccountName, &t.FailureReason,
			&t.Attempts, &t.SplitRunID, &t.AllocationID, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdminOverview is the admin home summary.
type AdminOverview struct {
	TotalUsers            int64 `json:"total_users"`
	VerifiedUsers         int64 `json:"verified_users"`
	UnverifiedUsers       int64 `json:"unverified_users"`
	TotalSalaryPaidInKobo int64 `json:"total_salary_paid_in_kobo"`
}

func (s *Store) AdminOverview(ctx context.Context) (AdminOverview, error) {
	var o AdminOverview
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'customer' AND deleted_at IS NULL`).Scan(&o.TotalUsers); err != nil {
		return o, err
	}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role = 'customer' AND kyc_status = 'approved' AND deleted_at IS NULL`).Scan(&o.VerifiedUsers); err != nil {
		return o, err
	}
	o.UnverifiedUsers = o.TotalUsers - o.VerifiedUsers
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(SUM(amount_kobo), 0) FROM salary_payments`).Scan(&o.TotalSalaryPaidInKobo); err != nil {
		return o, err
	}
	return o, nil
}

// AdminUserListItem is one row in the admin users list.
type AdminUserListItem struct {
	User                 User       `json:"user"`
	VirtualAccountStatus string     `json:"va_status"`
	VirtualAccountNumber string     `json:"virtual_account_number,omitempty"`
	VirtualBankName      string     `json:"virtual_bank_name,omitempty"`
	PayinEligible        bool       `json:"payin_eligible"`
	IneligibleReason     string     `json:"ineligible_reason"`
	TotalSalaryPaidKobo  int64      `json:"total_salary_paid_kobo"`
	LastSalaryPaidAt     *time.Time `json:"last_salary_paid_at,omitempty"`
}

func userListWhere(query, kycStatus string) (string, []any) {
	where := []string{"role = 'customer'", "deleted_at IS NULL"}
	args := []any{}
	n := 0
	next := func() int { n++; return n }
	if query != "" {
		n1 := next()
		n2 := next()
		args = append(args, "%"+query+"%", "%"+query+"%")
		where = append(where, fmt.Sprintf("(email ILIKE $%d OR full_name ILIKE $%d)", n1, n2))
	}
	if kycStatus != "" {
		n1 := next()
		args = append(args, kycStatus)
		where = append(where, fmt.Sprintf("kyc_status = $%d", n1))
	}
	return strings.Join(where, " AND "), args
}

// CountUsers returns how many customers match the list filters.
func (s *Store) CountUsers(ctx context.Context, query, kycStatus string) (int, error) {
	clause, args := userListWhere(query, kycStatus)
	var total int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE `+clause, args...).Scan(&total)
	return total, err
}

// ListUsers returns a searchable/filterable list of customers.
func (s *Store) ListUsers(ctx context.Context, query, kycStatus string, limit, offset int) ([]AdminUserListItem, error) {
	clause, args := userListWhere(query, kycStatus)
	n := len(args)
	args = append(args, limit, offset)
	sql := fmt.Sprintf(`SELECT `+userColumns+`
		FROM users WHERE %s ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, clause, n+1, n+2)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AdminUserListItem{}
	for rows.Next() {
		u, err := s.scanUser(rows)
		if err != nil {
			return nil, err
		}
		item := AdminUserListItem{User: u}
		va, err := s.VirtualAccountByUser(ctx, u.ID)
		if err == nil {
			item.VirtualAccountStatus = va.Status
			item.VirtualAccountNumber = va.AccountNumber
			item.VirtualBankName = va.BankName
		} else {
			item.VirtualAccountStatus = "none"
		}
		if u.KYCStatus != KYCStatusVerified {
			item.PayinEligible = false
			item.IneligibleReason = "kyc_not_verified"
		} else if item.VirtualAccountStatus != "active" {
			item.PayinEligible = false
			item.IneligibleReason = "va_not_active"
		} else if !u.EmailVerified {
			item.PayinEligible = false
			item.IneligibleReason = "email_not_verified"
		} else {
			item.PayinEligible = true
			item.IneligibleReason = ""
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Fill salary paid totals for the returned customers in one query.
	if len(out) > 0 {
		ids := make([]string, 0, len(out))
		for _, item := range out {
			ids = append(ids, item.User.ID)
		}
		aggRows, err := s.pool.Query(ctx, `SELECT user_id::text, COALESCE(SUM(amount_kobo), 0), MAX(received_at)
			FROM salary_payments WHERE user_id = ANY($1::uuid[]) GROUP BY user_id`, ids)
		if err == nil {
			type salaryAgg struct {
				total int64
				last  time.Time
			}
			agg := map[string]salaryAgg{}
			for aggRows.Next() {
				var uid string
				var total int64
				var last time.Time
				if scanErr := aggRows.Scan(&uid, &total, &last); scanErr == nil {
					agg[uid] = salaryAgg{total: total, last: last}
				}
			}
			aggRows.Close()
			for i := range out {
				if a, ok := agg[out[i].User.ID]; ok {
					out[i].TotalSalaryPaidKobo = a.total
					last := a.last
					out[i].LastSalaryPaidAt = &last
				}
			}
		}
	}
	return out, nil
}

// AdminUserDetail is the full admin view of one user.
type AdminUserDetail struct {
	User                   User              `json:"user"`
	KYCRecords             []map[string]any  `json:"kyc_records"`
	VirtualAccount         *VirtualAccount   `json:"virtual_account,omitempty"`
	SalaryPayments         []SalaryPayment   `json:"salary_payments"`
	Transactions           []Transaction     `json:"transactions"`
	Wallets                []Wallet          `json:"wallets"`
	Beneficiaries          []Beneficiary     `json:"beneficiaries"`
	SplitRules             []SplitRule       `json:"split_rules"`
	SplitRuns              []SplitRunSummary `json:"split_runs"`
	RuleAllocatedThisMonth map[string]int64  `json:"rule_allocated_this_month"`
}

// AdminUserDetail loads one user's full profile.
func (s *Store) AdminUserDetail(ctx context.Context, userID string) (AdminUserDetail, error) {
	u, err := s.UserByID(ctx, userID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	d := AdminUserDetail{User: u, KYCRecords: []map[string]any{}, SalaryPayments: []SalaryPayment{}, Transactions: []Transaction{}, Wallets: []Wallet{}, Beneficiaries: []Beneficiary{}, SplitRules: []SplitRule{}, SplitRuns: []SplitRunSummary{}, RuleAllocatedThisMonth: map[string]int64{}}

	rows, err := s.pool.Query(ctx, `SELECT provider, id_type, id_last4, status, provider_ref, created_at FROM kyc_records WHERE user_id = $1::uuid ORDER BY created_at DESC`, userID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var provider, idType, last4, status string
			var providerRef *string
			var createdAt time.Time
			if err := rows.Scan(&provider, &idType, &last4, &status, &providerRef, &createdAt); err == nil {
				rec := map[string]any{"provider": provider, "id_type": idType, "id_last4": last4, "status": status, "created_at": createdAt}
				if providerRef != nil {
					rec["provider_ref"] = *providerRef
				}
				d.KYCRecords = append(d.KYCRecords, rec)
			}
		}
	}
	if va, err := s.VirtualAccountByUser(ctx, userID); err == nil {
		d.VirtualAccount = &va
	}
	if payments, err := s.ListSalaryPayments(ctx, userID, 50); err == nil {
		d.SalaryPayments = payments
	}
	if txns, err := s.ListTransactions(ctx, userID, TransactionFilter{Limit: 25}); err == nil {
		d.Transactions = txns
	}
	if wallets, err := s.ListWallets(ctx, userID); err == nil {
		d.Wallets = wallets
	}
	if bens, err := s.ListBeneficiaries(ctx, userID); err == nil {
		d.Beneficiaries = bens
	}
	if rules, err := s.ListRules(ctx, userID); err == nil {
		d.SplitRules = rules
	}
	if runs, err := s.ListSplitRuns(ctx, userID, 50); err == nil {
		d.SplitRuns = runs
	}
	if allocRows, err := s.pool.Query(ctx, `
		SELECT a.split_rule_id::text, COALESCE(SUM(a.amount_kobo), 0)
		FROM split_allocations a JOIN split_runs r ON r.id = a.split_run_id
		WHERE r.user_id = $1::uuid AND a.split_rule_id IS NOT NULL AND a.status = 'success'
		  AND date_trunc('month', r.created_at) = date_trunc('month', now())
		GROUP BY a.split_rule_id`, userID); err == nil {
		for allocRows.Next() {
			var ruleID string
			var total int64
			if scanErr := allocRows.Scan(&ruleID, &total); scanErr == nil {
				d.RuleAllocatedThisMonth[ruleID] = total
			}
		}
		allocRows.Close()
	}
	if d.SalaryPayments == nil {
		d.SalaryPayments = []SalaryPayment{}
	}
	if d.Transactions == nil {
		d.Transactions = []Transaction{}
	}
	if d.Wallets == nil {
		d.Wallets = []Wallet{}
	}
	if d.Beneficiaries == nil {
		d.Beneficiaries = []Beneficiary{}
	}
	if d.SplitRules == nil {
		d.SplitRules = []SplitRule{}
	}
	if d.SplitRuns == nil {
		d.SplitRuns = []SplitRunSummary{}
	}
	if d.KYCRecords == nil {
		d.KYCRecords = []map[string]any{}
	}
	if d.RuleAllocatedThisMonth == nil {
		d.RuleAllocatedThisMonth = map[string]int64{}
	}
	return d, nil
}

// AdminTransaction is one platform transaction joined with its customer so
// the admin history can show and search by customer (FR-31).
type AdminTransaction struct {
	Transaction
	UserEmail string `json:"user_email"`
	UserName  string `json:"user_name"`
}

const adminTransactionColumns = `t.id::text, t.type, t.status, t.amount_kobo, t.fee_kobo,
	t.reference, t.provider_ref, t.failure_reason, t.memo, COALESCE(t.wallet_id::text, ''),
	COALESCE(t.beneficiary_id::text, ''), COALESCE(t.split_run_id::text, ''), t.created_at,
	u.email::text, u.full_name`

func scanAdminTransaction(row rowScanner) (AdminTransaction, error) {
	var t AdminTransaction
	err := row.Scan(&t.ID, &t.Type, &t.Status, &t.AmountKobo, &t.FeeKobo,
		&t.Reference, &t.ProviderRef, &t.FailureReason, &t.Memo, &t.WalletID, &t.BeneficiaryID,
		&t.SplitRunID, &t.CreatedAt, &t.UserEmail, &t.UserName)
	if isNotFound(err) {
		return AdminTransaction{}, ErrNotFound
	}
	return t, err
}

// ListAdminTransactions returns transactions across users with customer
// details, text search, date, status and type filters.
func (s *Store) ListAdminTransactions(ctx context.Context, userID string, f TransactionFilter) ([]AdminTransaction, error) {
	args := []any{}
	where := []string{}
	clause := func(format string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(format, len(args)))
	}
	if strings.TrimSpace(userID) != "" {
		clause("t.user_id = $%d::uuid", strings.TrimSpace(userID))
	}
	if f.Type != "" {
		clause("t.type = $%d", f.Type)
	}
	if f.Status != "" {
		clause("t.status = $%d", f.Status)
	}
	if !f.From.IsZero() {
		clause("t.created_at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		clause("t.created_at < $%d", f.To.Add(24*time.Hour))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, "%"+q+"%")
		n := len(args)
		where = append(where, fmt.Sprintf(
			"(t.reference ILIKE $%d OR t.memo ILIKE $%d OR t.provider_ref ILIKE $%d OR u.email::text ILIKE $%d OR u.full_name ILIKE $%d)",
			n, n, n, n, n))
	}

	sql := `SELECT ` + adminTransactionColumns + `
		FROM transactions t JOIN users u ON u.id = t.user_id`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += " ORDER BY t.created_at DESC"
	args = append(args, f.Limit, f.Offset)
	sql += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminTransaction{}
	for rows.Next() {
		t, err := scanAdminTransaction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// AdminRunSummary is one run in the platform-wide admin run history. It
// records the customer, pay-in actor, provider reference and result (FR-32).
type AdminRunSummary struct {
	ID            string    `json:"id"`
	UserID        string    `json:"user_id"`
	UserEmail     string    `json:"user_email"`
	UserName      string    `json:"user_name"`
	Source        string    `json:"source"`
	ProviderRef   string    `json:"provider_ref"`
	AdminID       string    `json:"admin_id,omitempty"`
	AdminEmail    string    `json:"admin_email,omitempty"`
	TotalKobo     int64     `json:"total_kobo"`
	AllocatedKobo int64     `json:"allocated_kobo"`
	RemainderKobo int64     `json:"remainder_kobo"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// ListAllSplitRuns returns recent runs across users.
func (s *Store) ListAllSplitRuns(ctx context.Context, limit, offset int) ([]AdminRunSummary, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.user_id::text, u.email::text, u.full_name,
			CASE WHEN r.salary_payment_id IS NULL THEN 'manual' ELSE 'salary' END,
			COALESCE(sp.provider_ref, ''), COALESCE(au.id::text, ''), COALESCE(au.email::text, ''),
			r.total_kobo, r.allocated_kobo, r.remainder_kobo, r.status, r.created_at
		FROM split_runs r
		JOIN users u ON u.id = r.user_id
		LEFT JOIN salary_payments sp ON sp.id = r.salary_payment_id
		LEFT JOIN LATERAL (
			SELECT created_by FROM payin_intents
			WHERE reference = sp.provider_ref ORDER BY created_at DESC LIMIT 1
		) pi ON true
		LEFT JOIN users au ON au.id = pi.created_by
		ORDER BY r.created_at DESC LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminRunSummary{}
	for rows.Next() {
		var r AdminRunSummary
		if err := rows.Scan(&r.ID, &r.UserID, &r.UserEmail, &r.UserName, &r.Source,
			&r.ProviderRef, &r.AdminID, &r.AdminEmail, &r.TotalKobo, &r.AllocatedKobo,
			&r.RemainderKobo, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetSplitRunAdmin returns a run without an owner check.
func (s *Store) GetSplitRunAdmin(ctx context.Context, runID string) (SplitRun, error) {
	var run SplitRun
	err := s.pool.QueryRow(ctx, `
		SELECT r.id::text, COALESCE(r.salary_payment_id::text, ''), r.user_id::text,
			r.total_kobo, r.allocated_kobo, r.remainder_kobo,
			COALESCE(a.wallet_kobo, 0), COALESCE(a.transfers_kobo, 0),
			r.status, CASE WHEN r.salary_payment_id IS NULL THEN 'manual' ELSE 'salary' END,
			COALESCE(sp.provider_ref, ''), COALESCE(au.id::text, ''), COALESCE(au.email::text, ''),
			u.email::text, u.full_name, r.created_at
		FROM split_runs r
		JOIN users u ON u.id = r.user_id
		LEFT JOIN salary_payments sp ON sp.id = r.salary_payment_id
		LEFT JOIN LATERAL (
			SELECT created_by FROM payin_intents
			WHERE reference = sp.provider_ref ORDER BY created_at DESC LIMIT 1
		) pi ON true
		LEFT JOIN users au ON au.id = pi.created_by
		LEFT JOIN LATERAL (
			SELECT
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination = 'save' AND status = 'success' AND kind = 'rule'), 0) AS wallet_kobo,
				COALESCE(SUM(amount_kobo) FILTER (WHERE destination IN ('transfer', 'bills') AND status = 'success'), 0) AS transfers_kobo
			FROM split_allocations WHERE split_run_id = r.id
		) a ON true
		WHERE r.id = $1::uuid`, runID).
		Scan(&run.ID, &run.SalaryPayment, &run.UserID, &run.TotalKobo, &run.AllocatedKobo,
			&run.RemainderKobo, &run.WalletKobo, &run.TransfersKobo, &run.Status, &run.Source,
			&run.ProviderRef, &run.AdminID, &run.AdminEmail, &run.UserEmail, &run.UserName, &run.CreatedAt)
	if isNotFound(err) {
		return SplitRun{}, ErrNotFound
	}
	if err != nil {
		return SplitRun{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, COALESCE(split_rule_id::text, ''), destination, name, amount_kobo,
		       requested_kobo, available_kobo, status, skip_reason, kind, priority,
		       COALESCE(account_number, ''), COALESCE(bank_code, ''), COALESCE(wallet_id::text, '')
		FROM split_allocations WHERE split_run_id = $1::uuid ORDER BY priority, created_at`, runID)
	if err != nil {
		return SplitRun{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Allocation
		if err := rows.Scan(&a.ID, &a.SplitRuleID, &a.Destination, &a.Name, &a.AmountKobo,
			&a.RequestedKobo, &a.AvailableKobo, &a.Status, &a.SkipReason, &a.Kind,
			&a.Priority, &a.AccountNumber, &a.BankCode, &a.WalletID); err != nil {
			return SplitRun{}, err
		}
		run.Allocations = append(run.Allocations, a)
	}
	return run, rows.Err()
}

// ListDeadTransfers returns failed transfers that exhausted retries.
func (s *Store) ListDeadTransfers(ctx context.Context, limit int) ([]Transfer, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+transferColumns+` FROM transfers
		WHERE status = 'failed'
		ORDER BY updated_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Transfer{}
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ReconciliationSummary aggregates ledger health.
type ReconciliationSummary struct {
	GlobalLedgerKobo    int64 `json:"global_ledger_kobo"`
	LedgerBalanced      bool  `json:"ledger_balanced"`
	TotalUsers          int64 `json:"total_users"`
	TotalTransfers      int64 `json:"total_transfers"`
	PendingTransfers    int64 `json:"pending_transfers"`
	ProcessingTransfers int64 `json:"processing_transfers"`
	FailedTransfers     int64 `json:"failed_transfers"`
}

func (s *Store) ReconciliationSummary(ctx context.Context) (ReconciliationSummary, error) {
	var r ReconciliationSummary
	if v, err := s.GlobalLedgerKobo(ctx); err == nil {
		r.GlobalLedgerKobo = v
	} else {
		return r, err
	}
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE role='customer' AND deleted_at IS NULL`).Scan(&r.TotalUsers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers`).Scan(&r.TotalTransfers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers WHERE status='pending'`).Scan(&r.PendingTransfers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers WHERE status='processing'`).Scan(&r.ProcessingTransfers)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM transfers WHERE status='failed'`).Scan(&r.FailedTransfers)
	r.LedgerBalanced = r.GlobalLedgerKobo == 0
	return r, nil
}

// RepairRunStatuses recomputes every split run status from its allocations.
func (s *Store) RepairRunStatuses(ctx context.Context) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `SELECT id::text FROM split_runs`)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for _, id := range ids {
		if err := recomputeRunStatusTx(ctx, tx, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

// UpdateUserProfile updates a user's name and phone.
func (s *Store) UpdateUserProfile(ctx context.Context, userID, fullName, phone string) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE users SET full_name = COALESCE(NULLIF($2, ''), full_name),
			phone = COALESCE(NULLIF($3, ''), phone), updated_at = now()
		WHERE id = $1::uuid`, userID, fullName, phone)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// GetTransactionAdmin returns a transaction without an owner check.
func (s *Store) GetTransactionAdmin(ctx context.Context, id string) (AdminTransaction, error) {
	if !validUUID(id) {
		return AdminTransaction{}, ErrNotFound
	}
	return scanAdminTransaction(s.pool.QueryRow(ctx, `SELECT `+adminTransactionColumns+`
		FROM transactions t JOIN users u ON u.id = t.user_id
		WHERE t.id = $1::uuid`, id))
}
