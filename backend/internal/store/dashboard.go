package store

import (
	"context"
	"errors"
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
	RunNowAvailable         bool              `json:"run_now_available"`
	NextSalaryDate          *string           `json:"next_salary_date,omitempty"`
	NextSalaryExpected      bool              `json:"next_salary_expected"`
}

// DashboardForUser builds the home view from the ledger.
func (s *Store) DashboardForUser(ctx context.Context, userID string) (Dashboard, error) {
	d := Dashboard{RecentRuns: []SplitRunSummary{}}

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

	rules, err := s.ListRulesFiltered(ctx, userID, RuleStatusActive)
	if err != nil {
		return Dashboard{}, err
	}
	user, err := s.UserByID(ctx, userID)
	if err != nil {
		return Dashboard{}, err
	}
	d.RunNowAvailable = user.KYCStatus == KYCStatusVerified && salary > 0 && len(rules) > 0

	// Expected, not scheduled: PaySplit does not know the employer's date.
	next := time.Now().AddDate(0, 1, 0).Format("2006-01-02")
	d.NextSalaryDate = &next
	d.NextSalaryExpected = true

	return d, nil
}

// KYCSession is one EasyOnboard attempt.
type KYCSession struct {
	WidgetRef   string    `json:"widget_ref"`
	UserID      string    `json:"user_id"`
	IDType      string    `json:"id_type"`
	Status      string    `json:"status"`
	IDLast4     string    `json:"id_last4,omitempty"`
	IDVerified  bool      `json:"id_verified"`
	LivenessOK  bool      `json:"liveness_ok"`
	ProviderRef string    `json:"provider_ref,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// CreateKYCSession starts a pending KYC attempt.
func (s *Store) CreateKYCSession(ctx context.Context, widgetRef, userID, idType string) (KYCSession, error) {
	var k KYCSession
	err := s.pool.QueryRow(ctx, `
		INSERT INTO kyc_sessions (widget_ref, user_id, id_type)
		VALUES ($1, $2::uuid, $3)
		RETURNING widget_ref, user_id::text, id_type, status, id_last4, id_verified, liveness_ok, provider_ref, created_at`,
		widgetRef, userID, idType).
		Scan(&k.WidgetRef, &k.UserID, &k.IDType, &k.Status, &k.IDLast4, &k.IDVerified, &k.LivenessOK, &k.ProviderRef, &k.CreatedAt)
	return k, err
}

// KYCSessionByRef loads one KYC attempt.
func (s *Store) KYCSessionByRef(ctx context.Context, widgetRef string) (KYCSession, error) {
	var k KYCSession
	err := s.pool.QueryRow(ctx, `
		SELECT widget_ref, user_id::text, id_type, status, id_last4, id_verified, liveness_ok, provider_ref, created_at
		FROM kyc_sessions WHERE widget_ref = $1`, widgetRef).
		Scan(&k.WidgetRef, &k.UserID, &k.IDType, &k.Status, &k.IDLast4, &k.IDVerified, &k.LivenessOK, &k.ProviderRef, &k.CreatedAt)
	if isNotFound(err) {
		return KYCSession{}, ErrNotFound
	}
	return k, err
}

// RecordDojahResult stores the Dojah outcome. Verification needs both checks.
func (s *Store) RecordDojahResult(ctx context.Context, widgetRef string, idOK, livenessOK bool, last4, providerRef string) (KYCSession, bool, error) {
	status := "pending"
	if idOK && livenessOK {
		status = "verified"
	} else if !idOK {
		status = "failed"
	}

	var k KYCSession
	err := s.pool.QueryRow(ctx, `
		UPDATE kyc_sessions SET
			id_verified = id_verified OR $2,
			liveness_ok = liveness_ok OR $3,
			id_last4 = CASE WHEN $4 <> '' THEN $4 ELSE id_last4 END,
			provider_ref = CASE WHEN $5 <> '' THEN $5 ELSE provider_ref END,
			status = $6,
			updated_at = now()
		WHERE widget_ref = $1
		RETURNING widget_ref, user_id::text, id_type, status, id_last4, id_verified, liveness_ok, provider_ref, created_at`,
		widgetRef, idOK, livenessOK, last4, providerRef, status).
		Scan(&k.WidgetRef, &k.UserID, &k.IDType, &k.Status, &k.IDLast4, &k.IDVerified, &k.LivenessOK, &k.ProviderRef, &k.CreatedAt)
	if isNotFound(err) {
		return KYCSession{}, false, ErrNotFound
	}
	if err != nil {
		return KYCSession{}, false, err
	}

	verified := k.IDVerified && k.LivenessOK
	if verified {
		if err := s.SetKYCVerified(ctx, k.UserID, "dojah", k.IDType, k.IDLast4, k.ProviderRef); err != nil && !isUniqueErr(err) {
			return KYCSession{}, false, err
		}
	}
	return k, verified, nil
}

func isUniqueErr(err error) bool { return isUnique(err) }
