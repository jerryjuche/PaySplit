package store

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Dashboard is the customer home view.
type Dashboard struct {
	VirtualAccount          *VirtualAccount   `json:"virtual_account,omitempty"`
	BalanceKobo             int64             `json:"balance_kobo"`
	SalaryBalanceKobo       int64             `json:"salary_balance_kobo"`
	TotalWalletKobo         int64             `json:"total_wallet_kobo"`
	TotalSalaryReceivedKobo int64             `json:"total_salary_received_kobo"`
	TotalAllocatedKobo      int64             `json:"total_allocated_kobo"`
	RecentRuns              []SplitRunSummary `json:"recent_runs"`
	Wallets                 []Wallet          `json:"wallets"`
	RecentTransactions      []Transaction     `json:"recent_transactions"`
	RunNowAvailable         bool              `json:"run_now_available"`
	EmailVerified           bool              `json:"email_verified"`
	ProfileComplete         bool              `json:"profile_complete"`
	KYCStatus               string            `json:"kyc_status"`
	NextStep                string            `json:"next_step"`
	NextSalaryDate          *string           `json:"next_salary_date,omitempty"`
	NextSplitDate           *string           `json:"next_split_date,omitempty"`
	NextSalaryExpected      bool              `json:"next_salary_expected"`
	SalaryAwaited           bool              `json:"salary_awaited"`
}

// DashboardForUser builds the home view from the ledger.
func (s *Store) DashboardForUser(ctx context.Context, userID string) (Dashboard, error) {
	d := Dashboard{
		RecentRuns:         []SplitRunSummary{},
		Wallets:            []Wallet{},
		RecentTransactions: []Transaction{},
	}

	if va, err := s.VirtualAccountByUser(ctx, userID); err == nil {
		d.VirtualAccount = &va
	} else if !errors.Is(err, ErrNotFound) {
		return Dashboard{}, err
	}

	if bal, err := s.Balance(ctx, userID); err != nil {
		return Dashboard{}, err
	} else {
		d.BalanceKobo = bal.TotalKobo
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(e.amount_kobo), 0)
		FROM ledger_entries e JOIN ledger_accounts a ON a.id = e.account_id
		WHERE a.user_id = $1::uuid AND a.code LIKE 'USER:%:WALLET-%'`, userID).Scan(&d.TotalWalletKobo); err != nil {
		return Dashboard{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_kobo), 0) FROM salary_payments WHERE user_id = $1::uuid`, userID).Scan(&d.TotalSalaryReceivedKobo); err != nil {
		return Dashboard{}, err
	}
	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount_kobo), 0) FROM split_allocations a
		JOIN split_runs r ON r.id = a.split_run_id WHERE r.user_id = $1::uuid`, userID).Scan(&d.TotalAllocatedKobo); err != nil {
		return Dashboard{}, err
	}

	salary, err := s.SalaryBalance(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}
	d.SalaryBalanceKobo = salary

	runs, err := s.ListSplitRuns(ctx, userID, 5)
	if err != nil {
		return Dashboard{}, err
	}
	d.RecentRuns = runs

	if wallets, err := s.ListWallets(ctx, userID); err != nil {
		return Dashboard{}, err
	} else {
		d.Wallets = wallets
	}
	if txns, err := s.ListTransactions(ctx, userID, TransactionFilter{Limit: 5}); err != nil {
		return Dashboard{}, err
	} else {
		d.RecentTransactions = txns
	}

	rules, err := s.ListRulesFiltered(ctx, userID, RuleStatusActive)
	if err != nil {
		return Dashboard{}, err
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}
	d.EmailVerified = user.EmailVerified
	d.KYCStatus = user.KYCStatus
	d.ProfileComplete = user.FirstName != "" && user.LastName != "" && user.Phone != "" && user.Country != ""
	d.RunNowAvailable = user.KYCStatus == KYCStatusVerified && salary > 0 && len(rules) > 0

	switch {
	case !user.EmailVerified:
		d.NextStep = "verify_email"
	case !d.ProfileComplete:
		d.NextStep = "complete_profile"
	case user.KYCStatus != KYCStatusVerified:
		d.NextStep = "verify_identity"
	case d.VirtualAccount == nil:
		d.NextStep = "create_salary_account"
	case len(rules) == 0:
		d.NextStep = "create_split_rules"
	default:
		d.NextStep = "ready"
	}

	if user.ExpectedSalaryDay >= 1 && user.ExpectedSalaryDay <= 31 {
		now := time.Now().UTC()
		expected := expectedDateForMonth(now.Year(), now.Month(), user.ExpectedSalaryDay)

		var receivedThisMonth bool
		if err := s.pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM salary_payments
				WHERE user_id = $1::uuid AND received_at >= date_trunc('month', now())
			)`, userID).Scan(&receivedThisMonth); err != nil {
			return Dashboard{}, err
		}

		next := expected
		if receivedThisMonth {
			next = expectedDateForMonth(now.Year(), now.Month()+1, user.ExpectedSalaryDay)
		} else {
			d.SalaryAwaited = !now.Before(expected)
		}

		nextDate := next.Format("2006-01-02")
		d.NextSalaryDate = &nextDate
		d.NextSplitDate = &nextDate
		d.NextSalaryExpected = true
	}

	return d, nil
}

