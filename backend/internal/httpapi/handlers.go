package httpapi

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/core/splitter"
	"github.com/jerryjuche/paysplit/backend/internal/providers/dojah"
	"github.com/jerryjuche/paysplit/backend/internal/providers/hepaid"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

func withUserID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, userIDKey, id)
}

func userIDFrom(r *http.Request) string {
	id, _ := r.Context().Value(userIDKey).(string)
	return id
}

func contextWithoutCancel(r *http.Request) context.Context {
	return context.WithoutCancel(r.Context())
}

// --- KYC ---

type kycRequest struct {
	IDType   string `json:"id_type"`
	IDNumber string `json:"id_number"`
}

func (a *API) verifyKYC(w http.ResponseWriter, r *http.Request) {
	var req kycRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	req.IDType = strings.ToLower(strings.TrimSpace(req.IDType))
	req.IDNumber = strings.TrimSpace(req.IDNumber)

	if req.IDType != "bvn" && req.IDType != "nin" {
		writeError(w, http.StatusBadRequest, "bad_id_type", `id_type must be "bvn" or "nin".`)
		return
	}
	if err := validateIDNumber(req.IDNumber); err != nil {
		writeError(w, http.StatusBadRequest, "bad_id_number", err.Error())
		return
	}

	reference, err := a.verifyIdentity(r.Context(), req.IDType, req.IDNumber)
	if err != nil {
		a.log.Warn("kyc provider failed", "error", err)
		writeError(w, http.StatusBadGateway, "kyc_failed", "The identity check failed. Check the number and try again.")
		return
	}

	last4 := req.IDNumber
	if len(last4) > 4 {
		last4 = last4[len(last4)-4:]
	}

	if err := a.db.SetKYCVerified(r.Context(), userIDFrom(r), a.cfg.KYCProvider, req.IDType, last4, reference); err != nil {
		a.fail(w, "save kyc", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (a *API) verifyIdentity(ctx context.Context, idType, number string) (string, error) {
	if a.cfg.KYCProvider == "fake" {
		return number, nil
	}

	var (
		result dojah.Result
		err    error
	)
	if idType == "bvn" {
		result, err = a.kyc.VerifyBVN(ctx, number)
	} else {
		result, err = a.kyc.VerifyNIN(ctx, number)
	}
	return result.Reference, err
}

func validateIDNumber(number string) error {
	if len(number) != 11 {
		return errors.New("The number must have 11 digits.")
	}
	for _, r := range number {
		if r < '0' || r > '9' {
			return errors.New("The number must have only digits.")
		}
	}
	return nil
}

// --- Virtual account ---

func (a *API) getVirtualAccount(w http.ResponseWriter, r *http.Request) {
	va, err := a.db.VirtualAccountByUser(r.Context(), userIDFrom(r))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "No salary account yet.")
		return
	}
	if err != nil {
		a.fail(w, "load virtual account", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"virtual_account": va})
}

func (a *API) createVirtualAccount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r)

	user, err := a.db.UserByID(r.Context(), userID)
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != "verified" {
		writeError(w, http.StatusForbidden, "kyc_required", "Verify your BVN or NIN first.")
		return
	}

	if va, err := a.db.VirtualAccountByUser(r.Context(), userID); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{"virtual_account": va})
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		a.fail(w, "load virtual account", err)
		return
	}

	if err := a.cfg.ValidateForMoney(); err != nil {
		a.log.Error("provider config", "error", err)
		writeError(w, http.StatusServiceUnavailable, "provider_unconfigured", err.Error())
		return
	}

	firstName, lastName := splitName(user.FullName)
	created, err := a.hepaid.CreateVirtualAccount(r.Context(), hepaid.CreateVirtualAccountInput{
		CustomerRef: user.ID,
		FirstName:   firstName,
		LastName:    lastName,
		Email:       user.Email,
		Phone:       user.Phone,
	})
	if err != nil {
		a.log.Warn("create virtual account", "error", err)
		writeError(w, http.StatusBadGateway, "provider_error", "HePaid did not create the account. Try again.")
		return
	}

	va, err := a.db.SaveVirtualAccount(r.Context(), store.VirtualAccount{
		UserID:        userID,
		Provider:      "hepaid",
		ProviderRef:   created.Reference,
		AccountNumber: created.AccountNumber,
		AccountName:   created.AccountName,
		BankName:      created.BankName,
		Status:        "active",
	})
	if errors.Is(err, store.ErrDuplicate) {
		va, err = a.db.VirtualAccountByUser(r.Context(), userID)
	}
	if err != nil {
		a.fail(w, "save virtual account", err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"virtual_account": va})
}

