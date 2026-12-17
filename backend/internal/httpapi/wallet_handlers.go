package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// --- Wallets ---

type walletCreateRequest struct {
	Name             string `json:"name"`
	Category         string `json:"category"`
	TargetAmountKobo int64  `json:"target_amount_kobo"`
	Description      string `json:"description"`
}

type walletPatchRequest struct {
	Name             *string `json:"name"`
	Category         *string `json:"category"`
	TargetAmountKobo *int64  `json:"target_amount_kobo"`
	Description      *string `json:"description"`
}

type walletMovementRequest struct {
	AmountKobo int64 `json:"amount_kobo"`
}

func (a *API) listWallets(w http.ResponseWriter, r *http.Request) {
	wallets, err := a.db.ListWallets(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "list wallets", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wallets": wallets})
}

func (a *API) createWallet(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req walletCreateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	req.Name = strings.TrimSpace(req.Name)
	req.Category = strings.TrimSpace(req.Category)
	req.Description = strings.TrimSpace(req.Description)

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "name is required.")
		return
	}
	category, err := store.NormalizeWalletCategory(req.Category)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_category", "Choose a wallet category: Savings, Emergency, Rent, Bills, Education, Travel, Investment, or Other.")
		return
	}
	if req.TargetAmountKobo < 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "target_amount_kobo cannot be negative.")
		return
	}

	wallet, err := a.db.CreateWallet(r.Context(), store.Wallet{
		UserID:           userIDFrom(r),
		Name:             req.Name,
		Category:         category,
		TargetAmountKobo: req.TargetAmountKobo,
		Description:      req.Description,
	})
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "wallet_exists", "A wallet with this name already exists.")
		return
	}
	if err != nil {
		a.fail(w, "create wallet", err)
		return
	}
	a.audit(r, "wallet.create", "wallet", wallet.ID, map[string]any{"category": wallet.Category})
	writeJSON(w, http.StatusCreated, map[string]any{"wallet": wallet})
}

func (a *API) getWallet(w http.ResponseWriter, r *http.Request) {
	wallet, err := a.db.GetWalletForUser(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrWalletNotFound) {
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
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req walletPatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.TargetAmountKobo != nil && *req.TargetAmountKobo < 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "target_amount_kobo cannot be negative.")
		return
	}
	if req.Category != nil {
		category, err := store.NormalizeWalletCategory(*req.Category)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_category", "Choose a wallet category: Savings, Emergency, Rent, Bills, Education, Travel, Investment, or Other.")
			return
		}
		req.Category = &category
	}

	wallet, err := a.db.UpdateWallet(r.Context(), userIDFrom(r), r.PathValue("id"), store.WalletPatch{
		Name:             req.Name,
		Category:         req.Category,
		TargetAmountKobo: req.TargetAmountKobo,
		Description:      req.Description,
	})
	if errors.Is(err, store.ErrWalletNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	}
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "wallet_exists", "A wallet with this name already exists.")
		return
	}
	if err != nil {
		a.fail(w, "update wallet", err)
		return
	}
	a.audit(r, "wallet.update", "wallet", wallet.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"wallet": wallet})
}

