// Package dojah verifies BVN and NIN with the Dojah sandbox or live API.
package dojah

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client is a Dojah KYC client.
type Client struct {
	baseURL string
	appID   string
	secret  string
	http    *http.Client
}

// New builds a client.
func New(baseURL, appID, secret string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		appID:   appID,
		secret:  secret,
		http:    &http.Client{Timeout: 25 * time.Second},
	}
}

// Result is a successful identity check.
type Result struct {
	Reference string
	FirstName string
	LastName  string
	Phone     string
}

// InitiateRequest starts a hosted EasyOnboard verification.
type InitiateRequest struct {
	WidgetID    string
	ReferenceID string
	IDType      string
	FirstName   string
	LastName    string
}

// InitiateResponse identifies a hosted verification session.
type InitiateResponse struct {
	Ucode       string
	ReferenceID string
	Existing    bool
}

// Verification is the authoritative EasyOnboard result.
type Verification struct {
	ReferenceID        string
	VerificationStatus string
	Status             bool
	IDType             string
	Value              string
	GovernmentDataOK   bool
	IDCheckOK          bool
	SelfieOK           bool
	Message            string
}

// APIError is a Dojah failure.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("dojah: %d: %s", e.Status, e.Message)
}

// VerifyBVN checks a BVN. Sandbox test value: 22222222222.
func (c *Client) VerifyBVN(ctx context.Context, bvn string) (Result, error) {
	return c.verify(ctx, "/api/v1/kyc/bvn/full", "bvn", bvn)
}

// VerifyNIN checks a NIN. Sandbox test value: 70123456789.
func (c *Client) VerifyNIN(ctx context.Context, nin string) (Result, error) {
	return c.verify(ctx, "/api/v1/kyc/nin", "nin", nin)
}

// InitiateVerification starts a hosted EasyOnboard flow. Sandbox and live use
// the same path; only the base URL changes.
func (c *Client) InitiateVerification(ctx context.Context, in InitiateRequest) (InitiateResponse, error) {
	if strings.TrimSpace(in.WidgetID) == "" {
		return InitiateResponse{}, errors.New("dojah: widget_id is required")
	}

	// Omit "type" so the published EasyOnboard flow runs as configured in
	// the Dojah dashboard (for example, liveness only without BVN/NIN).
	payload := map[string]any{"widget_id": strings.TrimSpace(in.WidgetID)}
	if ref := strings.TrimSpace(in.ReferenceID); ref != "" {
		payload["reference_id"] = ref
	}
	if name := strings.TrimSpace(in.FirstName); name != "" {
		payload["first_name"] = name
	}
	if name := strings.TrimSpace(in.LastName); name != "" {
		payload["last_name"] = name
	}

	raw, err := json.Marshal(payload)
	if err != nil {
		return InitiateResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/api/v1/kyc/verification/initiate", bytes.NewReader(raw))
	if err != nil {
		return InitiateResponse{}, err
	}
	req.Header.Set("AppId", c.appID)
	req.Header.Set("Authorization", c.secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return InitiateResponse{}, fmt.Errorf("dojah: initiate: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return InitiateResponse{}, err
	}

	var parsed struct {
		Entity struct {
			Ucode                string `json:"ucode"`
			ReferenceID          string `json:"reference_id"`
			ExistingVerification bool   `json:"existing_verification"`
		} `json:"entity"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &parsed)
	if res.StatusCode >= 300 {
		msg := parsed.Message
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return InitiateResponse{}, &APIError{Status: res.StatusCode, Message: msg}
	}
	if parsed.Entity.Ucode == "" || parsed.Entity.ReferenceID == "" {
		return InitiateResponse{}, errors.New("dojah: initiate returned no ucode/reference_id")
	}

	return InitiateResponse{
		Ucode:       parsed.Entity.Ucode,
		ReferenceID: parsed.Entity.ReferenceID,
		Existing:    parsed.Entity.ExistingVerification,
	}, nil
}

// GetVerification loads an EasyOnboard result by Dojah reference ID.
func (c *Client) GetVerification(ctx context.Context, referenceID string) (Verification, error) {
	referenceID = strings.TrimSpace(referenceID)
	if referenceID == "" {
		return Verification{}, errors.New("dojah: reference_id is required")
	}

	endpoint := c.baseURL + "/api/v1/kyc/verification?" +
		url.Values{"reference_id": {referenceID}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Verification{}, err
	}
	req.Header.Set("AppId", c.appID)
	req.Header.Set("Authorization", c.secret)
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return Verification{}, fmt.Errorf("dojah: verification: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Verification{}, err
	}

	var parsed struct {
		ReferenceID        string `json:"reference_id"`
		VerificationStatus string `json:"verification_status"`
		Status             bool   `json:"status"`
		IDType             string `json:"id_type"`
		Value              string `json:"value"`
		VerificationValue  string `json:"verification_value"`
		Message            string `json:"message"`
		Data               struct {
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
	_ = json.Unmarshal(body, &parsed)
	if res.StatusCode >= 300 {
		msg := parsed.Message
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return Verification{}, &APIError{Status: res.StatusCode, Message: msg}
	}

	return Verification{
		ReferenceID:        firstValue(parsed.ReferenceID, referenceID),
		VerificationStatus: parsed.VerificationStatus,
		Status:             parsed.Status,
		IDType:             parsed.IDType,
		Value:              firstValue(parsed.Value, parsed.VerificationValue),
		GovernmentDataOK:   parsed.Data.GovernmentData.Status,
		IDCheckOK:          parsed.Data.ID.Status,
		SelfieOK:           parsed.Data.Selfie.Status,
		Message:            parsed.Message,
	}, nil
}

func firstValue(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

type response struct {
	Entity struct {
		BVN       string `json:"bvn"`
		NIN       string `json:"nin"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
		Phone     string `json:"phone_number"`
	} `json:"entity"`
	Error   any    `json:"error"`
	Message string `json:"message"`
}

func (c *Client) verify(ctx context.Context, path, param, value string) (Result, error) {
	endpoint := c.baseURL + path + "?" + url.Values{param: {value}}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("AppId", c.appID)
	req.Header.Set("Authorization", c.secret)
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("dojah: request: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Result{}, err
	}

	var body response
	_ = json.Unmarshal(raw, &body)

	if res.StatusCode >= 300 {
		msg := body.Message
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return Result{}, &APIError{Status: res.StatusCode, Message: msg}
	}
	if body.Entity.BVN == "" && body.Entity.NIN == "" && body.Entity.FirstName == "" {
		return Result{}, errors.New("dojah: no identity data in response")
	}

	// Never return the raw BVN or NIN as a reference. Callers store the last
	// four digits only and must not persist the full identifier.
	return Result{
		Reference: "",
		FirstName: body.Entity.FirstName,
		LastName:  body.Entity.LastName,
		Phone:     body.Entity.Phone,
	}, nil
}
