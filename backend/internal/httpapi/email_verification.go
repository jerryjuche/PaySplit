package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/store"
)

const (
	emailCodeTTL      = 15 * time.Minute
	emailCodeAttempts = 5
)

func hashEmailCode(salt, userID, code string) string {
	mac := hmac.New(sha256.New, []byte(salt))
	mac.Write([]byte("email_verify:" + userID + ":" + code))
	return hex.EncodeToString(mac.Sum(nil))
}

func newEmailCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// startEmailVerification creates an OTP and queues the email. It never blocks
// registration on the provider.
func (a *API) startEmailVerification(ctx context.Context, user store.User) (bool, error) {
	code, err := newEmailCode()
	if err != nil {
		return false, err
	}
	created, err := a.db.CreateEmailToken(ctx, user.ID, store.EmailPurposeVerify,
		hashEmailCode(a.cfg.RefreshSalt, user.ID, code), emailCodeTTL)
	if err != nil || !created {
		return created, err
	}

	body := fmt.Sprintf(
		"<p>Hi %s,</p><p>Welcome to PaySplit. Your email verification code is:</p>"+
			"<p style=\"font-size:28px;font-weight:700;letter-spacing:6px\">%s</p>"+
			"<p>This code expires in 15 minutes. If you did not create an account, ignore this email.</p>",
		html.EscapeString(user.FullName), code)

	if a.mail != nil && a.mail.Enabled() {
		if err := a.db.EnqueueEmail(ctx, user.Email, "Verify your PaySplit email", body); err != nil {
			return true, err
		}
		return true, nil
	}
	if a.cfg.IsProduction() {
		a.log.Error("email verification code could not be sent: email provider is not configured", "user", user.ID)
	} else {
		a.log.Info("email verification code (dev)", "email", user.Email, "code", code)
	}
	return true, nil
}

func (a *API) notifyEmailVerified(ctx context.Context, user store.User) {
	if a.mail == nil || !a.mail.Enabled() {
		return
	}
	body := fmt.Sprintf(
		"<p>Hi %s,</p><p>Your email is verified. You can now set up your profile and complete identity verification to unlock your salary account.</p>",
		html.EscapeString(user.FullName))
	if err := a.db.EnqueueEmail(ctx, user.Email, "Your PaySplit email is verified", body); err != nil {
		a.log.Error("queue verified email", "user", user.ID, "error", err)
	}
}

// notifyKYCResult sends the mandatory verification-result email (FR-24).
// Callers send it only when the overall KYC status actually changes.
func (a *API) notifyKYCResult(ctx context.Context, user store.User) {
	if a.mail == nil || !a.mail.Enabled() {
		return
	}
	subject, body := "Identity verification update", ""
	switch user.KYCStatus {
	case store.KYCStatusApproved:
		subject = "Your PaySplit identity is verified"
		body = "<p>Your identity verification is approved. Your salary account and financial features are now available.</p>"
	case store.KYCStatusPendingReview:
		subject = "Your PaySplit identity check is under review"
		body = "<p>Your identity verification is pending review. We will email you when a decision is ready.</p>"
	case store.KYCStatusRejected:
		subject = "Your PaySplit identity check was not approved"
		body = "<p>Your identity verification was not approved. Open PaySplit to see the next step.</p>"
	case store.KYCStatusActionRequired:
		subject = "Action needed on your PaySplit identity check"
		body = "<p>More information is needed to finish your identity verification. Open PaySplit to continue.</p>"
	case store.KYCStatusReverificationRequired:
		subject = "Please verify your PaySplit identity again"
		body = "<p>Your identity needs another check. Open PaySplit to start verification again.</p>"
	default:
		return
	}
	body = "<p>Hi " + html.EscapeString(user.FullName) + ",</p>" + body
	if err := a.db.EnqueueEmail(ctx, user.Email, subject, body); err != nil {
		a.log.Error("queue kyc result email", "user", user.ID, "error", err)
	}
}