func (a *API) deleteWallet(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	err := a.db.DeleteWallet(r.Context(), userIDFrom(r), r.PathValue("id"))
	switch {
	case errors.Is(err, store.ErrWalletNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	case errors.Is(err, store.ErrWalletHasBalance):
		writeError(w, http.StatusConflict, "wallet_has_balance",
			"The wallet still holds money or a movement is running. Empty it first.")
		return
	case err != nil:
		a.fail(w, "delete wallet", err)
		return
	}
	a.audit(r, "wallet.delete", "wallet", r.PathValue("id"), nil)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) moveToSalary(w http.ResponseWriter, r *http.Request) {
	a.handleWalletMovement(w, r, true)
}

func (a *API) fundWallet(w http.ResponseWriter, r *http.Request) {
	a.handleWalletMovement(w, r, false)
}

func (a *API) handleWalletMovement(w http.ResponseWriter, r *http.Request, toSalary bool) {
	userID := userIDFrom(r)
	walletID := r.PathValue("id")

	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "Idempotency-Key header is required.")
		return
	}

	var req walletMovementRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if req.AmountKobo <= 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "amount_kobo must be positive.")
		return
	}

	user, err := a.db.UserByID(r.Context(), userID)
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != store.KYCStatusVerified {
		writeError(w, http.StatusForbidden, "kyc_required", "KYC must be verified first.")
		return
	}

	var result store.MovementResult
	if toSalary {
		result, err = a.db.MoveToSalary(r.Context(), userID, walletID, key, req.AmountKobo)
	} else {
		result, err = a.db.FundWallet(r.Context(), userID, walletID, key, req.AmountKobo)
	}

	switch {
	case errors.Is(err, store.ErrWalletNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Wallet not found.")
		return
	case errors.Is(err, store.ErrInsufficientFunds):
		code := "insufficient_wallet_balance"
		message := "The wallet does not have enough money."
		if !toSalary {
			code = "insufficient_salary_balance"
			message = "Your salary balance is too low for this movement."
		}
		writeError(w, http.StatusUnprocessableEntity, code, message)
		return
	case errors.Is(err, store.ErrIdempotencyConflict):
		writeError(w, http.StatusConflict, "idempotency_conflict",
			"This Idempotency-Key was already used with a different amount.")
		return
	case errors.Is(err, store.ErrMovementBusy):
		writeError(w, http.StatusConflict, "movement_in_progress",
			"A movement with this Idempotency-Key is still running.")
		return
	case err != nil:
		a.fail(w, "wallet movement", err)
		return
	}
	action := "wallet.move_to_salary"
	if !toSalary {
		action = "wallet.allocate"
	}
	a.audit(r, action, "wallet", walletID, map[string]any{"amount_kobo": req.AmountKobo})

	writeJSON(w, http.StatusOK, map[string]any{"movement": result})
}

// --- Split rule lifecycle ---

type rulePatchRequest struct {
	Name             *string `json:"name"`
	AllocationMethod *string `json:"allocation_method"`
	ValueBps         *int64  `json:"value_bps"`
	AmountKobo       *int64  `json:"amount_kobo"`
	Priority         *int    `json:"priority"`
	AccountName      *string `json:"account_name"`
	AccountNumber    *string `json:"account_number"`
	BankCode         *string `json:"bank_code"`
	BankName         *string `json:"bank_name"`
	WalletID         *string `json:"wallet_id"`
}

type confirmRequest struct {
	Confirm bool `json:"confirm"`
}

func (a *API) getRule(w http.ResponseWriter, r *http.Request) {
	rule, err := a.db.GetRule(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	}
	if err != nil {
		a.fail(w, "get rule", err)
		return
	}
	history, err := a.db.ListRuleHistory(r.Context(), userIDFrom(r), rule.ID, 50)
	if err != nil {
		a.fail(w, "rule history", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule, "history": history})
}

