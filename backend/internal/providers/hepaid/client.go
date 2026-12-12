// Package hepaid talks to the HePaid payments API.
//
// Money is always int64 minor units (kobo). Writes carry Idempotency-Key.
package hepaid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is a small, typed HePaid API client.
type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

// New builds a client. baseURL must not end in /v1; paths add it.
func New(baseURL, secret string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  secret,
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// APIError is a provider error with its code.
type APIError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("hepaid: %d %s: %s", e.Status, e.Code, e.Message)
}

// IsCode reports a provider error code.
func IsCode(err error, code string) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == code
	}
	return false
}

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *APIError       `json:"error"`
}

func (c *Client) do(ctx context.Context, method, path, idempotencyKey string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+c.secret)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("hepaid: request: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	if res.StatusCode >= 300 {
		apiErr := &APIError{Status: res.StatusCode, Code: "http_error", Message: strings.TrimSpace(string(raw))}
		var env envelope
		if json.Unmarshal(raw, &env) == nil && env.Error != nil {
			apiErr.Code, apiErr.Message = env.Error.Code, env.Error.Message
		}
		return apiErr
	}

	if out == nil {
		return nil
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("hepaid: decode: %w", err)
	}
	if !env.Success && env.Error != nil {
		env.Error.Status = res.StatusCode
		return env.Error
	}
	if len(env.Data) == 0 {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}

// CreateVirtualAccountInput holds the customer details for the account.
type CreateVirtualAccountInput struct {
	CustomerRef string
	FirstName   string
	LastName    string
	Email       string
	Phone       string
	BVN         string
}

// VirtualAccount is the account salary is paid into.
type VirtualAccount struct {
	Reference     string `json:"reference"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
	BankName      string `json:"bank_name"`
}

// CreateVirtualAccount creates one account per customer.
func (c *Client) CreateVirtualAccount(ctx context.Context, in CreateVirtualAccountInput) (VirtualAccount, error) {
	payload := map[string]any{
		"customer": map[string]any{
			"reference":  in.CustomerRef,
			"first_name": in.FirstName,
			"last_name":  in.LastName,
			"email":      in.Email,
			"phone":      in.Phone,
			"bvn":        in.BVN,
		},
	}

	var out VirtualAccount
	if err := c.do(ctx, http.MethodPost, "/v1/virtual-accounts", "va-"+in.CustomerRef, payload, &out); err != nil {
		return VirtualAccount{}, err
	}
	return out, nil
}

// ResolvedAccount is a bank account name lookup.
type ResolvedAccount struct {
	AccountName   string `json:"account_name"`
	AccountNumber string `json:"account_number"`
	BankCode      string `json:"bank_code"`
}

// ResolveAccount asks the bank for the account name.
func (c *Client) ResolveAccount(ctx context.Context, bankCode, accountNumber string) (ResolvedAccount, error) {
	var out ResolvedAccount
	err := c.do(ctx, http.MethodPost, "/v1/transfers/resolve", "", map[string]string{
		"bank_code":      bankCode,
		"account_number": accountNumber,
	}, &out)
	return out, err
}

// TransferInput is one payout.
type TransferInput struct {
	Reference     string
	AmountKobo    int64
	BankCode      string
	AccountNumber string
	AccountName   string
	Narration     string
}

// Transfer is the provider result.
type Transfer struct {
	ID            string `json:"id"`
	Reference     string `json:"reference"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}

// CreateTransfer sends money out. Retry safely with the same Reference.
func (c *Client) CreateTransfer(ctx context.Context, in TransferInput) (Transfer, error) {
	payload := map[string]any{
		"reference":      in.Reference,
		"amount":         in.AmountKobo,
		"bank_code":      in.BankCode,
		"account_number": in.AccountNumber,
		"account_name":   in.AccountName,
		"narration":      in.Narration,
	}

	var out Transfer
	if err := c.do(ctx, http.MethodPost, "/v1/transfers", in.Reference, payload, &out); err != nil {
		return Transfer{}, err
	}
	return out, nil
}

// Balance is one product balance.
type Balance struct {
	Currency      string `json:"currency"`
	AvailableKobo int64  `json:"available"`
}

// Balances lists the product balances.
func (c *Client) Balances(ctx context.Context) ([]Balance, error) {
	var out []Balance
	err := c.do(ctx, http.MethodGet, "/v1/transfers/balances", "", nil, &out)
	return out, err
}
