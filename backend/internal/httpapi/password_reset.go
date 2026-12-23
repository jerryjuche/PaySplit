package httpapi

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"net/url"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// forgotPassword always returns the same response for known and unknown
// emails. It only issues a reset link when the account is a customer.
func (a *API) forgotPassword(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req forgotPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email {
		writeError(w, http.StatusBadRequest, "bad_email", "Enter a valid email address.")
		return
	}

	user, err := a.db.UserByEmail(r.Context(), email)
	switch {
	case err == nil && user.Role == "customer":
		token, tokenErr := a.db.CreatePasswordResetToken(r.Context(), user.ID)
		switch {
		case errors.Is(tokenErr, store.ErrResetThrottled):
			// Stay silent: the response must not reveal account state.
		case tokenErr != nil:
			a.log.Error("create password reset token", "user", user.ID, "error", tokenErr)
		default:
			if emailErr := a.enqueuePasswordResetEmail(r.Context(), user, token, false); emailErr != nil {
				a.log.Error("queue password reset email", "user", user.ID, "error", emailErr)
			}
		}
	case err != nil && !errors.Is(err, store.ErrNotFound):
		a.log.Error("load user for password reset", "error", err)
	}

	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

// resetPassword consumes a one-time token and revokes every live session.
func (a *API) resetPassword(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}
	var req resetPasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	if req.Token == "" {
		writeError(w, http.StatusBadRequest, "invalid_token", "The reset token is not valid or has expired.")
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

	a.audit(r, "auth.password.reset", "user", userID, nil)
	writeJSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

// passwordResetLink builds the web link that opens the reset page.
func passwordResetLink(baseURL, token string, admin bool) string {
	link := strings.TrimRight(baseURL, "/") + "/reset-password?token=" + url.QueryEscape(token)
	if admin {
		link += "&admin=1"
	}
	return link
}

func (a *API) enqueuePasswordResetEmail(ctx context.Context, user store.User, token string, admin bool) error {
	link := passwordResetLink(a.cfg.WebBaseURL, token, admin)
	if a.cfg.IsProduction() && (strings.Contains(link, "localhost") || strings.Contains(link, "127.0.0.1")) {
		a.log.Error("password reset link uses localhost; set WEB_BASE_URL", "user", user.ID)
	}

	body := passwordResetEmailBody(link, token, user.FullName)
	if a.mail != nil && a.mail.Enabled() {
		return a.db.EnqueueEmail(ctx, user.Email, "Reset your PaySplit password", body)
	}
	if a.cfg.IsProduction() {
		a.log.Error("password reset email was not sent: email provider is not configured", "user", user.ID)
		return nil
	}
	a.log.Info("password reset link (dev)", "email", user.Email, "link", link)
	return nil
}

func passwordResetEmailBody(link, token, fullName string) string {
	name := strings.TrimSpace(fullName)
	if name == "" {
		name = "there"
	}
	return fmt.Sprintf(
		"<p>Hi %s,</p>"+
			"<p>We received a request to reset your PaySplit password. Select the button below to choose a new password.</p>"+
			"<p style=\"margin:22px 0\"><a href=\"%s\" style=\"display:inline-block;background:#1a8fe2;color:#ffffff;font-weight:700;text-decoration:none;padding:12px 22px;border-radius:10px\">Choose a new password</a></p>"+
			"<p>If the button does not work, copy this link into your browser:</p>"+
			"<p style=\"font-size:13px;word-break:break-all\">%s</p>"+
			"<p>Or paste this code into the reset page:</p>"+
			"<p style=\"font-family:monospace;font-size:14px;word-break:break-all\">%s</p>"+
			"<p>This link expires in 1 hour. If you did not request it, ignore this email.</p>",
		html.EscapeString(name), html.EscapeString(link), html.EscapeString(link), html.EscapeString(token))
}