func (a *API) updateRule(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req rulePatchRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	current, err := a.db.GetRule(r.Context(), userIDFrom(r), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	}
	if err != nil {
		a.fail(w, "load rule", err)
		return
	}

	patch := store.SplitRule{}
	if req.Name != nil {
		patch.Name = strings.TrimSpace(*req.Name)
	}
	method := current.AllocationMethod
	if req.AllocationMethod != nil {
		method = strings.ToLower(strings.TrimSpace(*req.AllocationMethod))
	}
	if req.AmountKobo != nil && *req.AmountKobo < 0 {
		writeError(w, http.StatusBadRequest, "invalid_rules", "amount_kobo cannot be negative.")
		return
	}
	if req.AmountKobo != nil && *req.AmountKobo > 0 && req.AllocationMethod == nil {
		method = "fixed"
	}
	if method != "percentage" && method != "fixed" {
		writeError(w, http.StatusBadRequest, "invalid_rules", `allocation_method must be "percentage" or "fixed".`)
		return
	}

	switch method {
	case "fixed":
		amount := current.AmountKobo
		if req.AmountKobo != nil {
			amount = *req.AmountKobo
		}
		if amount <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_rules", "amount_kobo must be positive for a fixed rule.")
			return
		}
		patch.AllocationMethod = "fixed"
		patch.AmountKobo = amount
		patch.ValueBps = 0
	case "percentage":
		bps := current.ValueBps
		if req.ValueBps != nil {
			bps = *req.ValueBps
		}
		if bps <= 0 || bps > 10000 {
			writeError(w, http.StatusBadRequest, "invalid_rules", "value_bps must be between 1 and 10000.")
			return
		}
		patch.AllocationMethod = "percentage"
		patch.ValueBps = bps
		patch.AmountKobo = 0
		if current.Active {
			total, err := a.db.ActiveRuleBpsTotal(r.Context(), userIDFrom(r), current.ID)
			if err != nil {
				a.fail(w, "check active rules", err)
				return
			}
			if total+bps > 10000 {
				writeError(w, http.StatusUnprocessableEntity, "PERCENT_TOTAL_EXCEEDED",
					"The active rules would pass 100%. Pause another rule first.")
				return
			}
		}
	}
	if req.Priority != nil {
		if *req.Priority < 1 || *req.Priority > 10 {
			writeError(w, http.StatusBadRequest, "invalid_rules", "priority must be between 1 and 10.")
			return
		}
		patch.Priority = *req.Priority
	}
	if req.AccountName != nil {
		patch.AccountName = strings.TrimSpace(*req.AccountName)
	}
	if req.AccountNumber != nil {
		patch.AccountNumber = strings.TrimSpace(*req.AccountNumber)
	}
	if req.BankCode != nil {
		patch.BankCode = strings.TrimSpace(*req.BankCode)
	}
	if req.BankName != nil {
		patch.BankName = strings.TrimSpace(*req.BankName)
	}
	if req.WalletID != nil {
		patch.WalletID = strings.TrimSpace(*req.WalletID)
		if patch.WalletID != "" {
			owned, err := a.db.WalletOwnedByUser(r.Context(), userIDFrom(r), patch.WalletID)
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

	// A change of destination must not create a second rule for the same
	// wallet or payout account (FR-14, FR-17).
	destinationChanged := (req.WalletID != nil && patch.WalletID != "") ||
		(req.AccountNumber != nil && patch.AccountNumber != "") ||
		(req.BankCode != nil && patch.BankCode != "")
	if destinationChanged {
		candidate := current
		if req.WalletID != nil && patch.WalletID != "" {
			candidate.WalletID = patch.WalletID
		}
		if req.AccountNumber != nil && patch.AccountNumber != "" {
			candidate.AccountNumber = patch.AccountNumber
		}
		if req.BankCode != nil && patch.BankCode != "" {
			candidate.BankCode = patch.BankCode
		}
		duplicate, err := a.db.RuleDestinationExistsExcept(r.Context(), userIDFrom(r), candidate, current.ID)
		if err != nil {
			a.fail(w, "check rule destination", err)
			return
		}
		if duplicate {
			writeError(w, http.StatusConflict, "RULE_EXISTS_FOR_DESTINATION",
				"A rule for this destination already exists. Edit or delete it first.")
			return
		}
	}

	rule, err := a.db.UpdateRule(r.Context(), userIDFrom(r), r.PathValue("id"), patch)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	}
	if err != nil {
		a.fail(w, "update rule", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (a *API) activateRule(w http.ResponseWriter, r *http.Request) {
	var req confirmRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if !req.Confirm {
		writeError(w, http.StatusBadRequest, "confirmation_required",
			`Send {"confirm": true} to activate this rule.`)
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

	rule, err := a.db.ActivateRule(r.Context(), userIDFrom(r), r.PathValue("id"))
	a.writeRuleStatusResult(w, r, "rule.activate", rule, err)
}

func (a *API) pauseRule(w http.ResponseWriter, r *http.Request) {
	rule, err := a.db.PauseRule(r.Context(), userIDFrom(r), r.PathValue("id"))
	a.writeRuleStatusResult(w, r, "rule.pause", rule, err)
}

func (a *API) resumeRule(w http.ResponseWriter, r *http.Request) {
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus != store.KYCStatusVerified {
		writeError(w, http.StatusForbidden, "kyc_required", "KYC must be verified first.")
		return
	}

	rule, err := a.db.ResumeRule(r.Context(), userIDFrom(r), r.PathValue("id"))
	a.writeRuleStatusResult(w, r, "rule.resume", rule, err)
}

func (a *API) writeRuleStatusResult(w http.ResponseWriter, r *http.Request, action string, rule store.SplitRule, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Rule not found.")
		return
	case errors.Is(err, store.ErrPercentTotalExceeded):
		writeError(w, http.StatusUnprocessableEntity, "PERCENT_TOTAL_EXCEEDED",
			"The active rules would pass 100%. Pause another rule first.")
		return
	case err != nil:
		a.fail(w, action, err)
		return
	}

	a.audit(r, action, "split_rule", rule.ID, map[string]any{"status": rule.Status})
	writeJSON(w, http.StatusOK, map[string]any{"rule": rule})
}

func (a *API) audit(r *http.Request, action, subjectType, subjectID string, detail map[string]any) {
	if err := a.db.Audit(r.Context(), userIDFrom(r), action, subjectType, subjectID, detail); err != nil {
		a.log.Warn("audit log", "action", action, "error", err)
	}
}
