package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/monnify"
	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/core/splitter"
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
	user, ok := a.requireKYCProfile(w, r)
	if !ok {
		return
	}
	if user.KYCStatus == store.KYCStatusApproved {
		writeError(w, http.StatusConflict, "already_verified", "Identity verification is already approved.")
		return
	}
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

	if err := a.verifyIdentity(r.Context(), req.IDType, req.IDNumber); err != nil {
		a.log.Warn("kyc provider failed", "error", err)
		writeError(w, http.StatusBadGateway, "kyc_failed", "The identity check failed. Check the number and try again.")
		return
	}

	last4 := req.IDNumber
	if len(last4) > 4 {
		last4 = last4[len(last4)-4:]
	}

	widgetRef, err := makeWidgetRef()
	if err != nil {
		a.fail(w, "widget ref", err)
		return
	}
	// Do not store the full BVN or NIN. provider_ref stays empty and only
	// the last four digits are kept; the session is then used for liveness.
	session, err := a.db.RecordIDCheckForUser(r.Context(), userIDFrom(r), widgetRef,
		req.IDType, last4, "")
	if err != nil {
		a.fail(w, "save kyc", err)
		return
	}

	a.publish(r.Context(), userIDFrom(r), "user", "kyc.updated", map[string]any{
		"kyc_status":      store.KYCStatusInProgress,
		"id_check_status": session.IDCheckStatus,
		"liveness_status": session.LivenessStatus,
		"next_step":       "complete_liveness",
	})
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":          "pending_liveness",
		"widget_ref":      session.WidgetRef,
		"id_check_status": session.IDCheckStatus,
		"liveness_status": session.LivenessStatus,
		"next_step":       "complete_liveness",
	})
}

