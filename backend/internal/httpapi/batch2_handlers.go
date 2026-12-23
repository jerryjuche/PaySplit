package httpapi

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// --- Banks ---

func (a *API) listBanks(w http.ResponseWriter, r *http.Request) {
	if a.paystack == nil || a.cfg.Paystack.SecretKey == "" {
		writeError(w, http.StatusServiceUnavailable, "provider_unconfigured", "Paystack is not configured.")
		return
	}
	banks, err := a.paystack.ListBanks(r.Context())
	if err != nil {
		a.log.Warn("list banks", "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", "Could not load banks. Try again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"banks": banks, "test_mode": a.paystack.TestMode()})
}

type resolveRequest struct {
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
}

func (a *API) resolveBankAccount(w http.ResponseWriter, r *http.Request) {
	var req resolveRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.AccountNumber = strings.TrimSpace(req.AccountNumber)
	req.BankCode = strings.TrimSpace(req.BankCode)
	if len(req.AccountNumber) != 10 || req.BankCode == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "Send a 10 digit account_number and a bank_code.")
		return
	}
	if a.paystack == nil || a.cfg.Paystack.SecretKey == "" {
		writeError(w, http.StatusServiceUnavailable, "provider_unconfigured", "Paystack is not configured.")
		return
	}

	resolved, err := a.paystack.ResolveAccount(r.Context(), req.AccountNumber, req.BankCode)
	if err != nil {
		a.log.Warn("resolve account", "error", err)
		status, code, msg := resolveProviderError(err)
		writeError(w, status, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": resolved})
}

func resolveProviderError(err error) (int, string, string) {
	var apiErr *paystack.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests &&
		strings.Contains(strings.ToLower(apiErr.Message), "test mode") {
		return http.StatusTooManyRequests, "provider_rate_limited",
			fmt.Sprintf("Paystack test mode allows 3 live bank account lookups per day. Use Zenith Bank (code %s) with account %s, or use a Paystack live key.",
				paystack.TestTransferBankCode, paystack.TestTransferAccountNumber)
	}
	return http.StatusUnprocessableEntity, "resolve_failed",
		"The account could not be resolved. Check the account number and bank, then try again."
}

// --- Beneficiaries ---

func maskAccount(number string) string {
	if len(number) <= 4 {
		return "****"
	}
	return strings.Repeat("*", len(number)-4) + number[len(number)-4:]
}

func maskBeneficiaries(list []store.Beneficiary) []store.Beneficiary {
	out := make([]store.Beneficiary, len(list))
	for i, b := range list {
		b.AccountNumber = maskAccount(b.AccountNumber)
		out[i] = b
	}
	return out
}

type beneficiaryRequest struct {
	Name          string `json:"name"`
	Category      string `json:"category"`
	Narration     string `json:"narration"`
	BankCode      string `json:"bank_code"`
	BankName      string `json:"bank_name"`
	AccountNumber string `json:"account_number"`
}

type beneficiaryUpdateRequest struct {
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Narration *string `json:"narration"`
}

// attachBeneficiaryRuleState fills the linked rule, active flag and next split
// date for beneficiaries before the account number is masked.
func (a *API) attachBeneficiaryRuleState(ctx context.Context, userID string, list []store.Beneficiary) {
	rules, err := a.db.ListRulesFiltered(ctx, userID, "")
	if err != nil {
		return
	}
	var nextSplit *string
	if dash, err := a.db.DashboardForUser(ctx, userID); err == nil {
		nextSplit = dash.NextSplitDate
	}
	for i := range list {
		for _, rule := range rules {
			if rule.Destination == "save" {
				continue
			}
			if rule.AccountNumber == list[i].AccountNumber && rule.BankCode == list[i].BankCode {
				linked := rule
				if linked.AccountNumber != "" {
					linked.AccountNumber = maskAccount(linked.AccountNumber)
				}
				list[i].LinkedRule = &linked
				list[i].HasActiveRule = rule.Status == store.RuleStatusActive
				if list[i].HasActiveRule {
					list[i].NextSplitDate = nextSplit
				}
				break
			}
		}
	}
}

func (a *API) listBeneficiaries(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r)
	list, err := a.db.ListBeneficiaries(r.Context(), userID)
	if err != nil {
		a.fail(w, "list beneficiaries", err)
		return
	}
	a.attachBeneficiaryRuleState(r.Context(), userID, list)
	writeJSON(w, http.StatusOK, map[string]any{"beneficiaries": maskBeneficiaries(list)})
}

func (a *API) getBeneficiary(w http.ResponseWriter, r *http.Request) {
	b, err := a.db.GetBeneficiary(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Beneficiary not found.")
		return
	}
	if err != nil {
		a.fail(w, "get beneficiary", err)
		return
	}
	list := []store.Beneficiary{b}
	a.attachBeneficiaryRuleState(r.Context(), userIDFrom(r), list)
	masked := maskBeneficiaries(list)
	writeJSON(w, http.StatusOK, map[string]any{"beneficiary": masked[0]})
}

func (a *API) createBeneficiary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req beneficiaryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	req.Narration = strings.TrimSpace(req.Narration)
	req.AccountNumber = strings.TrimSpace(req.AccountNumber)
	req.BankCode = strings.TrimSpace(req.BankCode)
	req.BankName = strings.TrimSpace(req.BankName)
	if req.Name == "" || len(req.AccountNumber) != 10 || req.BankCode == "" || req.BankName == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "Send name, bank_name, a 10 digit account_number and bank_code.")
		return
	}
	category, err := store.NormalizeBeneficiaryCategory(req.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_category", "Choose a category: Family, Personal, Rent, Utilities, Education, Bills, or Other.")
		return
	}
	if a.paystack == nil || a.cfg.Paystack.SecretKey == "" {
		writeError(w, http.StatusServiceUnavailable, "provider_unconfigured", "Paystack is not configured.")
		return
	}

	resolved, err := a.paystack.ResolveAccount(r.Context(), req.AccountNumber, req.BankCode)
	if err != nil {
		a.log.Warn("resolve beneficiary", "error", err)
		status, code, msg := resolveProviderError(err)
		writeError(w, status, code, msg)
		return
	}

	recipient, err := a.paystack.CreateTransferRecipient(r.Context(), paystack.CreateTransferRecipientInput{
		BeneficiaryName: resolved.AccountName,
		BankCode:        req.BankCode,
		AccountNumber:   req.AccountNumber,
		Currency:        "NGN",
	})
	if err != nil {
		a.log.Warn("create recipient", "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", "Paystack did not create the recipient.")
		return
	}

	saved, err := a.db.CreateBeneficiary(r.Context(), userIDFrom(r), store.Beneficiary{
		Name:          req.Name,
		Category:      category,
		Narration:     req.Narration,
		BankCode:      req.BankCode,
		BankName:      req.BankName,
		AccountNumber: req.AccountNumber,
		AccountName:   resolved.AccountName,
		RecipientCode: recipient.RecipientCode,
	})
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "beneficiary_exists", "This account is already saved.")
		return
	}
	if err != nil {
		a.fail(w, "save beneficiary", err)
		return
	}
	a.audit(r, "beneficiary.create", "beneficiary", saved.ID, map[string]any{"category": saved.Category})
	masked := maskBeneficiaries([]store.Beneficiary{saved})
	writeJSON(w, http.StatusCreated, map[string]any{"beneficiary": masked[0]})
}

