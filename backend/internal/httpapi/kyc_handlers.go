package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/providers/hepaid"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

type kycInitiateRequest struct {
	IDType string `json:"id_type"`
}

func (a *API) initiateKYC(w http.ResponseWriter, r *http.Request) {
	var req kycInitiateRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.IDType = strings.ToLower(strings.TrimSpace(req.IDType))
	if req.IDType != "bvn" && req.IDType != "nin" {
		writeError(w, http.StatusBadRequest, "bad_id_type", `id_type must be "bvn" or "nin".`)
		return
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		a.fail(w, "widget ref", err)
		return
	}
	widgetRef := "ps_" + hex.EncodeToString(raw)

	session, err := a.db.CreateKYCSession(r.Context(), widgetRef, userIDFrom(r), req.IDType)
	if err != nil {
		a.fail(w, "save kyc session", err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"widget_ref": session.WidgetRef,
		"provider":   "dojah",
		"id_type":    session.IDType,
		"status":     session.Status,
		"config": map[string]any{
			"app_id":     a.cfg.Dojah.AppID,
			"public_key": a.cfg.Dojah.PublicKey,
			"type":       "easyonboard",
			"widget_ref": session.WidgetRef,
		},
	})
}

// dojahCallback never trusts the body. It only tells the client to wait for
// the signed webhook, and records that a callback arrived.
func (a *API) dojahCallback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		WidgetRef string `json:"widget_ref"`
		Reference string `json:"reference"`
	}
	_ = decodeJSON(w, r, &body)
	ref := firstNonEmpty(body.WidgetRef, body.Reference)
	if ref != "" {
		a.audit(r, "kyc.callback", "kyc_session", ref, nil)
	}
	writeJSON(w, http.StatusAccepted, map[string]string{
		"status":  "pending",
		"message": "Verification is confirmed by the signed Dojah webhook only.",
	})
}

func verifyDojahSignature(secret string, body []byte, header string) bool {
	if secret == "" || header == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(strings.ToLower(strings.TrimSpace(header))))
}

type dojahEvent struct {
	ID    string `json:"id"`
	Event string `json:"event"`
	Data  struct {
		WidgetRef   string `json:"widget_ref"`
		Reference   string `json:"reference"`
		IDVerified  bool   `json:"id_verified"`
		IDCheck     bool   `json:"id_check"`
		Liveness    bool   `json:"liveness"`
		LivenessOK  bool   `json:"liveness_ok"`
		IDLast4     string `json:"id_last4"`
		Last4       string `json:"last4"`
		ProviderRef string `json:"provider_ref"`
		Status      string `json:"status"`
	} `json:"data"`
}

func (a *API) handleDojahWebhook(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Cannot read the body.")
		return
	}

	if !verifyDojahSignature(a.cfg.Dojah.WebhookSecret, body, r.Header.Get("x-dojah-signature")) {
		writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
		return
	}

	var event dojahEvent
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The body is not JSON.")
		return
	}

	eventID := firstNonEmpty(event.ID, event.Data.Reference, event.Data.WidgetRef, hashBody(body))
	fresh, err := a.db.BeginWebhook(r.Context(), "dojah", eventID, body)
	if err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		return
	}

	ref := firstNonEmpty(event.Data.WidgetRef, event.Data.Reference)
	session, err := a.db.KYCSessionByRef(r.Context(), ref)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "Unknown KYC session.")
			return
		}
		a.fail(w, "load kyc session", err)
		return
	}

	idOK := event.Data.IDVerified || event.Data.IDCheck
	liveOK := event.Data.Liveness || event.Data.LivenessOK
	last4 := firstNonEmpty(event.Data.IDLast4, event.Data.Last4)

	_, verified, err := a.db.RecordDojahResult(r.Context(), session.WidgetRef, idOK, liveOK, last4, event.Data.ProviderRef)
	if err != nil {
		a.fail(w, "record dojah result", err)
		return
	}

	if verified {
		if user, err := a.db.UserByID(r.Context(), session.UserID); err == nil {
			a.provisionSalaryAccount(r.Context(), user)
		}
	}

	if err := a.db.MarkWebhookProcessed(r.Context(), "dojah", eventID); err != nil {
		a.log.Error("mark webhook processed", "id", eventID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "processed", "verified": verified})
}

// provisionSalaryAccount creates the virtual account after KYC passes.
func (a *API) provisionSalaryAccount(ctx context.Context, user store.User) {
	if a.hepaid == nil || a.cfg.ValidateForMoney() != nil {
		return
	}
	if _, err := a.db.VirtualAccountByUser(ctx, user.ID); err == nil {
		return
	}

	firstName, lastName := splitName(user.FullName)
	created, err := a.hepaid.CreateVirtualAccount(ctx, hepaid.CreateVirtualAccountInput{
		CustomerRef: user.ID,
		FirstName:   firstName,
		LastName:    lastName,
		Email:       user.Email,
		Phone:       user.Phone,
	})
	if err != nil {
		a.log.Warn("provision salary account", "user", user.ID, "error", err)
		return
	}

	_, err = a.db.SaveVirtualAccount(ctx, store.VirtualAccount{
		UserID:        user.ID,
		Provider:      "hepaid",
		ProviderRef:   created.Reference,
		AccountNumber: created.AccountNumber,
		AccountName:   created.AccountName,
		BankName:      created.BankName,
		Status:        "active",
	})
	if err != nil && !errors.Is(err, store.ErrDuplicate) {
		a.log.Warn("save salary account", "user", user.ID, "error", err)
	}
}