func (a *API) verifyEmail(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Code = strings.TrimSpace(req.Code)
	if len(req.Code) != 6 {
		writeError(w, http.StatusBadRequest, "invalid_code", "That verification code is invalid or expired.")
		return
	}

	user, err := a.db.UserByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "invalid_code", "That verification code is invalid or expired.")
			return
		}
		a.fail(w, "load user", err)
		return
	}
	ok, err := a.db.VerifyEmailToken(r.Context(), user.ID, store.EmailPurposeVerify,
		hashEmailCode(a.cfg.RefreshSalt, user.ID, req.Code))
	if err != nil {
		a.fail(w, "verify email token", err)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_code", "That verification code is invalid or expired.")
		return
	}

	a.notifyEmailVerified(r.Context(), user)
	writeJSON(w, http.StatusOK, map[string]string{"status": "verified"})
}

func (a *API) resendVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" {
		writeError(w, http.StatusBadRequest, "bad_email", "Enter your email address.")
		return
	}
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	user, err := a.db.UserByEmail(r.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			// Keep the same answer for unknown accounts.
			writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
			return
		}
		a.fail(w, "find user", err)
		return
	}
	if user.EmailVerified {
		// Nothing to send for an account that is already verified.
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
		return
	}
	if (a.mail == nil || !a.mail.Enabled()) && a.cfg.IsProduction() {
		writeError(w, http.StatusServiceUnavailable, "email_unavailable", "We cannot send email right now. Try again later.")
		return
	}

	created, err := a.startEmailVerification(r.Context(), user)
	if err != nil {
		a.log.Error("resend verification", "user", user.ID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "Could not send a new code. Try again.")
		return
	}
	if !created {
		writeError(w, http.StatusTooManyRequests, "resend_too_soon", "Wait 60 seconds before you ask for another code.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sent"})
}

// requireEmailVerified loads the caller and enforces FR-01 gating.
func (a *API) requireEmailVerified(w http.ResponseWriter, r *http.Request) (store.User, bool) {
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "User not found.")
			return store.User{}, false
		}
		a.fail(w, "load user", err)
		return store.User{}, false
	}
	if !user.EmailVerified {
		writeError(w, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "Verify your email before continuing.")
		return store.User{}, false
	}
	return user, true
}

// requireVerifiedEmail blocks handlers until the caller verifies their email.
func (a *API) requireVerifiedEmail(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.requireEmailVerified(w, r); !ok {
			return
		}
		next.ServeHTTP(w, r)
	})
}

func notificationView(user store.User) map[string]bool {
	return map[string]bool{
		"email_salary":    user.NotifySalary,
		"email_splits":    user.NotifySplits,
		"email_transfers": user.NotifyTransfers,
		"email_receipts":  user.NotifyReceipts,
		"notify_push":     user.NotifyPush,
		"notify_sms":      user.NotifySMS,
	}
}

func (a *API) getNotifications(w http.ResponseWriter, r *http.Request) {
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load notifications", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": notificationView(user)})
}

// markNotificationsRead stores or clears read state for dashboard notifications.
func (a *API) markNotificationsRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs  []string `json:"ids"`
		Read *bool    `json:"read"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 100 {
		writeError(w, http.StatusBadRequest, "bad_request", "ids must contain between 1 and 100 notification ids")
		return
	}
	ids := make([]string, 0, len(req.IDs))
	for _, raw := range req.IDs {
		id := strings.TrimSpace(raw)
		if id == "" || len(id) > 120 {
			continue
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		writeError(w, http.StatusBadRequest, "bad_request", "no valid notification ids")
		return
	}
	read := true
	if req.Read != nil {
		read = *req.Read
	}
	if err := a.db.MarkNotificationsRead(r.Context(), userIDFrom(r), ids, read); err != nil {
		a.fail(w, "mark notifications read", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "read": read})
}

func (a *API) updateNotifications(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireEmailVerified(w, r); !ok {
		return
	}
	var req struct {
		Salary    *bool `json:"email_salary"`
		Splits    *bool `json:"email_splits"`
		Transfers *bool `json:"email_transfers"`
		Receipts  *bool `json:"email_receipts"`
		Push      *bool `json:"notify_push"`
		SMS       *bool `json:"notify_sms"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	if err := a.db.UpdateNotificationPrefs(r.Context(), userIDFrom(r), req.Salary, req.Splits, req.Transfers, req.Receipts, req.Push, req.SMS); err != nil {
		a.fail(w, "update notifications", err)
		return
	}
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load notifications", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notifications": notificationView(user)})
}

