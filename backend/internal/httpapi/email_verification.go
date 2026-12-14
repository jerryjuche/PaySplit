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
		"<p>Hi %s,</p><p>Your PaySplit verification code is:</p>"+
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

	// Same response whether the account is unknown, verified or throttled.
	if a.db != nil {
		if user, err := a.db.UserByEmail(r.Context(), req.Email); err == nil && !user.EmailVerified {
			if _, err := a.startEmailVerification(r.Context(), user); err != nil {
				a.log.Error("resend verification", "user", user.ID, "error", err)
			}
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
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

func (a *API) updateProfile(w http.ResponseWriter, r *http.Request) {
	current, ok := a.requireEmailVerified(w, r)
	if !ok {
		return
	}
	var req struct {
		FullName          string `json:"full_name"`
		Phone             string `json:"phone"`
		Country           string `json:"country"`
		ExpectedSalaryDay *int   `json:"expected_salary_day"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.FullName = strings.TrimSpace(req.FullName)
	req.Phone = strings.TrimSpace(req.Phone)
	req.Country = strings.TrimSpace(req.Country)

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
	a.audit(r, "profile.update", "user", userIDFrom(r), nil)
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load profile", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