func (a *API) updateBeneficiary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req beneficiaryUpdateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)

	category := ""
	if req.Category != "" {
		normalized, err := store.NormalizeBeneficiaryCategory(req.Category)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_category", "Choose a category: Family, Personal, Rent, Utilities, Education, Bills, or Other.")
			return
		}
		category = normalized
	}
	var narration *string
	if req.Narration != nil {
		value := strings.TrimSpace(*req.Narration)
		narration = &value
	}

	saved, err := a.db.UpdateBeneficiary(r.Context(), userIDFrom(r), r.PathValue("id"),
		req.Name, category, "", narration)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Beneficiary not found.")
		return
	}
	if err != nil {
		a.fail(w, "update beneficiary", err)
		return
	}
	a.audit(r, "beneficiary.update", "beneficiary", saved.ID, nil)
	masked := maskBeneficiaries([]store.Beneficiary{saved})
	writeJSON(w, http.StatusOK, map[string]any{"beneficiary": masked[0]})
}

func (a *API) deleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	err := a.db.DeleteBeneficiary(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Beneficiary not found.")
		return
	}
	if err != nil {
		a.fail(w, "delete beneficiary", err)
		return
	}
	a.audit(r, "beneficiary.delete", "beneficiary", r.PathValue("id"), nil)
	w.WriteHeader(http.StatusNoContent)
}

