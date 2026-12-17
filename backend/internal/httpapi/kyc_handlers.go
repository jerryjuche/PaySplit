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
	"net/url"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/providers/dojah"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

type kycInitiateRequest struct {
	IDType   string `json:"id_type"`
	WidgetID string `json:"widget_id"`
}

func makeWidgetRef() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return "ps_" + hex.EncodeToString(raw), nil
}

func (a *API) kycWidgetID(override string) (string, error) {
	override = strings.TrimSpace(override)
	if override != "" {
		if !a.cfg.SandboxToolsEnabled {
			return "", errors.New("widget_id overrides are disabled")
		}
		return override, nil
	}
	if a.cfg.KYCProvider == "fake" {
		return "fake_widget", nil
	}
	if id := strings.TrimSpace(a.cfg.Dojah.WidgetID); id != "" {
		return id, nil
	}
	return "", errors.New("DOJAH_WIDGET_ID is not configured")
}

func splitFullName(full string) (string, string) {
	fields := strings.Fields(full)
	if len(fields) == 0 {
		return "", ""
	}
	if len(fields) == 1 {
		return fields[0], ""
	}
	return fields[0], strings.Join(fields[1:], " ")
}

func dojahHostedURL(ucode string) string {
	ucode = strings.TrimSpace(ucode)
	if ucode == "" {
		return ""
	}
	return "https://identity.dojah.io/verify/" + url.PathEscape(ucode)
}

func (a *API) initiateKYC(w http.ResponseWriter, r *http.Request) {
	user, ok := a.requireKYCProfile(w, r)
	if !ok {
		return
	}
	if user.KYCStatus == store.KYCStatusApproved {
		writeError(w, http.StatusConflict, "already_verified", "Identity verification is already approved.")
		return
	}
	var req kycInitiateRequest
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	req.IDType = strings.ToLower(strings.TrimSpace(req.IDType))
	if req.IDType != "" && req.IDType != "bvn" && req.IDType != "nin" {
		writeError(w, http.StatusBadRequest, "bad_id_type", `id_type must be "bvn" or "nin".`)
		return
	}

	// FR-04 order: the BVN/NIN identity check must pass before liveness starts.
	session, err := a.db.LatestKYCSessionByUser(r.Context(), user.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusConflict, "identity_check_required", "Complete your BVN or NIN identity check first.")
		return
	}
	if err != nil {
		a.fail(w, "load kyc session", err)
		return
	}
	if !session.IDVerified {
		writeError(w, http.StatusConflict, "identity_check_required", "Complete your BVN or NIN identity check first.")
		return
	}
	if session.IDType == "" {
		session.IDType = firstNonEmpty(req.IDType, "bvn")
	}

	widgetID, err := a.kycWidgetID(req.WidgetID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "kyc_not_configured", err.Error())
		return
	}

	first, last := splitFullName(user.FullName)
	initiated, err := a.kyc.InitiateVerification(r.Context(), dojah.InitiateRequest{
		WidgetID:    widgetID,
		ReferenceID: session.WidgetRef,
		IDType:      session.IDType,
		FirstName:   first,
		LastName:    last,
	})
	if err != nil {
		a.log.Warn("dojah initiate failed", "user", user.ID, "error", err)
		writeError(w, http.StatusBadGateway, "kyc_provider_failed", "The identity provider could not start the session. Try again.")
		return
	}

	session, err = a.db.SetKYCSessionProvider(r.Context(), session.WidgetRef, initiated.ReferenceID, initiated.Ucode)
	if err != nil {
		a.fail(w, "save dojah session", err)
		return
	}
	if err := a.db.SetKYCStatus(r.Context(), user.ID, store.KYCStatusInProgress); err != nil {
		a.fail(w, "set kyc status", err)
		return
	}
	a.publish(r.Context(), user.ID, "user", "kyc.updated", map[string]any{
		"kyc_status":      store.KYCStatusInProgress,
		"id_check_status": session.IDCheckStatus,
		"liveness_status": session.LivenessStatus,
		"next_step":       "complete_liveness",
	})

	sandboxMode := a.cfg.DojahSandbox()
	response := map[string]any{
		"widget_ref":         session.WidgetRef,
		"provider":           "dojah",
		"id_type":            session.IDType,
		"status":             "in_progress",
		"kyc_status":         store.KYCStatusInProgress,
		"id_check_status":    session.IDCheckStatus,
		"liveness_status":    session.LivenessStatus,
		"provider_reference": session.ProviderRef,
		"provider_ucode":     session.ProviderUcode,
		"hosted_url":         dojahHostedURL(session.ProviderUcode),
		"sandbox_mode":       sandboxMode,
		"config": map[string]any{
			"app_id":             a.cfg.Dojah.AppID,
			"public_key":         a.cfg.Dojah.PublicKey,
			"widget_id":          widgetID,
			"ucode":              session.ProviderUcode,
			"type":               "custom",
			"reference_id":       session.WidgetRef,
			"provider_reference": session.ProviderRef,
			"hosted_url":         dojahHostedURL(session.ProviderUcode),
			"sandbox_mode":       sandboxMode,
		},
	}
	if sandboxMode {
		response["sandbox_test_ids"] = dojahSandboxTestIDs()
	}
	writeJSON(w, http.StatusCreated, response)
}

