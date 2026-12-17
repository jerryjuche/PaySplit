package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// requireAdmin wraps requireAuth + DB + role check.
func (a *API) requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.db == nil {
			writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
			return
		}
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if raw == "" {
			writeError(w, http.StatusUnauthorized, "missing_token", "Send an Authorization: Bearer token.")
			return
		}
		var claims jwt.RegisteredClaims
		token, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
			if t.Method != jwt.SigningMethodHS256 {
				return nil, errors.New("unexpected signing method")
			}
			return []byte(a.cfg.JWTSecret), nil
		}, jwt.WithIssuer(issuer))
		if err != nil || !token.Valid || claims.Subject == "" {
			writeError(w, http.StatusUnauthorized, "invalid_token", "The access token is not valid.")
			return
		}
		ok, err := a.db.IsAdmin(r.Context(), claims.Subject)
		if err != nil || !ok {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "Admin access is required.")
			return
		}
		user, err := a.db.UserByID(r.Context(), claims.Subject)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid_token", "The access token is not valid.")
			return
		}
		if user.MustChangePassword {
			path := r.URL.Path
			allowed := strings.HasSuffix(path, "/admin/password") || strings.HasSuffix(path, "/admin/profile")
			if !allowed {
				writeError(w, http.StatusForbidden, "MUST_CHANGE_PASSWORD", "Change the seeded password first.")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(withUserID(r.Context(), claims.Subject)))
	})
}

// adminAuthed wraps handlers for /admin/*.
func (a *API) adminAuthed(h http.HandlerFunc) http.Handler {
	return a.requireAdmin(http.HandlerFunc(h))
}

// --- Admin auth ---

type adminLoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) adminLogin(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req adminLoginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	user, err := a.db.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(req.Email)))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is wrong.")
		return
	}
	if err != nil {
		a.fail(w, "find admin", err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is wrong.")
		return
	}
	if user.Role != "admin" {
		writeError(w, http.StatusForbidden, "not_admin", "This account is not an administrator. Sign in on the Customer tab or use an admin account.")
		return
	}
	tokens, err := a.issueTokens(r, user.ID)
	if err != nil {
		a.fail(w, "issue tokens", err)
		return
	}
	a.audit(r, "admin.login", "user", user.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{"user": user, "tokens": tokens})
}