// createBeneficiaryRule creates a draft split rule for a saved beneficiary.
type beneficiaryRuleRequest struct {
	Name             string `json:"name"`
	Destination      string `json:"destination"`
	AllocationMethod string `json:"allocation_method"`
	ValueBps         int64  `json:"value_bps"`
	AmountKobo       int64  `json:"amount_kobo"`
	Priority         int    `json:"priority"`
}

func (a *API) createBeneficiaryRule(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	b, err := a.db.GetBeneficiary(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Beneficiary not found.")
		return
	}
	if err != nil {
		a.fail(w, "load beneficiary", err)
		return
	}
	var req beneficiaryRuleRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	method := strings.ToLower(strings.TrimSpace(req.AllocationMethod))
	if method == "" {
		if req.AmountKobo > 0 {
			method = "fixed"
		} else {
			method = "percentage"
		}
	}
	switch method {
	case "percentage":
		if req.ValueBps <= 0 || req.ValueBps > 10000 {
			writeError(w, http.StatusBadRequest, "invalid_rules", "value_bps must be between 1 and 10000 for a percentage rule.")
			return
		}
		req.AmountKobo = 0
	case "fixed":
		if req.AmountKobo <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_rules", "amount_kobo must be positive for a fixed rule.")
			return
		}
		req.ValueBps = 0
	default:
		writeError(w, http.StatusBadRequest, "invalid_rules", `allocation_method must be "percentage" or "fixed".`)
		return
	}

	destination := strings.ToLower(strings.TrimSpace(req.Destination))
	if destination == "" {
		destination = "transfer"
	}
	if destination != "transfer" && destination != "bills" {
		writeError(w, http.StatusBadRequest, "invalid_rules", `destination must be "transfer" or "bills".`)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = b.Name
	}
	existing, err := a.db.ListRules(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "list rules", err)
		return
	}
	priority := req.Priority
	if priority < 1 || priority > 10 {
		priority = len(existing) + 1
		if priority > 10 {
			priority = 10
		}
	}
	rule := store.SplitRule{
		Name: name, Destination: destination, AllocationMethod: method,
		ValueBps: req.ValueBps, AmountKobo: req.AmountKobo, Priority: priority,
		AccountName: b.AccountName, AccountNumber: b.AccountNumber,
		BankCode: b.BankCode, BankName: b.BankName,
		Status: store.RuleStatusDraft, Active: false,
	}
	duplicate, err := a.db.RuleDestinationExists(r.Context(), userIDFrom(r), rule)
	if err != nil {
		a.fail(w, "check rule destination", err)
		return
	}
	if duplicate {
		writeError(w, http.StatusConflict, "RULE_EXISTS_FOR_DESTINATION",
			"A rule for this destination already exists. Edit or delete it first.")
		return
	}
	saved, err := a.db.CreateRule(r.Context(), userIDFrom(r), rule)
	if err != nil {
		a.fail(w, "create beneficiary rule", err)
		return
	}
	a.audit(r, "rule.create", "split_rule", saved.ID, map[string]any{"status": saved.Status})
	writeJSON(w, http.StatusCreated, map[string]any{"rule": saved})
}

// --- Splits ---

func (a *API) previewSplit(w http.ResponseWriter, r *http.Request) {
	preview, err := a.db.PreviewSplit(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "preview split", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"preview": preview})
}