// kycStatus returns the overall FR-05 state plus the latest stage results.
func (a *API) kycStatus(w http.ResponseWriter, r *http.Request) {
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	payload, err := a.kycStatusPayload(r.Context(), user)
	if err != nil {
		a.fail(w, "load kyc session", err)
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (a *API) kycStatusPayload(ctx context.Context, user store.User) (map[string]any, error) {
	idStatus, liveStatus := "not_started", "not_started"
	widgetRef, idType, providerRef, providerUcode := "", "", "", ""
	if session, err := a.db.LatestKYCSessionByUser(ctx, user.ID); err == nil {
		idStatus = session.IDCheckStatus
		liveStatus = session.LivenessStatus
		widgetRef = session.WidgetRef
		idType = session.IDType
		providerRef = session.ProviderRef
		providerUcode = session.ProviderUcode
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	sandboxMode := a.cfg.DojahSandbox()
	payload := map[string]any{
		"kyc_status":            user.KYCStatus,
		"id_check_status":       idStatus,
		"liveness_status":       liveStatus,
		"widget_ref":            widgetRef,
		"id_type":               idType,
		"provider":              "dojah",
		"app_id":                a.cfg.Dojah.AppID,
		"public_key":            a.cfg.Dojah.PublicKey,
		"widget_id":             a.cfg.Dojah.WidgetID,
		"provider_reference":    providerRef,
		"provider_ucode":        providerUcode,
		"hosted_url":            dojahHostedURL(providerUcode),
		"next_step":             kycNextStep(user.KYCStatus, idStatus, liveStatus),
		"email_verified":        user.EmailVerified,
		"profile_complete":      strings.TrimSpace(user.Country) != "" && strings.TrimSpace(user.Phone) != "",
		"country":               user.Country,
		"country_supported":     strings.EqualFold(user.Country, "NG"),
		"widget_id_configured":  strings.TrimSpace(a.cfg.Dojah.WidgetID) != "",
		"sandbox_tools_enabled": a.cfg.SandboxToolsEnabled,
		"sandbox_mode":          sandboxMode,
	}
	if sandboxMode {
		payload["sandbox_test_ids"] = dojahSandboxTestIDs()
	}
	return payload, nil
}

func dojahSandboxTestIDs() map[string]string {
	return map[string]string{
		"bvn": "22222222222",
		"nin": "70123456789",
	}
}

// refreshKYC asks Dojah for the latest result. It is the recovery path when a
// webhook is delayed; the webhook remains the primary source of truth.
func (a *API) refreshKYC(w http.ResponseWriter, r *http.Request) {
	user, err := a.db.UserByID(r.Context(), userIDFrom(r))
	if err != nil {
		a.fail(w, "load user", err)
		return
	}
	if user.KYCStatus == store.KYCStatusApproved {
		payload, err := a.kycStatusPayload(r.Context(), user)
		if err != nil {
			a.fail(w, "load kyc status", err)
			return
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}

	session, err := a.db.LatestKYCSessionByUser(r.Context(), user.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no_kyc_session", "Start identity verification first.")
		return
	}
	if err != nil {
		a.fail(w, "load kyc session", err)
		return
	}
	if session.ProviderRef == "" {
		writeError(w, http.StatusConflict, "no_provider_reference", "This session has no provider reference yet. Start a new verification.")
		return
	}

	result, err := a.kyc.GetVerification(r.Context(), session.ProviderRef)
	if err != nil {
		a.log.Warn("dojah refresh failed", "user", user.ID, "error", err)
		writeError(w, http.StatusBadGateway, "kyc_provider_failed", "Could not refresh the identity result. Try again.")
		return
	}

	beforeStatus := user.KYCStatus
	idStatus, liveStatus := verificationStageStatus(result)
	if _, verified, err := a.db.RecordDojahOutcome(r.Context(), session.WidgetRef,
		idStatus, liveStatus, last4Value(result.Value), result.ReferenceID,
		verificationEventStatus(result)); err != nil {
		a.fail(w, "record dojah result", err)
		return
	} else if verified {
		a.provisionSalaryAccount(r.Context(), user)
	}

	updated, err := a.db.UserByID(r.Context(), user.ID)
	if err != nil {
		a.fail(w, "reload user", err)
		return
	}
	if updated.KYCStatus != beforeStatus {
		a.notifyKYCResult(r.Context(), updated)
	}
	payload, err := a.kycStatusPayload(r.Context(), updated)
	if err != nil {
		a.fail(w, "load kyc status", err)
		return
	}
	a.publishKYC(r.Context(), user.ID, payload)
	writeJSON(w, http.StatusOK, payload)
}

func verificationStageStatus(v dojah.Verification) (string, string) {
	idOK := v.GovernmentDataOK || v.IDCheckOK
	status := strings.ToLower(strings.TrimSpace(v.VerificationStatus))
	switch status {
	case "completed":
		return passedOr(idOK, "failed"), passedOr(v.SelfieOK, "failed")
	case "pending":
		return "pending", "pending_review"
	case "failed":
		return passedOr(idOK, "failed"), passedOr(v.SelfieOK, "failed")
	case "abandoned":
		return passedOr(idOK, "not_started"), passedOr(v.SelfieOK, "not_started")
	default:
		return "pending", "in_progress"
	}
}

func verificationEventStatus(v dojah.Verification) string {
	status := strings.ToLower(strings.TrimSpace(v.VerificationStatus))
	if status == "completed" && !v.Status {
		return "failed"
	}
	return status
}

func passedOr(ok bool, fallback string) string {
	if ok {
		return "passed"
	}
	return fallback
}

func last4Value(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 4 {
		return value
	}
	return value[len(value)-4:]
}

func kycNextStep(status, idStatus, liveStatus string) string {
	switch status {
	case store.KYCStatusApproved:
		return "none"
	case store.KYCStatusPendingReview:
		return "wait_for_review"
	case store.KYCStatusActionRequired, store.KYCStatusRejected:
		if idStatus == "passed" {
			return "retry_liveness"
		}
		return "retry_identity_verification"
	case store.KYCStatusReverificationRequired:
		return "reverify_identity"
	}
	if idStatus != "passed" {
		return "complete_identity_check"
	}
	if liveStatus == "pending_review" {
		return "wait_for_review"
	}
	return "complete_liveness"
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

// verifyDojahSignatureV2 checks x-dojah-signature-v2. Dojah documents this as
// SHA256(DOJAH_SECRET_KEY), not SHA256(DOJAH_WEBHOOK_SECRET).
func verifyDojahSignatureV2(secret, header string) bool {
	if secret == "" || header == "" {
		return false
	}
	sum := sha256.Sum256([]byte(secret))
	return hmac.Equal([]byte(hex.EncodeToString(sum[:])), []byte(strings.ToLower(strings.TrimSpace(header))))
}

type dojahOutcome struct {
	EventID        string
	Reference      string
	ProviderRef    string
	EventStatus    string
	IDType         string
	Value          string
	IDStatus       string
	LivenessStatus string
}

type dojahPayload struct {
	ID                 string `json:"id"`
	ReferenceID        string `json:"reference_id"`
	WidgetRef          string `json:"widget_ref"`
	VerificationStatus string `json:"verification_status"`
	Status             bool   `json:"status"`
	IDType             string `json:"id_type"`
	Value              string `json:"value"`
	VerificationValue  string `json:"verification_value"`
	Data               struct {
		WidgetRef      string `json:"widget_ref"`
		Reference      string `json:"reference"`
		IDVerified     bool   `json:"id_verified"`
		IDCheck        bool   `json:"id_check"`
		Liveness       bool   `json:"liveness"`
		LivenessOK     bool   `json:"liveness_ok"`
		IDLast4        string `json:"id_last4"`
		Last4          string `json:"last4"`
		ProviderRef    string `json:"provider_ref"`
		Status         string `json:"status"`
		GovernmentData struct {
			Status bool `json:"status"`
		} `json:"government_data"`
		ID struct {
			Status bool `json:"status"`
		} `json:"id"`
		Selfie struct {
			Status bool `json:"status"`
		} `json:"selfie"`
	} `json:"data"`
}

func parseDojahOutcome(body []byte) (dojahOutcome, error) {
	var p dojahPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return dojahOutcome{}, err
	}

	// Legacy test payloads and older integrations used a small, flat shape.
	if strings.TrimSpace(p.VerificationStatus) == "" {
		ref := firstNonEmpty(p.Data.WidgetRef, p.Data.Reference)
		idOK := p.Data.IDVerified || p.Data.IDCheck
		liveOK := p.Data.Liveness || p.Data.LivenessOK
		return dojahOutcome{
			EventID:        firstNonEmpty(p.ID, ref, hashBody(body)),
			Reference:      ref,
			ProviderRef:    p.Data.ProviderRef,
			EventStatus:    p.Data.Status,
			Value:          firstNonEmpty(p.Data.IDLast4, p.Data.Last4),
			IDStatus:       kycStageStatus(idOK, p.Data.Status, false),
			LivenessStatus: kycStageStatus(liveOK, p.Data.Status, true),
		}, nil
	}

	ref := firstNonEmpty(p.ReferenceID, p.WidgetRef, p.Data.Reference, p.Data.WidgetRef)
	status := strings.ToLower(strings.TrimSpace(p.VerificationStatus))
	eventStatus := status
	if status == "completed" && !p.Status {
		eventStatus = "failed"
	}
	idOK := p.Data.GovernmentData.Status || p.Data.ID.Status
	liveOK := p.Data.Selfie.Status

	var idStatus, liveStatus string
	switch status {
	case "completed":
		idStatus = passedOr(idOK, "failed")
		liveStatus = passedOr(liveOK, "failed")
	case "pending":
		idStatus = "pending"
		liveStatus = "pending_review"
	case "failed":
		idStatus = passedOr(idOK, "failed")
		liveStatus = passedOr(liveOK, "failed")
	case "abandoned":
		idStatus = passedOr(idOK, "not_started")
		liveStatus = passedOr(liveOK, "not_started")
	default:
		idStatus = "pending"
		liveStatus = "in_progress"
	}

	eventID := ref + "|" + status
	if ref == "" {
		eventID = hashBody(body)
	}
	return dojahOutcome{
		EventID:        eventID,
		Reference:      ref,
		ProviderRef:    p.ReferenceID,
		EventStatus:    eventStatus,
		IDType:         p.IDType,
		Value:          firstNonEmpty(p.Value, p.VerificationValue),
		IDStatus:       idStatus,
		LivenessStatus: liveStatus,
	}, nil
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

	signatureV1 := r.Header.Get("x-dojah-signature")
	signatureV2 := r.Header.Get("x-dojah-signature-v2")
	signatureOK := verifyDojahSignature(a.cfg.Dojah.WebhookSecret, body, signatureV1) ||
		verifyDojahSignatureV2(a.cfg.Dojah.SecretKey, signatureV2)
	if !signatureOK {
		a.log.Warn("dojah webhook signature rejected",
			"has_v1_header", signatureV1 != "",
			"has_v2_header", signatureV2 != "",
			"v1_secret_configured", a.cfg.Dojah.WebhookSecret != "",
			"secret_key_configured", a.cfg.Dojah.SecretKey != "")
		writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
		return
	}

	outcome, err := parseDojahOutcome(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The body is not JSON.")
		return
	}

	fresh, err := a.db.BeginWebhook(r.Context(), "dojah", outcome.EventID, body)
	if err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		return
	}

	session, err := a.db.KYCSessionByRef(r.Context(), outcome.Reference)
	if errors.Is(err, store.ErrNotFound) {
		session, err = a.db.KYCSessionByProviderRef(r.Context(), outcome.Reference)
	}
	if errors.Is(err, store.ErrNotFound) {
		if err := a.db.MarkWebhookProcessed(r.Context(), "dojah", outcome.EventID); err != nil {
			a.log.Error("mark webhook processed", "id", outcome.EventID, "error", err)
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored_unknown_reference"})
		return
	}
	if err != nil {
		a.fail(w, "load kyc session", err)
		return
	}

	last4 := last4Value(outcome.Value)
	beforeStatus := ""
	if before, err := a.db.UserByID(r.Context(), session.UserID); err == nil {
		beforeStatus = before.KYCStatus
	}
	session, verified, err := a.db.RecordDojahOutcome(r.Context(), session.WidgetRef,
		outcome.IDStatus, outcome.LivenessStatus, last4, outcome.ProviderRef, outcome.EventStatus)
	if err != nil {
		a.fail(w, "record dojah result", err)
		return
	}

	if user, err := a.db.UserByID(r.Context(), session.UserID); err == nil {
		if verified {
			a.provisionSalaryAccount(r.Context(), user)
		}
		if user.KYCStatus != beforeStatus {
			a.notifyKYCResult(r.Context(), user)
		}
		a.publish(r.Context(), user.ID, "user", "kyc.updated", map[string]any{
			"kyc_status":      user.KYCStatus,
			"id_check_status": session.IDCheckStatus,
			"liveness_status": session.LivenessStatus,
			"next_step":       kycNextStep(user.KYCStatus, session.IDCheckStatus, session.LivenessStatus),
		})
		a.publish(r.Context(), user.ID, "admin", "admin.updated", map[string]any{
			"reason": "kyc_updated", "user_id": user.ID, "kyc_status": user.KYCStatus,
		})
	}

	if err := a.db.MarkWebhookProcessed(r.Context(), "dojah", outcome.EventID); err != nil {
		a.log.Error("mark webhook processed", "id", outcome.EventID, "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "processed", "verified": verified})
}

// provisionSalaryAccount creates the virtual account after KYC passes.
// Monnify needs the customer's BVN or NIN, so that account is created only
// after the user submits it on POST /v1/virtual-account.
func (a *API) provisionSalaryAccount(ctx context.Context, user store.User) {
	if a.cfg.ValidateForMoney() != nil {
		return
	}
	if a.cfg.DVAProvider == "monnify" {
		return
	}
	if _, err := a.db.VirtualAccountByUser(ctx, user.ID); err == nil {
		return
	}

	if _, err := a.ensureVirtualAccount(ctx, user, "", ""); err != nil {
		a.log.Warn("provision salary account", "user", user.ID, "error", err)
	}
}

func kycStageStatus(ok bool, raw string, liveness bool) string {
	if ok {
		return "passed"
	}
	s := strings.ToLower(strings.TrimSpace(raw))
	if strings.Contains(s, "reject") || strings.Contains(s, "fail") {
		return "failed"
	}
	if liveness {
		switch {
		case strings.Contains(s, "review"):
			return "pending_review"
		case strings.Contains(s, "pending"), strings.Contains(s, "progress"):
			return "in_progress"
		}
		return "not_started"
	}
	if strings.Contains(s, "pending") || strings.Contains(s, "progress") {
		return "pending"
	}
	return "not_started"
}