func (a *API) adminForgotPassword(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	user, err := a.db.UserByEmail(r.Context(), strings.ToLower(strings.TrimSpace(req.Email)))
	if err == nil && user.Role == "admin" {
		token, tokenErr := a.db.CreatePasswordResetToken(r.Context(), user.ID)
		switch {
		case errors.Is(tokenErr, store.ErrResetThrottled):
		case tokenErr != nil:
			a.log.Error("create admin password reset token", "user", user.ID, "error", tokenErr)
		default:
			if emailErr := a.enqueuePasswordResetEmail(r.Context(), user, token, true); emailErr != nil {
				a.log.Error("queue admin password reset email", "user", user.ID, "error", emailErr)
			}
		}
	}
	// Always 200 to avoid account enumeration.
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) adminResetPassword(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req struct {
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The password must have at least 8 characters.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
	if err != nil {
		a.fail(w, "hash password", err)
		return
	}
	userID, err := a.db.ResetPassword(r.Context(), req.Token, string(hash))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "invalid_token", "The reset token is not valid or has expired.")
		return
	}
	if err != nil {
		a.fail(w, "reset password", err)
		return
	}
	a.audit(r, "admin.password.reset", "user", userID, nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

func (a *API) adminProfile(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPatch {
		a.adminUpdateProfile(w, r)
		return
	}
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load profile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *API) adminUpdateProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FullName  string  `json:"full_name"`
		FirstName *string `json:"first_name"`
		LastName  *string `json:"last_name"`
		Phone     string  `json:"phone"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	fullName := strings.TrimSpace(req.FullName)
	if req.FirstName != nil || req.LastName != nil {
		first, last := "", ""
		if req.FirstName != nil {
			first = strings.TrimSpace(*req.FirstName)
		}
		if req.LastName != nil {
			last = strings.TrimSpace(*req.LastName)
		}
		if first == "" || last == "" {
			writeError(w, http.StatusBadRequest, "bad_name", "Enter both first name and last name.")
			return
		}
		fullName = first + " " + last
	}
	if err := a.db.UpdateUserProfile(r.Context(), userIDFrom(r), fullName, strings.TrimSpace(req.Phone)); err != nil {
		a.fail(w, "update profile", err)
		return
	}
	a.audit(r, "admin.profile.update", "user", userIDFrom(r), nil)
	user, _ := a.db.UserByID(r.Context(), userIDFrom(r))
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *API) adminChangePassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The password must have at least 8 characters.")
		return
	}
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Current password is wrong.")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
	if err != nil {
		a.fail(w, "hash password", err)
		return
	}
	if err := a.db.SetPassword(r.Context(), userIDFrom(r), string(hash)); err != nil {
		a.fail(w, "set password", err)
		return
	}
	a.audit(r, "admin.password.change", "user", userIDFrom(r), nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_changed"})
}

// --- Admin inspection ---

func (a *API) adminOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := a.db.AdminOverview(r.Context())
	if err != nil {
		a.fail(w, "admin overview", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"overview": ov})
}

func (a *API) adminUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	list, err := a.db.ListUsers(r.Context(), strings.TrimSpace(q.Get("q")), strings.TrimSpace(q.Get("kyc_status")), limit, offset)
	if err != nil {
		a.fail(w, "admin users", err)
		return
	}
	total, err := a.db.CountUsers(r.Context(), strings.TrimSpace(q.Get("q")), strings.TrimSpace(q.Get("kyc_status")))
	if err != nil {
		a.fail(w, "count users", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": list, "total": total})
}

// adminDeleteUser soft-deletes a customer account and its mutable records,
// while retaining financial history for audit and reconciliation.
func (a *API) adminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "User id is required.")
		return
	}
	if id == userIDFrom(r) {
		writeError(w, http.StatusForbidden, "cannot_delete_self", "You cannot delete your own account.")
		return
	}
	user, err := a.db.UserByID(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.Role == "admin" {
		writeError(w, http.StatusForbidden, "cannot_delete_admin", "Administrator accounts cannot be deleted.")
		return
	}
	if err := a.db.DeleteUser(r.Context(), id); errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin delete user", err)
		return
	}
	a.audit(r, "admin.user.delete", "user", id, map[string]any{"email": user.Email})
	a.publish(r.Context(), id, "admin", "admin.updated", map[string]any{
		"reason": "user_deleted", "user_id": id,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) adminUserDetail(w http.ResponseWriter, r *http.Request) {
	detail, err := a.db.AdminUserDetail(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin user detail", err)
		return
	}
	// Fill beneficiary rule state (next split, active flag), then mask numbers.
	a.attachBeneficiaryRuleState(r.Context(), detail.User.ID, detail.Beneficiaries)
	detail.Beneficiaries = maskBeneficiaries(detail.Beneficiaries)
	for i := range detail.SplitRules {
		if detail.SplitRules[i].AccountNumber != "" {
			detail.SplitRules[i].AccountNumber = maskAccount(detail.SplitRules[i].AccountNumber)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": detail})
}

// adminDeleteBeneficiary soft-deletes a customer's saved beneficiary and pauses
// any active split rules linked to its account.
func (a *API) adminDeleteBeneficiary(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	beneficiaryID := r.PathValue("beneficiaryId")
	err := a.db.DeleteBeneficiary(r.Context(), userID, beneficiaryID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Beneficiary not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin delete beneficiary", err)
		return
	}
	a.audit(r, "admin.beneficiary.delete", "beneficiary", beneficiaryID, map[string]any{"user_id": userID})
	a.publish(r.Context(), userID, "admin", "admin.updated", map[string]any{
		"reason": "beneficiary_deleted", "user_id": userID, "beneficiary_id": beneficiaryID,
	})
	w.WriteHeader(http.StatusNoContent)
}

// payinEligibility explains why a customer can or cannot receive a test pay-in.
func payinEligibility(user store.User, va *store.VirtualAccount) (bool, string) {
	if !user.EmailVerified {
		return false, "email_not_verified"
	}
	if user.KYCStatus != store.KYCStatusVerified {
		return false, "kyc_not_verified"
	}
	if va == nil || va.Status != "active" {
		return false, "va_not_active"
	}
	return true, ""
}

// adminApproveKYC is a development-only fallback when the Dojah widget cannot
// be completed. It is never enabled in production.
func (a *API) adminApproveKYC(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.SandboxToolsEnabled {
		writeError(w, http.StatusForbidden, "sandbox_disabled", "Sandbox KYC approval is disabled.")
		return
	}
	userID := strings.TrimSpace(r.PathValue("id"))
	user, err := a.db.UserByID(r.Context(), userID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin approve kyc", err)
		return
	}
	if user.KYCStatus == store.KYCStatusApproved {
		writeJSON(w, http.StatusOK, map[string]any{"status": "already_approved", "user": user})
		return
	}

	widgetRef, idType, last4 := "", "bvn", "0000"
	if session, err := a.db.LatestKYCSessionByUser(r.Context(), user.ID); err == nil {
		widgetRef = session.WidgetRef
		if session.IDType != "" {
			idType = session.IDType
		}
		if session.IDLast4 != "" {
			last4 = session.IDLast4
		}
	} else if !errors.Is(err, store.ErrNotFound) {
		a.fail(w, "load kyc session", err)
		return
	}
	if widgetRef == "" {
		widgetRef, err = makeWidgetRef()
		if err != nil {
			a.fail(w, "widget ref", err)
			return
		}
		if _, err := a.db.CreateKYCSession(r.Context(), widgetRef, user.ID, idType); err != nil {
			a.fail(w, "create kyc session", err)
			return
		}
	}
	if _, err := a.db.SetKYCSessionProvider(r.Context(), widgetRef, "sandbox", ""); err != nil {
		a.fail(w, "mark sandbox session", err)
		return
	}

	_, verified, err := a.db.RecordDojahOutcome(r.Context(), widgetRef,
		"passed", "passed", last4, "sandbox", "completed")
	if err != nil {
		a.fail(w, "approve kyc", err)
		return
	}
	a.provisionSalaryAccount(r.Context(), user)

	updated, err := a.db.UserByID(r.Context(), user.ID)
	if err != nil {
		a.fail(w, "reload user", err)
		return
	}
	a.audit(r, "admin.kyc.approve", "user", user.ID, map[string]any{"kyc_status": updated.KYCStatus})
	a.publish(r.Context(), user.ID, "user", "kyc.updated", map[string]any{
		"kyc_status": updated.KYCStatus, "id_check_status": "passed", "liveness_status": "passed", "next_step": "none",
	})
	a.publish(r.Context(), user.ID, "admin", "admin.updated", map[string]any{
		"reason": "kyc_approved", "user_id": user.ID, "kyc_status": updated.KYCStatus,
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "approved",
		"verified": verified,
		"user":     updated,
	})
}

func (a *API) adminTransactions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.TransactionFilter{Limit: 50}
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
	if raw := q.Get("type"); raw != "" {
		f.Type = raw
	}
	if raw := q.Get("status"); raw != "" {
		f.Status = raw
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
	if raw := q.Get("q"); raw != "" {
		f.Query = strings.TrimSpace(raw)
	}
	userID := strings.TrimSpace(q.Get("user_id"))
	list, err := a.db.ListAdminTransactions(r.Context(), userID, f)
	if err != nil {
		a.fail(w, "admin transactions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": list})
}

func (a *API) adminTransactionDetail(w http.ResponseWriter, r *http.Request) {
	txn, err := a.db.GetTransactionAdmin(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Transaction not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin transaction detail", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transaction": txn})
}

func (a *API) adminPayInsCreate(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		writeError(w, http.StatusBadRequest, "missing_idempotency_key", "Idempotency-Key header is required.")
		return
	}
	var req struct {
		UserID     string `json:"user_id"`
		AmountKobo int64  `json:"amount_kobo"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.UserID = strings.TrimSpace(req.UserID)
	if req.UserID == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "user_id is required.")
		return
	}
	if req.AmountKobo <= 0 {
		writeError(w, http.StatusBadRequest, "bad_amount", "amount_kobo must be positive.")
		return
	}
	user, err := a.db.UserByID(r.Context(), req.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	va, err := a.db.VirtualAccountByUser(r.Context(), req.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.fail(w, "load salary account", err)
		return
	}
	var account *store.VirtualAccount
	if err == nil {
		account = &va
	}
	if ok, reason := payinEligibility(user, account); !ok {
		switch reason {
		case "email_not_verified":
			writeError(w, http.StatusUnprocessableEntity, reason, "The user must verify their email before a pay-in.")
		case "kyc_not_verified":
			writeError(w, http.StatusUnprocessableEntity, reason, "The user must be KYC verified.")
		default:
			writeError(w, http.StatusUnprocessableEntity, reason, "The user must have an active salary account.")
		}
		return
	}

	// Check the provider before writing an intent so a missing key does not
	// leave an orphan pending pay-in behind.
	if a.paystack == nil || a.cfg.Paystack.SecretKey == "" {
		writeError(w, http.StatusServiceUnavailable, "provider_unconfigured", "Paystack is not configured.")
		return
	}

	adminID := userIDFrom(r)
	requestHash := sha256.Sum256([]byte(req.UserID + ":" + strconv.FormatInt(req.AmountKobo, 10)))
	prior, replayed, err := a.db.ClaimPayinRequest(r.Context(), adminID, key, hex.EncodeToString(requestHash[:]))
	if errors.Is(err, store.ErrIdempotencyConflict) {
		writeError(w, http.StatusConflict, "idempotency_conflict", "This Idempotency-Key was already used with a different customer or amount.")
		return
	}
	if errors.Is(err, store.ErrMovementBusy) {
		writeError(w, http.StatusConflict, "request_in_progress", "A pay-in with this Idempotency-Key is still being created.")
		return
	}
	if err != nil {
		a.fail(w, "claim payin key", err)
		return
	}
	if replayed {
		writeJSON(w, http.StatusOK, prior)
		return
	}

	intent, err := a.db.CreatePayinIntent(r.Context(), req.UserID, adminID, req.AmountKobo)
	if err != nil {
		_ = a.db.ReleasePayinRequest(r.Context(), adminID, key)
		a.fail(w, "create payin intent", err)
		return
	}

	providerRef := intent.Reference
	checkoutURL := ""
	if a.paystack.LiveMoneyAllowed() {
		res, err := a.paystack.InitializeCheckout(r.Context(), paystack.InitializeCheckoutInput{
			AmountKobo:  req.AmountKobo,
			Email:       user.Email,
			CallbackURL: a.cfg.AppBaseURL + "/paystack/callback",
			Reference:   intent.Reference,
		})
		if err != nil {
			a.log.Warn("initialize checkout", "error", err)
			_ = a.db.MarkPayinIntentFailed(r.Context(), intent.ID)
			_ = a.db.ReleasePayinRequest(r.Context(), adminID, key)
			writeError(w, http.StatusBadGateway, "provider_error", "Paystack did not initialize the checkout.")
			return
		}
		providerRef = res.Reference
		checkoutURL = res.AuthorizationURL
	} else {
		// A live key is used for lookups only until live money is enabled.
		// Keep the local pay-in so the sandbox simulate action can credit it.
		a.log.Info("live Paystack checkout skipped", "payin_id", intent.ID)
	}
	if err := a.db.UpdatePayinIntentCheckout(r.Context(), intent.ID, providerRef, checkoutURL); err != nil {
		_ = a.db.MarkPayinIntentFailed(r.Context(), intent.ID)
		_ = a.db.ReleasePayinRequest(r.Context(), adminID, key)
		a.fail(w, "update payin intent", err)
		return
	}
	intent.ProviderRef = providerRef
	intent.CheckoutURL = checkoutURL
	intent.Status = "initialized"

	result := store.PayinCheckout{Payin: intent, CheckoutURL: checkoutURL}
	if err := a.db.CompletePayinRequest(r.Context(), adminID, key, result); err != nil {
		a.log.Warn("complete payin key", "error", err)
	}

	a.audit(r, "admin.payin.create", "payin_intent", intent.ID, map[string]any{"user_id": req.UserID, "amount_kobo": req.AmountKobo})
	a.publish(r.Context(), req.UserID, "admin", "admin.updated", map[string]any{
		"reason": "payin_created", "user_id": req.UserID, "payin_id": intent.ID,
	})
	writeJSON(w, http.StatusCreated, result)
}