func (a *API) updateProfile(w http.ResponseWriter, r *http.Request) {
	current, ok := a.requireEmailVerified(w, r)
	if !ok {
		return
	}
	var req struct {
		FirstName         string  `json:"first_name"`
		LastName          string  `json:"last_name"`
		FullName          string  `json:"full_name"`
		Phone             string  `json:"phone"`
		Country           string  `json:"country"`
		ExpectedSalaryDay *int    `json:"expected_salary_day"`
		Employer          *string `json:"employer"`
		MonthlySalaryKobo *int64  `json:"monthly_salary_kobo"`
		BiometricsEnabled *bool   `json:"biometrics_enabled"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.FullName = strings.TrimSpace(req.FullName)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Country = strings.TrimSpace(req.Country)
	if req.Employer != nil {
		value := strings.TrimSpace(*req.Employer)
		if len(value) > 120 {
			writeError(w, http.StatusBadRequest, "bad_employer", "employer must be 120 characters or less.")
			return
		}
		req.Employer = &value
	}
	if req.MonthlySalaryKobo != nil && *req.MonthlySalaryKobo < 0 {
		writeError(w, http.StatusBadRequest, "bad_monthly_salary", "monthly_salary_kobo must be zero or more.")
		return
	}

	if req.FirstName != "" || req.LastName != "" {
		firstName, lastName := req.FirstName, req.LastName
		if firstName == "" {
			firstName = current.FirstName
		}
		if lastName == "" {
			lastName = current.LastName
		}
		if firstName == "" || lastName == "" {
			writeError(w, http.StatusBadRequest, "bad_name", "Enter both your first name and last name.")
			return
		}
		req.FullName = strings.TrimSpace(firstName + " " + lastName)
	}

	country := current.Country
	countryChanged := req.Country != ""
	if countryChanged {
		normalized, err := normalizeCountry(req.Country)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_country", err.Error())
			return
		}
		country = normalized
	}

	phone := current.Phone
	if req.Phone != "" {
		normalized, err := normalizePhone(country, req.Phone)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_phone", err.Error())
			return
		}
		phone = normalized
	} else if countryChanged && phone != "" {
		normalized, err := normalizePhone(country, phone)
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_phone", "Update your phone number for the selected country.")
			return
		}
		phone = normalized
	}

	if req.ExpectedSalaryDay != nil && (*req.ExpectedSalaryDay < 0 || *req.ExpectedSalaryDay > 31) {
		writeError(w, http.StatusBadRequest, "bad_expected_salary_day", "expected_salary_day must be between 1 and 31, or 0 to clear it.")
		return
	}

	if err := a.db.UpdateProfile(r.Context(), userIDFrom(r), req.FullName, phone, country, req.ExpectedSalaryDay); err != nil {
		a.fail(w, "update profile", err)
		return
	}
	if req.Employer != nil || req.MonthlySalaryKobo != nil || req.BiometricsEnabled != nil {
		if err := a.db.UpdateProfileSettings(r.Context(), userIDFrom(r), req.Employer, req.MonthlySalaryKobo, req.BiometricsEnabled); err != nil {
			a.fail(w, "update profile settings", err)
			return
		}
	}
	a.audit(r, "profile.update", "user", userIDFrom(r), nil)
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load profile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
