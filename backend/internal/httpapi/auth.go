package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 30 * 24 * time.Hour
	issuer     = "paysplit"
)

type tokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

type registerRequest struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	ConfirmPassword string `json:"confirm_password"`
	FirstName       string `json:"first_name"`
	LastName        string `json:"last_name"`
	FullName        string `json:"full_name"`
	Phone           string `json:"phone"`
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FirstName = strings.TrimSpace(req.FirstName)
	req.LastName = strings.TrimSpace(req.LastName)
	req.FullName = strings.TrimSpace(req.FullName)

	if parsed, err := mail.ParseAddress(req.Email); err != nil || parsed.Address != req.Email {
		writeError(w, http.StatusBadRequest, "bad_email", "Enter a valid email address.")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "weak_password", "The password must have at least 8 characters.")
		return
	}
	if req.ConfirmPassword != "" && req.ConfirmPassword != req.Password {
		writeError(w, http.StatusBadRequest, "password_mismatch", "The passwords do not match.")
		return
	}
	if req.FirstName != "" || req.LastName != "" {
		if req.FirstName == "" || req.LastName == "" {
			writeError(w, http.StatusBadRequest, "bad_name", "Enter both your first name and last name.")
			return
		}
		req.FullName = strings.TrimSpace(req.FirstName + " " + req.LastName)
	}
	if req.FullName == "" {
		writeError(w, http.StatusBadRequest, "bad_name", "Enter your name.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		a.fail(w, "hash password", err)
		return
	}

	user, err := a.db.CreateUser(r.Context(), req.Email, string(hash), req.FullName, req.Phone)
	if errors.Is(err, store.ErrDuplicate) {
		writeError(w, http.StatusConflict, "email_taken", "An account with this email already exists.")
		return
	}
	if err != nil {
		a.fail(w, "create user", err)
		return
	}

	// ---- auto-assign a Paystack Dedicated (Virtual) Account ----
	ctx := r.Context()
	customerInput := paystack.CreateVirtualAccountInput{
		CustomerRef: user.ID,
		FirstName:   user.FirstName,
		LastName:    user.LastName,
		Email:       user.Email,
		Phone:       user.Phone,
	}
	customerCode, err := a.paystack.CreateCustomer(ctx, customerInput)
	if err != nil {
		a.log.Warn("auto VA: create customer failed, continuing without VA", "user", user.ID, "error", err)
	} else {
		preferredBank := a.cfg.Paystack.PreferredBank
		if preferredBank == "" {
			preferredBank = "titan-paystack" // live default per config
		}
		va, err := a.paystack.CreateDedicatedAccount(ctx, customerCode, preferredBank)
		if err != nil {
			a.log.Warn("auto VA: create dedicated account failed, continuing without VA", "user", user.ID, "error", err)
		} else {
			if updErr := a.db.UpdateUserVirtualAccount(ctx, user.ID, va.AccountNumber, va.BankName, "NGN"); updErr != nil {
				a.log.Error("auto VA: update user fields failed", "user", user.ID, "error", updErr)
			}
		}
	}

	tokens, err := a.issueTokens(r, user.ID)
	if err != nil {
		a.fail(w, "issue tokens", err)
		return
	}

	if _, err := a.startEmailVerification(r.Context(), user); err != nil {
		a.log.Error("queue verification email", "user", user.ID, "error", err)
	}

	writeJSON(w, http.StatusCreated, map[string]any{"user": user, "tokens": tokens})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	var req loginRequest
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
		a.fail(w, "find user", err)
		return
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid_credentials", "Email or password is wrong.")
		return
	}

	tokens, err := a.issueTokens(r, user.ID)
	if err != nil {
		a.fail(w, "issue tokens", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"user": user, "tokens": tokens})
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (a *API) refresh(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "Send a refresh_token.")
		return
	}

	hash := a.hashRefresh(req.RefreshToken)
	userID, err := a.db.UserIDByRefreshToken(r.Context(), hash)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid_token", "The refresh token is not valid.")
		return
	}

	// Rotate: the old token cannot be used twice.
	if err := a.db.RevokeRefreshToken(r.Context(), hash); err != nil && !errors.Is(err, store.ErrNotFound) {
		a.fail(w, "revoke token", err)
		return
	}

	tokens, err := a.issueTokens(r, userID)
	if err != nil {
		a.fail(w, "issue tokens", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
}

func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := decodeJSON(w, r, &req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "Send a refresh_token.")
		return
	}
	if a.db == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
		return
	}

	_ = a.db.RevokeRefreshToken(r.Context(), a.hashRefresh(req.RefreshToken))
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "User not found.")
		return
	}
	if err != nil {
		a.fail(w, "load user", err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

func (a *API) issueTokens(r *http.Request, userID string) (tokenPair, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   userID,
		Issuer:    issuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(accessTTL)),
	}

	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(a.cfg.JWTSecret))
	if err != nil {
		return tokenPair{}, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return tokenPair{}, err
	}
	refreshToken := hex.EncodeToString(raw)

	if a.db != nil {
		if err := a.db.CreateRefreshToken(r.Context(), userID, a.hashRefresh(refreshToken), now.Add(refreshTTL)); err != nil {
			return tokenPair{}, err
		}
	}

	return tokenPair{
		AccessToken:  access,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(accessTTL.Seconds()),
	}, nil
}

func (a *API) hashRefresh(token string) string {
	sum := sha256.Sum256([]byte(a.cfg.RefreshSalt + token))
	return hex.EncodeToString(sum[:])
}

func (a *API) deleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(userIDKey).(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "missing_user", "User context not found.")
		return
	}
	if err := a.db.DeleteUser(r.Context(), userID); err != nil {
		a.log.Error("delete user", "id", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "Could not delete your account.")
		return
	}
	// Optionally revoke all refresh tokens for this user so the session immediately ends.
	a.db.RevokeAllRefreshTokens(r.Context(), userID)
	writeJSON(w, http.StatusNoContent, nil)
}

func (a *API) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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

		next.ServeHTTP(w, r.WithContext(withUserID(r.Context(), claims.Subject)))
	})
}

func (a *API) fail(w http.ResponseWriter, action string, err error) {
	a.log.Error(action, "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
}