func (a *API) runNow(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "Idempotency-Key header is required.")
		return
	}

	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != store.KYCStatusVerified {
		writeError(w, http.StatusForbidden, "kyc_required", "KYC must be verified first.")
		return
	}

	result, err := a.db.RunNow(r.Context(), userIDFrom(r), key)
	switch {
	case errors.Is(err, store.ErrInsufficientFunds):
		writeError(w, http.StatusUnprocessableEntity, "no_salary_balance", "There is no unallocated salary to split.")
		return
	case errors.Is(err, store.ErrWalletNotFound):
		writeError(w, http.StatusUnprocessableEntity, "wallet_not_found", "A rule points to a wallet that is gone.")
		return
	case errors.Is(err, store.ErrMovementBusy):
		writeError(w, http.StatusConflict, "movement_in_progress", "This run is still processing.")
		return
	case err != nil:
		a.fail(w, "run now", err)
		return
	}

	// The worker sends every pending payout. Nothing is dispatched inline here,
	// so a transfer can never be sent twice.
	a.audit(r, "split.run_now", "split_run", result.RunID, map[string]any{
		"amount_kobo": result.TotalKobo, "status": result.Status,
	})
	writeJSON(w, http.StatusOK, map[string]any{"run": result})
}

func (a *API) splitHistory(w http.ResponseWriter, r *http.Request) {
	runs, err := a.db.ListSplitRuns(r.Context(), userIDFrom(r), 50)
	if err != nil {
		a.fail(w, "split history", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs})
}

func (a *API) splitHistoryDetail(w http.ResponseWriter, r *http.Request) {
	run, err := a.db.SplitRunByID(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Split run not found.")
		return
	}
	if err != nil {
		a.fail(w, "split run", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

// --- Dashboard ---

func (a *API) dashboard(w http.ResponseWriter, r *http.Request) {
	data, err := a.db.DashboardForUser(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "dashboard", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"dashboard": data})
}

// --- Transactions ---

func (a *API) listTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.TransactionFilter{
		Type:          q.Get("type"),
		Status:        q.Get("status"),
		WalletID:      q.Get("wallet_id"),
		BeneficiaryID: q.Get("beneficiary_id"),
		Query:         strings.TrimSpace(q.Get("q")),
		Limit:         50,
	}
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			f.Limit = n
		}
	}
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			f.Offset = n
		}
	}
	if raw := q.Get("from"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			f.From = t
		}
	}
	if raw := q.Get("to"); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			f.To = t
		}
	}

	list, err := a.db.ListTransactions(r.Context(), userIDFrom(r), f)
	if err != nil {
		a.fail(w, "list transactions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": list})
}

func (a *API) getTransaction(w http.ResponseWriter, r *http.Request) {
	txn, err := a.db.GetTransaction(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Transaction not found.")
		return
	}
	if err != nil {
		a.fail(w, "get transaction", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transaction": txn})
}

// --- Statement export ---

func (a *API) exportStatement(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := strings.ToLower(q.Get("format"))
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "pdf" {
		writeError(w, http.StatusBadRequest, "bad_format", "format must be csv or pdf.")
		return
	}

	to := time.Now()
	from := to.AddDate(0, 0, -30)
	if raw := q.Get("from"); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_date", "from must be YYYY-MM-DD.")
			return
		}
		from = t
	}
	if raw := q.Get("to"); raw != "" {
		t, err := time.Parse("2006-01-02", raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_date", "to must be YYYY-MM-DD.")
			return
		}
		to = t
	}
	if to.Before(from) {
		writeError(w, http.StatusBadRequest, "bad_date", "to must not be before from.")
		return
	}

	rows, err := a.db.StatementBetween(r.Context(), userIDFrom(r), from, to)
	if err != nil {
		a.fail(w, "statement", err)
		return
	}

	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="statement-%s.csv"`, to.Format("2006-01-02")))
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"id", "txn_id", "account", "amount_kobo", "memo", "created_at"})
		for _, row := range rows {
			_ = cw.Write([]string{
				strconv.FormatInt(row.ID, 10), row.TxnID, row.Account,
				strconv.FormatInt(row.AmountKobo, 10), row.Memo,
				row.CreatedAt.UTC().Format(time.RFC3339),
			})
		}
		cw.Flush()
		return
	}

	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}

	writeStatementPDF(w, from, to, rows, user)
}