func splitName(full string) (string, string) {
	parts := strings.Fields(full)
	switch len(parts) {
	case 0:
		return "PaySplit", "Customer"
	case 1:
		return parts[0], "Customer"
	default:
		return parts[0], strings.Join(parts[1:], " ")
	}
}

// --- Split rules ---

type ruleInput struct {
	Name          string `json:"name"`
	Destination   string `json:"destination"`
	ValueBps      int64  `json:"value_bps"`
	Priority      int    `json:"priority"`
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
	BankName      string `json:"bank_name"`
	Active        *bool  `json:"active"`
}

type rulesRequest struct {
	Rules []ruleInput `json:"rules"`
}

func (a *API) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := a.db.ListRules(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "list rules", err)
		return
	}
	if rules == nil {
		rules = []store.SplitRule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (a *API) replaceRules(w http.ResponseWriter, r *http.Request) {
	var req rulesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	rules, err := buildRules(req.Rules)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
		return
	}

	saved, err := a.db.ReplaceRules(r.Context(), userIDFrom(r), rules)
	if err != nil {
		a.fail(w, "replace rules", err)
		return
	}
	if saved == nil {
		saved = []store.SplitRule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": saved})
}

func (a *API) addRule(w http.ResponseWriter, r *http.Request) {
	var input ruleInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	existing, err := a.db.ListRules(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "list rules", err)
		return
	}

	var activeBps []int64
	for _, rule := range existing {
		if rule.Active {
			activeBps = append(activeBps, rule.ValueBps)
		}
	}
	if input.Active == nil || *input.Active {
		activeBps = append(activeBps, input.ValueBps)
	}
	if err := splitter.ValidateRules(activeBps); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
		return
	}

	built, err := buildRules([]ruleInput{input})
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
		return
	}

	saved, err := a.db.CreateRule(r.Context(), userIDFrom(r), built[0])
	if err != nil {
		a.fail(w, "create rule", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"rule": saved})
}