// expectedDateForMonth clamps a day-of-month to the last day of the month.
func expectedDateForMonth(year int, month time.Month, day int) time.Time {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// KYCSession is one EasyOnboard attempt.
type KYCSession struct {
	WidgetRef      string    `json:"widget_ref"`
	UserID         string    `json:"user_id"`
	IDType         string    `json:"id_type"`
	Status         string    `json:"status"`
	IDLast4        string    `json:"id_last4,omitempty"`
	IDVerified     bool      `json:"id_verified"`
	LivenessOK     bool      `json:"liveness_ok"`
	IDCheckStatus  string    `json:"id_check_status"`
	LivenessStatus string    `json:"liveness_status"`
	ProviderUcode  string    `json:"provider_ucode,omitempty"`
	ProviderRef    string    `json:"provider_ref,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

const kycSessionColumns = `widget_ref, user_id::text, id_type, status, id_last4, id_verified, liveness_ok, id_check_status, liveness_status, provider_ucode, provider_ref, created_at`

func scanKYCSession(row rowScanner) (KYCSession, error) {
	var k KYCSession
	err := row.Scan(&k.WidgetRef, &k.UserID, &k.IDType, &k.Status, &k.IDLast4,
		&k.IDVerified, &k.LivenessOK, &k.IDCheckStatus, &k.LivenessStatus,
		&k.ProviderUcode, &k.ProviderRef, &k.CreatedAt)
	if isNotFound(err) {
		return KYCSession{}, ErrNotFound
	}
	return k, err
}

// CreateKYCSession starts a pending KYC attempt.
func (s *Store) CreateKYCSession(ctx context.Context, widgetRef, userID, idType string) (KYCSession, error) {
	return scanKYCSession(s.pool.QueryRow(ctx, `
		INSERT INTO kyc_sessions (widget_ref, user_id, id_type)
		VALUES ($1, $2::uuid, $3)
		RETURNING `+kycSessionColumns, widgetRef, userID, idType))
}

// KYCSessionByRef loads one KYC attempt.
func (s *Store) KYCSessionByRef(ctx context.Context, widgetRef string) (KYCSession, error) {
	return scanKYCSession(s.pool.QueryRow(ctx, `
		SELECT `+kycSessionColumns+` FROM kyc_sessions WHERE widget_ref = $1`, widgetRef))
}

// KYCSessionByProviderRef loads a session by the provider reference. It is a
// fallback for webhooks that echo Dojah's own reference instead of ours.
func (s *Store) KYCSessionByProviderRef(ctx context.Context, providerRef string) (KYCSession, error) {
	return scanKYCSession(s.pool.QueryRow(ctx, `
		SELECT `+kycSessionColumns+`
		FROM kyc_sessions WHERE provider_ref = $1
		ORDER BY created_at DESC LIMIT 1`, providerRef))
}

// SetKYCSessionProvider stores the hosted session code and provider reference.
func (s *Store) SetKYCSessionProvider(ctx context.Context, widgetRef, providerRef, providerUcode string) (KYCSession, error) {
	return scanKYCSession(s.pool.QueryRow(ctx, `
		UPDATE kyc_sessions SET
			provider_ref = CASE WHEN $2 <> '' THEN $2 ELSE provider_ref END,
			provider_ucode = CASE WHEN $3 <> '' THEN $3 ELSE provider_ucode END,
			updated_at = now()
		WHERE widget_ref = $1
		RETURNING `+kycSessionColumns, widgetRef, providerRef, providerUcode))
}

// LatestKYCSessionByUser loads the most recent attempt for the status view.
func (s *Store) LatestKYCSessionByUser(ctx context.Context, userID string) (KYCSession, error) {
	return scanKYCSession(s.pool.QueryRow(ctx, `
		SELECT `+kycSessionColumns+`
		FROM kyc_sessions WHERE user_id = $1::uuid
		ORDER BY created_at DESC LIMIT 1`, userID))
}

// RecordIDCheckForUser stores a successful BVN/NIN check on a session while
// leaving liveness pending. It can never approve the user on its own.
func (s *Store) RecordIDCheckForUser(ctx context.Context, userID, widgetRef, idType, last4, providerRef string) (KYCSession, error) {
	k, err := scanKYCSession(s.pool.QueryRow(ctx, `
		INSERT INTO kyc_sessions (
			widget_ref, user_id, id_type, status, id_last4, id_verified, id_check_status, provider_ref
		) VALUES ($1, $2::uuid, $3, 'pending', $4, true, 'passed', $5)
		ON CONFLICT (widget_ref) DO UPDATE SET
			id_verified = true,
			id_check_status = 'passed',
			id_last4 = CASE WHEN EXCLUDED.id_last4 <> '' THEN EXCLUDED.id_last4 ELSE kyc_sessions.id_last4 END,
			provider_ref = CASE WHEN EXCLUDED.provider_ref <> '' THEN EXCLUDED.provider_ref ELSE kyc_sessions.provider_ref END,
			updated_at = now()
		WHERE kyc_sessions.user_id = EXCLUDED.user_id
		RETURNING `+kycSessionColumns,
		widgetRef, userID, idType, last4, providerRef))
	if err != nil {
		return KYCSession{}, err
	}
	if err := s.SetKYCStatus(ctx, userID, KYCStatusInProgress); err != nil && !errors.Is(err, ErrNotFound) {
		return KYCSession{}, err
	}
	return k, nil
}

// RecordDojahResult stores the Dojah outcome. Verification needs both checks.
func (s *Store) RecordDojahResult(ctx context.Context, widgetRef string, idOK, livenessOK bool, last4, providerRef string) (KYCSession, bool, error) {
	idStatus, liveStatus := "not_started", "not_started"
	if idOK {
		idStatus = "passed"
	}
	if livenessOK {
		liveStatus = "passed"
	}
	return s.RecordDojahOutcome(ctx, widgetRef, idStatus, liveStatus, last4, providerRef, "")
}

// RecordDojahOutcome stores stage-level results without ever downgrading a
// check that already passed. Only the signed webhook calls this.
func (s *Store) RecordDojahOutcome(ctx context.Context, widgetRef, idStatus, livenessStatus, last4, providerRef, eventStatus string) (KYCSession, bool, error) {
	k, err := scanKYCSession(s.pool.QueryRow(ctx, `
		UPDATE kyc_sessions SET
			id_verified = id_verified OR $2 = 'passed',
			liveness_ok = liveness_ok OR $3 = 'passed',
			id_check_status = CASE
				WHEN id_check_status = 'passed' THEN 'passed'
				WHEN $2 = 'passed' THEN 'passed'
				WHEN $2 = 'failed' THEN 'failed'
				WHEN $2 = 'pending' AND id_check_status = 'not_started' THEN 'pending'
				ELSE id_check_status END,
			liveness_status = CASE
				WHEN liveness_status = 'passed' THEN 'passed'
				WHEN $3 = 'passed' THEN 'passed'
				WHEN $3 = 'failed' THEN 'failed'
				WHEN $3 = 'pending_review' THEN 'pending_review'
				WHEN $3 = 'in_progress' AND liveness_status = 'not_started' THEN 'in_progress'
				ELSE liveness_status END,
			id_last4 = CASE WHEN $4 <> '' THEN $4 ELSE id_last4 END,
			provider_ref = CASE WHEN $5 <> '' THEN $5 ELSE provider_ref END,
			status = CASE
				WHEN (id_verified OR $2 = 'passed') AND (liveness_ok OR $3 = 'passed') THEN 'verified'
				ELSE 'pending' END,
			updated_at = now()
		WHERE widget_ref = $1
		RETURNING `+kycSessionColumns,
		widgetRef, idStatus, livenessStatus, last4, providerRef))
	if err != nil {
		return KYCSession{}, false, err
	}

	terminalFailure := strings.EqualFold(eventStatus, "failed") || strings.EqualFold(eventStatus, "abandoned")
	terminalSuccess := eventStatus == "" ||
		strings.EqualFold(eventStatus, "completed") ||
		strings.EqualFold(eventStatus, "verified")
	// FR-04: approval needs both the BVN/NIN identity check and the liveness
	// check. RecordDojahOutcome never downgrades a check that already passed.
	verified := k.IDVerified && k.LivenessOK && terminalSuccess && !terminalFailure
	if verified {
		if err := s.SetKYCVerified(ctx, k.UserID, "dojah", k.IDType, k.IDLast4, k.ProviderRef); err != nil && !isUniqueErr(err) {
			return KYCSession{}, false, err
		}
		return k, true, nil
	}

	prev := ""
	_ = s.pool.QueryRow(ctx, `SELECT kyc_status FROM users WHERE id = $1::uuid`, k.UserID).Scan(&prev)
	next := KYCStatusInProgress
	switch {
	case strings.EqualFold(eventStatus, "rejected"):
		next = KYCStatusRejected
	case terminalFailure:
		if prev == KYCStatusApproved {
			next = KYCStatusReverificationRequired
		} else {
			next = KYCStatusActionRequired
		}
	case k.IDCheckStatus == "failed" || k.LivenessStatus == "failed":
		if prev == KYCStatusApproved {
			next = KYCStatusReverificationRequired
		} else {
			next = KYCStatusActionRequired
		}
	case k.LivenessStatus == "pending_review":
		next = KYCStatusPendingReview
	}
	if err := s.SetKYCStatus(ctx, k.UserID, next); err != nil && !errors.Is(err, ErrNotFound) {
		return KYCSession{}, false, err
	}
	return k, false, nil
}

func isUniqueErr(err error) bool { return isUnique(err) }
