// Package dojah verifies BVN and NIN with the Dojah sandbox or live API.
package dojah

import (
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

	return Result{
		Reference: value,
		FirstName: body.Entity.FirstName,
		LastName:  body.Entity.LastName,
		Phone:     body.Entity.Phone,
	}, nil
}