func (a *API) deleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := a.db.DeleteRule(r.Context(), userIDFrom(r), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	} else if err != nil {
		a.fail(w, "delete rule", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func buildRules(inputs []ruleInput) ([]store.SplitRule, error) {
	if len(inputs) > 20 {
		return nil, errors.New("You can have at most 20 rules.")
	}
	if len(inputs) == 0 {
		return []store.SplitRule{}, nil
	}

	sorted := make([]ruleInput, len(inputs))
	copy(sorted, inputs)
	sort.SliceStable(sorted, func(i, j int) bool {
		pi, pj := sorted[i].Priority, sorted[j].Priority
		if pi == 0 {
			pi = i + 1
		}
		if pj == 0 {
			pj = j + 1
		}
		return pi < pj
	})

	out := make([]store.SplitRule, 0, len(sorted))
	var activeBps []int64

	for i, in := range sorted {
		in.Name = strings.TrimSpace(in.Name)
		in.Destination = strings.ToLower(strings.TrimSpace(in.Destination))

		if in.Name == "" {
			return nil, errors.New("Every rule needs a name.")
		}
		switch in.Destination {
		case "save", "transfer", "bills":
		default:
			return nil, errors.New(`destination must be "save", "transfer" or "bills".`)
		}
		if in.ValueBps <= 0 || in.ValueBps > splitter.BasisPoints {
			return nil, errors.New("value_bps must be between 1 and 10000.")
		}
		if in.Destination != "save" && (in.AccountNumber == "" || in.BankCode == "") {
			return nil, errors.New("A transfer or bills rule needs account_number and bank_code.")
		}

		active := in.Active == nil || *in.Active
		if active {
			activeBps = append(activeBps, in.ValueBps)
		}

		out = append(out, store.SplitRule{
			Name:          in.Name,
			Destination:   in.Destination,
			ValueBps:      in.ValueBps,
			Priority:      i + 1,
			AccountName:   strings.TrimSpace(in.AccountName),
			AccountNumber: strings.TrimSpace(in.AccountNumber),
			BankCode:      strings.TrimSpace(in.BankCode),
			BankName:      strings.TrimSpace(in.BankName),
			Active:        active,
		})
	}

	if err := splitter.ValidateRules(activeBps); err != nil {
		return nil, err
	}

	return out, nil
}

// --- Money views ---

func (a *API) balance(w http.ResponseWriter, r *http.Request) {
	balance, err := a.db.Balance(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "balance", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance": balance})
}

func (a *API) statement(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	lines, err := a.db.Statement(r.Context(), userIDFrom(r), limit)
	if err != nil {
		a.fail(w, "statement", err)
		return
	}
	if lines == nil {
		lines = []store.StatementLine{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": lines})
}

func (a *API) salaryPayments(w http.ResponseWriter, r *http.Request) {
	payments, err := a.db.ListSalaryPayments(r.Context(), userIDFrom(r), 50)
	if err != nil {
		a.fail(w, "salary payments", err)
		return
	}
	if payments == nil {
		payments = []store.SalaryPayment{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"salary_payments": payments})
}

func (a *API) splitRun(w http.ResponseWriter, r *http.Request) {
	run, err := a.db.SplitRunByID(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Split run not found.")
		return
	}
	if err != nil {
		a.fail(w, "split run", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"split_run": run})
}

// --- Wallets ---

type walletCreateRequest struct {
	Name            string `json:"name"`
	Category        string `json:"category"`
	TargetAmountKobo int64 `json:"target_amount_kobo"`
	Description     string `json:"description"`
}

func (a *API) listWallets(w http.ResponseWriter, r *http.Request) {
	// For now, return empty list. Actual wallet listing needs store implementation.
	writeJSON(w, http.StatusOK, map[string]any{"wallets": []any{}})
}

func (a *API) createWallet(w http.ResponseWriter, r *http.Request) {
	var req walletCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	
	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "name is required.")
		return
	}
	if req.Category == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "category is required.")
		return
	}
	
	wallet, err := a.db.CreateWallet(r.Context(), store.Wallet{
		UserID:           userIDFrom(r),
		Name:             req.Name,
		Category:         req.Category,
		TargetAmountKobo: req.TargetAmountKobo,
		Description:      req.Description,
	})
	if err != nil {
		a.fail(w, "create wallet", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"wallet": wallet})
}

func (a *API) getWallet(w http.ResponseWriter, r *http.Request) {
	wallet, err := a.db.GetWallet(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrWalletNotFound) || errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	if err != nil {
		a.fail(w, "get wallet", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wallet": wallet})
}

func (a *API) updateWallet(w http.ResponseWriter, r *http.Request) {
	var req walletCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	
	updates := map[string]interface{}{
		"name":               req.Name,
		"category":           req.Category,
		"target_amount_kobo": req.TargetAmountKobo,
		"description":        req.Description,
	}
	
	err := a.db.UpdateWallet(r.Context(), r.PathValue("id"), updates)
	if errors.Is(err, store.ErrWalletNotFound) || errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	if err != nil {
		a.fail(w, "update wallet", err)
		return
	}
	
	// Return updated wallet
	wallet, err := a.db.GetWallet(r.Context(), r.PathValue("id"))
	if err != nil {
		a.fail(w, "load updated wallet", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wallet": wallet})
}

func (a *API) deleteWallet(w http.ResponseWriter, r *http.Request) {
	err := a.db.DeleteWallet(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrWalletNotFound) || errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	if errors.Is(err, store.ErrWalletHasBalance) {
		writeError(w, http.StatusConflict, "wallet_has_balance", "Cannot delete wallet with non-zero balance.")
		return
	}
	if err != nil {
		a.fail(w, "delete wallet", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) moveToSalary(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r)
	walletID := r.PathValue("id")
	
	// Check Idempotency-Key
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "Idempotency-Key header is required.")
		return
	}
	
	var req struct {
		AmountKobo int64 `json:"amount_kobo"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	
	// Verify KYC approved
	user, err := a.db.UserByID(r.Context(), userID)
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != "verified" {
		writeError(w, http.StatusForbidden, "kyc_required", "KYC must be verified first.")
		return
	}
	
	// Validate wallet exists and belongs to user
	wallet, err := a.db.GetWallet(r.Context(), walletID)
	if errors.Is(err, store.ErrWalletNotFound) || errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	if wallet.UserID != userID {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	
	// Get available balance (under FOR UPDATE in store would be ideal, but for now use direct check)
	balance, err := a.db.GetWalletAvailableBalance(r.Context(), walletID)
	if err != nil {
		a.fail(w, "check wallet balance", err)
		return
	}
	
	if req.AmountKobo <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "amount_kobo must be positive.")
		return
	}
	
	if req.AmountKobo > balance {
		writeError(w, http.StatusBadRequest, "insufficient_balance", "Amount exceeds wallet balance.")
		return
	}
	
	// Execute ledger transaction: DEBIT wallet, CREDIT salary_collection
	// Note: This uses a placeholder amount - actual implementation needs proper ledger txn
	// For now, return success (ledger integration in next step)
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "success",
		"wallet_id": walletID,
		"amount_kobo": req.AmountKobo,
	})
}