func (a *API) verifyIdentity(ctx context.Context, idType, number string) error {
	if a.cfg.KYCProvider == "fake" {
		return nil
	}

	var err error
	if idType == "bvn" {
		_, err = a.kyc.VerifyBVN(ctx, number)
	} else {
		_, err = a.kyc.VerifyNIN(ctx, number)
	}
	return err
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

type virtualAccountRequest struct {
	IDType   string `json:"id_type"`
	IDNumber string `json:"id_number"`
	BVN      string `json:"bvn"`
	NIN      string `json:"nin"`
}

func (a *API) createVirtualAccount(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r)

	user, err := a.db.UserByID(r.Context(), userID)
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != store.KYCStatusVerified {
		writeError(w, http.StatusForbidden, "kyc_required", "Complete identity and liveness verification first.")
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

	var req virtualAccountRequest
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	idType := strings.ToLower(strings.TrimSpace(req.IDType))
	idNumber := strings.TrimSpace(req.IDNumber)
	switch {
	case idNumber == "" && strings.TrimSpace(req.BVN) != "":
		idType, idNumber = "bvn", strings.TrimSpace(req.BVN)
	case idNumber == "" && strings.TrimSpace(req.NIN) != "":
		idType, idNumber = "nin", strings.TrimSpace(req.NIN)
	}
	if a.cfg.DVAProvider == "monnify" {
		if idNumber == "" {
			writeError(w, http.StatusBadRequest, "id_required", "Enter your BVN or NIN to create your salary account.")
			return
		}
		if idType == "" {
			idType = "bvn"
		}
		if idType != "bvn" && idType != "nin" {
			writeError(w, http.StatusBadRequest, "bad_id_type", `id_type must be "bvn" or "nin".`)
			return
		}
		if err := validateIDNumber(idNumber); err != nil {
			writeError(w, http.StatusBadRequest, "bad_id_number", err.Error())
			return
		}
	}

	va, err := a.ensureVirtualAccount(r.Context(), user, idType, idNumber)
	if err != nil {
		a.log.Warn("create virtual account", "error", err)
		writeSalaryAccountProvisionError(w, err)
		return
	}
	a.publish(r.Context(), user.ID, "user", "account.updated", map[string]any{
		"account_number": va.AccountNumber, "bank_name": va.BankName, "status": va.Status,
	})
	a.publish(r.Context(), user.ID, "admin", "admin.updated", map[string]any{
		"reason": "salary_account_created", "user_id": user.ID,
	})

	writeJSON(w, http.StatusCreated, map[string]any{"virtual_account": va})
}

// ensureVirtualAccount returns the user's active salary account,
// provisioning one with the configured DVA provider when needed.
func (a *API) ensureVirtualAccount(ctx context.Context, user store.User, idType, idNumber string) (store.VirtualAccount, error) {
	if va, err := a.db.VirtualAccountByUser(ctx, user.ID); err == nil {
		return va, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.VirtualAccount{}, err
	}
	if err := a.cfg.ValidateForMoney(); err != nil {
		return store.VirtualAccount{}, err
	}
	if a.cfg.DVAProvider == "monnify" {
		return a.ensureMonnifyAccount(ctx, user, idType, idNumber)
	}
	return a.ensurePaystackAccount(ctx, user)
}

// ensurePaystackAccount provisions a Paystack dedicated virtual account.
func (a *API) ensurePaystackAccount(ctx context.Context, user store.User) (store.VirtualAccount, error) {
	if a.paystack == nil {
		return store.VirtualAccount{}, errors.New("paystack is not configured")
	}

	firstName, lastName := splitName(user.FullName)
	customerCode, err := a.paystack.CreateCustomer(ctx, paystack.CreateVirtualAccountInput{
		CustomerRef: user.ID,
		FirstName:   firstName,
		LastName:    lastName,
		Email:       user.Email,
		Phone:       user.Phone,
	})
	if err != nil {
		return store.VirtualAccount{}, err
	}

	created, err := a.paystack.CreateDedicatedAccount(ctx, customerCode, a.cfg.PaystackPreferredBank())
	if err != nil {
		return store.VirtualAccount{}, fmt.Errorf("create dedicated account: %w", err)
	}
	if strings.TrimSpace(created.AccountNumber) == "" {
		return store.VirtualAccount{}, errors.New("paystack returned an empty dedicated account number")
	}
	accountName := strings.TrimSpace(created.AccountName)
	if accountName == "" {
		accountName = user.FullName
	}
	bankName := strings.TrimSpace(created.BankName)
	if bankName == "" {
		bankName = "Paystack"
	}

	va, err := a.db.SaveVirtualAccount(ctx, store.VirtualAccount{
		UserID:        user.ID,
		Provider:      "paystack",
		ProviderRef:   customerCode,
		AccountNumber: created.AccountNumber,
		AccountName:   accountName,
		BankName:      bankName,
		Status:        "active",
	})
	if errors.Is(err, store.ErrDuplicate) {
		return a.db.VirtualAccountByUser(ctx, user.ID)
	}
	return va, err
}

// ensureMonnifyAccount provisions a Monnify reserved account (DVA). The
// reference is derived from the user ID so retries return the same account.
// The reference is stored as provider_ref because Monnify webhooks echo it as
// eventData.product.reference.
func (a *API) ensureMonnifyAccount(ctx context.Context, user store.User, idType, idNumber string) (store.VirtualAccount, error) {
	if a.monnify == nil || !a.monnify.Configured() {
		return store.VirtualAccount{}, errors.New("monnify is not configured")
	}
	idNumber = strings.TrimSpace(idNumber)
	if idNumber == "" {
		return store.VirtualAccount{}, errors.New("monnify needs a BVN or NIN")
	}

	accountRef := "ps-" + user.ID
	input := monnify.CreateReservedAccountInput{
		AccountReference: accountRef,
		AccountName:      user.FullName,
		CustomerEmail:    user.Email,
		CustomerName:     user.FullName,
	}
	if strings.EqualFold(strings.TrimSpace(idType), "nin") {
		input.NIN = idNumber
	} else {
		input.BVN = idNumber
	}
	created, err := a.monnify.CreateReservedAccount(ctx, input)
	if err != nil && monnify.IsCode(err, "R42") {
		// Monnify limits one reserved account per customer email. Retry with
		// a unique email derived from the user ID so creation always succeeds.
		input.CustomerEmail = user.ID + "@paysplit.app"
		created, err = a.monnify.CreateReservedAccount(ctx, input)
	}
	if err != nil {
		// Last resort: recover an account previously created under this reference.
		if got, gerr := a.monnify.GetReservedAccount(ctx, accountRef); gerr == nil && strings.TrimSpace(got.AccountNumber) != "" {
			created = got
		} else {
			return store.VirtualAccount{}, fmt.Errorf("create reserved account: %w", err)
		}
	}
	if strings.TrimSpace(created.AccountNumber) == "" {
		return store.VirtualAccount{}, errors.New("monnify returned an empty reserved account number")
	}
	accountName := strings.TrimSpace(created.AccountName)
	if accountName == "" {
		accountName = user.FullName
	}
	bankName := strings.TrimSpace(created.BankName)
	if bankName == "" {
		bankName = "Monnify"
	}
	if created.AccountReference != "" {
		accountRef = created.AccountReference
	}

	va, err := a.db.SaveVirtualAccount(ctx, store.VirtualAccount{
		UserID:        user.ID,
		Provider:      "monnify",
		ProviderRef:   accountRef,
		AccountNumber: created.AccountNumber,
		AccountName:   accountName,
		BankName:      bankName,
		Status:        "active",
	})
	if errors.Is(err, store.ErrDuplicate) {
		return a.db.VirtualAccountByUser(ctx, user.ID)
	}
	return va, err
}

func writeSalaryAccountProvisionError(w http.ResponseWriter, err error) {
	if paystack.IsCode(err, "feature_unavailable") {
		writeError(w, http.StatusServiceUnavailable, "salary_account_unavailable",
			"Paystack has not enabled dedicated salary accounts for this business yet. Set up Monnify (DVA_PROVIDER=monnify) or enable Dedicated Virtual Accounts with Paystack, then try again.")
		return
	}
	if monnify.IsCode(err, "99") {
		writeError(w, http.StatusBadGateway, "provider_error", "Monnify did not create the salary account. Check the contract and KYC details, then try again.")
		return
	}
	writeError(w, http.StatusBadGateway, "provider_error", "The salary account provider did not create the account. Try again.")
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
	Name             string `json:"name"`
	Destination      string `json:"destination"`
	AllocationMethod string `json:"allocation_method"`
	ValueBps         int64  `json:"value_bps"`
	AmountKobo       int64  `json:"amount_kobo"`
	Priority         int    `json:"priority"`
	AccountName      string `json:"account_name"`
	AccountNumber    string `json:"account_number"`
	BankCode         string `json:"bank_code"`
	BankName         string `json:"bank_name"`
	WalletID         string `json:"wallet_id"`
	Status           string `json:"status"`
	Active           *bool  `json:"active"`
}

type rulesRequest struct {
	Rules []ruleInput `json:"rules"`
}

func (a *API) listRules(w http.ResponseWriter, r *http.Request) {
	status, err := store.NormalizeRuleStatus(r.URL.Query().Get("status"))
	if errors.Is(err, store.ErrInvalidRuleStatus) {
		writeError(w, http.StatusBadRequest, "bad_status", "status must be all, active, paused or draft.")
		return
	}

	rules, err := a.db.ListRulesFiltered(r.Context(), userIDFrom(r), status)
	if err != nil {
		a.fail(w, "list rules", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (a *API) replaceRules(w http.ResponseWriter, r *http.Request) {
	current, ok := a.requireEmailVerified(w, r)
	if !ok {
		return
	}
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
	for _, rule := range rules {
		if rule.Active && current.KYCStatus != store.KYCStatusVerified {
			writeError(w, http.StatusForbidden, "kyc_required", "Verify your BVN or NIN before activating rules.")
			return
		}
		if rule.WalletID != "" {
			owned, err := a.db.WalletOwnedByUser(r.Context(), userIDFrom(r), rule.WalletID)
			if err != nil {
				a.fail(w, "check wallet", err)
				return
			}
			if !owned {
				writeError(w, http.StatusBadRequest, "invalid_rules", "That wallet does not exist.")
				return
			}
		}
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
	current, ok := a.requireEmailVerified(w, r)
	if !ok {
		return
	}
	var input ruleInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	built, err := buildRules([]ruleInput{input})
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
		return
	}
	if built[0].Active && current.KYCStatus != store.KYCStatusVerified {
		writeError(w, http.StatusForbidden, "kyc_required", "Verify your BVN or NIN before activating rules.")
		return
	}

	existing, err := a.db.ListRules(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "list rules", err)
		return
	}

	var activeBps []int64
	for _, rule := range existing {
		if rule.Active && rule.AllocationMethod == "percentage" {
			activeBps = append(activeBps, rule.ValueBps)
		}
	}
	if built[0].Active && built[0].AllocationMethod == "percentage" {
		activeBps = append(activeBps, built[0].ValueBps)
	}
	if err := splitter.ValidateRules(activeBps); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_rules", err.Error())
		return
	}

	if built[0].WalletID != "" {
		owned, err := a.db.WalletOwnedByUser(r.Context(), userIDFrom(r), built[0].WalletID)
		if err != nil {
			a.fail(w, "check wallet", err)
			return
		}
		if !owned {
			writeError(w, http.StatusBadRequest, "invalid_rules", "That wallet does not exist.")
			return
		}
	}
	duplicate, err := a.db.RuleDestinationExists(r.Context(), userIDFrom(r), built[0])
	if err != nil {
		a.fail(w, "check rule destination", err)
		return
	}
	if duplicate {
		writeError(w, http.StatusConflict, "RULE_EXISTS_FOR_DESTINATION",
			"A rule for this destination already exists. Edit or delete it first.")
		return
	}

	saved, err := a.db.CreateRule(r.Context(), userIDFrom(r), built[0])
	if err != nil {
		a.fail(w, "create rule", err)
		return
	}
	a.audit(r, "rule.create", "split_rule", saved.ID, map[string]any{"status": saved.Status})
	writeJSON(w, http.StatusCreated, map[string]any{"rule": saved})
}

func (a *API) deleteRule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := a.db.SoftDeleteRule(r.Context(), userIDFrom(r), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	}
	if err != nil {
		a.fail(w, "delete rule", err)
		return
	}
	a.audit(r, "rule.delete", "split_rule", id, nil)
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
		if pi <= 0 || pi > 10 {
			pi = i + 1
		}
		if pj <= 0 || pj > 10 {
			pj = j + 1
		}
		return pi < pj
	})

	out := make([]store.SplitRule, 0, len(sorted))
	var activeBps []int64
	destinations := map[string]bool{}

	for i, in := range sorted {
		in.Name = strings.TrimSpace(in.Name)
		in.Destination = strings.ToLower(strings.TrimSpace(in.Destination))
		in.AccountNumber = strings.TrimSpace(in.AccountNumber)
		in.BankCode = strings.TrimSpace(in.BankCode)
		in.WalletID = strings.TrimSpace(in.WalletID)

		if in.Name == "" {
			return nil, errors.New("Every rule needs a name.")
		}
		switch in.Destination {
		case "save", "transfer", "bills":
		default:
			return nil, errors.New(`destination must be "save", "transfer" or "bills".`)
		}

		method := strings.ToLower(strings.TrimSpace(in.AllocationMethod))
		if method == "" {
			if in.AmountKobo > 0 {
				method = "fixed"
			} else {
				method = "percentage"
			}
		}
		switch method {
		case "percentage":
			if in.ValueBps <= 0 || in.ValueBps > splitter.BasisPoints {
				return nil, errors.New("value_bps must be between 1 and 10000 for a percentage rule.")
			}
			in.AmountKobo = 0
		case "fixed":
			if in.AmountKobo <= 0 {
				return nil, errors.New("amount_kobo must be positive for a fixed rule.")
			}
			in.ValueBps = 0
		default:
			return nil, errors.New(`allocation_method must be "percentage" or "fixed".`)
		}

		if in.Destination != "save" && (in.AccountNumber == "" || in.BankCode == "") {
			return nil, errors.New("A transfer or bills rule needs account_number and bank_code.")
		}

		key := ""
		switch {
		case in.WalletID != "":
			key = "wallet:" + strings.ToLower(in.WalletID)
		case in.Destination == "save":
			key = "save:default"
		default:
			key = "payout:" + strings.ToLower(in.AccountNumber) + ":" + strings.ToLower(in.BankCode)
		}
		if destinations[key] {
			return nil, errors.New("A rule for this destination already exists. Edit or delete it first.")
		}
		destinations[key] = true

		active := in.Active == nil || *in.Active
		status := store.RuleStatusFromActive(active)
		if strings.TrimSpace(in.Status) != "" {
			normalized, err := store.NormalizeRuleStatus(in.Status)
			if err != nil || normalized == "" {
				return nil, errors.New(`status must be "draft", "active" or "paused".`)
			}
			status = normalized
		}
		active = status == store.RuleStatusActive
		if active && method == "percentage" {
			activeBps = append(activeBps, in.ValueBps)
		}

		priority := in.Priority
		if priority < 1 || priority > 10 {
			priority = i + 1
		}
		out = append(out, store.SplitRule{
			Name:             in.Name,
			Destination:      in.Destination,
			AllocationMethod: method,
			ValueBps:         in.ValueBps,
			AmountKobo:       in.AmountKobo,
			Priority:         priority,
			AccountName:      strings.TrimSpace(in.AccountName),
			AccountNumber:    in.AccountNumber,
			BankCode:         in.BankCode,
			BankName:         strings.TrimSpace(in.BankName),
			WalletID:         in.WalletID,
			Status:           status,
			Active:           active,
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