func (a *API) adminPayInsSimulate(w http.ResponseWriter, r *http.Request) {
	if !a.cfg.SandboxToolsEnabled {
		writeError(w, http.StatusForbidden, "sandbox_disabled", "Sandbox tools are disabled.")
		return
	}
	intent, err := a.db.PayinIntentByID(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Pay-in not found.")
		return
	}
	if err != nil {
		a.fail(w, "load payin", err)
		return
	}
	if intent.Status == "paid" {
		writeError(w, http.StatusConflict, "already_paid", "This pay-in is already marked paid.")
		return
	}
	if intent.Status == "failed" {
		writeError(w, http.StatusUnprocessableEntity, "payin_failed", "This pay-in failed and cannot be simulated. Create a new one.")
		return
	}
	if intent.Reference == "" {
		writeError(w, http.StatusUnprocessableEntity, "payin_not_ready", "The pay-in has no reference yet.")
		return
	}
	user, err := a.db.UserByID(r.Context(), intent.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	va, err := a.db.VirtualAccountByUser(r.Context(), intent.UserID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		a.fail(w, "load salary account", err)
		return
	}
	var account *store.VirtualAccount
	if err == nil {
		account = &va
	}
	if ok, reason := payinEligibility(user, account); !ok {
		writeError(w, http.StatusUnprocessableEntity, reason, "The customer is no longer eligible for a pay-in.")
		return
	}
	if err := a.processSalary(r, intent.UserID, "", "sandbox", intent.Reference,
		intent.AmountKobo, "Sandbox pay-in"); err != nil {
		a.fail(w, "simulate payin", err)
		return
	}
	if err := a.db.MarkPayinIntentPaid(r.Context(), intent.ID); err != nil {
		a.fail(w, "mark payin paid", err)
		return
	}
	a.audit(r, "admin.payin.simulate", "payin_intent", intent.ID, map[string]any{"amount_kobo": intent.AmountKobo})
	a.publish(r.Context(), intent.UserID, "admin", "admin.updated", map[string]any{
		"reason": "payin_paid", "user_id": intent.UserID, "payin_id": intent.ID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"status": "paid", "payin_id": intent.ID})
}

func (a *API) adminPayInsList(w http.ResponseWriter, r *http.Request) {
	list, err := a.db.ListPayinIntents(r.Context(), 100)
	if err != nil {
		a.fail(w, "list payins", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payins": list})
}

func (a *API) adminPayouts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := strings.TrimSpace(q.Get("status"))
	switch status {
	case "", "pending", "processing", "succeeded", "failed", "reversed":
	default:
		writeError(w, http.StatusBadRequest, "bad_request", "Unknown payout status filter.")
		return
	}
	limit := 100
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	list, err := a.db.ListAdminTransfers(r.Context(), status, limit)
	if err != nil {
		a.fail(w, "admin payouts", err)
		return
	}
	for i := range list {
		list[i].AccountNumber = maskAccount(list[i].AccountNumber)
	}
	writeJSON(w, http.StatusOK, map[string]any{"payouts": list})
}

func (a *API) adminRuns(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := q.Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	offset := 0
	if raw := q.Get("offset"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
			offset = n
		}
	}
	list, err := a.db.ListAllSplitRuns(r.Context(), limit, offset)
	if err != nil {
		a.fail(w, "admin runs", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": list})
}

func (a *API) adminRunDetail(w http.ResponseWriter, r *http.Request) {
	run, err := a.db.GetSplitRunAdmin(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "Run not found.")
		return
	}
	if err != nil {
		a.fail(w, "admin run detail", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (a *API) adminReconciliation(w http.ResponseWriter, r *http.Request) {
	summary, err := a.db.ReconciliationSummary(r.Context())
	if err != nil {
		a.fail(w, "reconciliation", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reconciliation": summary})
}

func (a *API) adminRepairRuns(w http.ResponseWriter, r *http.Request) {
	count, err := a.db.RepairRunStatuses(r.Context())
	if err != nil {
		a.fail(w, "repair runs", err)
		return
	}
	a.audit(r, "admin.runs.repair", "split_run", "", map[string]any{"repaired": count})
	writeJSON(w, http.StatusOK, map[string]any{"repaired": count})
}

func (a *API) adminDeadJobs(w http.ResponseWriter, r *http.Request) {
	list, err := a.db.ListDeadTransfers(r.Context(), 100)
	if err != nil {
		a.fail(w, "dead jobs", err)
		return
	}
	for i := range list {
		list[i].AccountNumber = maskAccount(list[i].AccountNumber)
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": list})
}
