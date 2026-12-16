// Package paystack talks to the Paystack payments API.
// Money is always int64 kobo. Uses HMAC-SHA512 webhook signatures.
package paystack

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client is a small, typed Paystack API client.
type Client struct {
	baseURL string
	secret  string
	hmacKey string
	http    *http.Client
	// AllowLiveTransfers permits outbound transfers with a non-test secret key.
	// It stays false unless explicitly enabled in config.
	AllowLiveTransfers bool
}

// New builds a client. baseURL must not end in /v1; paths add it.
func New(baseURL, secret, hmacKey string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		secret:  secret,
		hmacKey: hmacKey,
		http:    &http.Client{Timeout: 20 * time.Second},
	}
}

// TestMode reports whether the client uses a Paystack test secret key.
func (c *Client) TestMode() bool {
	return strings.HasPrefix(c.secret, "sk_test_")
}

// LiveMoneyAllowed reports whether the client may create payment links or
// send money with a live key. Bank lookups and recipients stay allowed.
func (c *Client) LiveMoneyAllowed() bool {
	return c.TestMode() || c.AllowLiveTransfers
}

// APIError is a provider error with its code.
type APIError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("paystack: %d %s: %s", e.Status, e.Code, e.Message)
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
	Success bool            `json:"status"`
	Message string          `json:"message"`
	Code    json.RawMessage `json:"code"`
	Type    string          `json:"type"`
	Data    json.RawMessage `json:"data"`
}

// decodeCode accepts both string and numeric provider codes.
func decodeCode(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var n json.Number
	if json.Unmarshal(raw, &n) == nil {
		return n.String()
	}
	return ""
}

// do makes an HTTP request and decodes the response.
func (c *Client) do(ctx context.Context, method, path, idempotencyKey string, in any, out any) error {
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
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.secret)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("paystack: request: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	if res.StatusCode >= 300 {
		var env envelope
		_ = json.Unmarshal(raw, &env)
		apiErr := &APIError{Status: res.StatusCode, Code: decodeCode(env.Code), Message: env.Message}
		if apiErr.Code == "" {
			apiErr.Code = "http_error"
		}
		if apiErr.Message == "" {
			apiErr.Message = strings.TrimSpace(string(raw))
		}
		return apiErr
	}

	if out == nil {
		return nil
	}

	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("paystack: decode: %w", err)
	}
	if !env.Success {
		apiErr := &APIError{Status: res.StatusCode, Code: decodeCode(env.Code), Message: env.Message}
		if apiErr.Code == "" {
			apiErr.Code = "api_error"
		}
		if apiErr.Message == "" {
			apiErr.Message = "paystack request failed"
		}
		return apiErr
	}
	if len(env.Data) == 0 {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}

// VerifyWebhookSignature checks the Paystack webhook signature.
// Paystack sends x-paystack-signature = lowercase hex HMAC-SHA512(secret, raw_body).
func VerifyWebhookSignature(secret, rawBody string, signatureHeader string) bool {
	sigHex := strings.ToLower(strings.TrimSpace(signatureHeader))
	if secret == "" || sigHex == "" {
		return false
	}

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(rawBody))
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(expected), []byte(sigHex))
}

// --- Types ---

// CreateVirtualAccountInput holds customer details for dedicated account.
type CreateVirtualAccountInput struct {
	CustomerRef string
	FirstName   string
	LastName    string
	Email       string
	Phone       string
}

// VirtualAccount is the Paystack result for a dedicated account.
type VirtualAccount struct {
	ID            string
	AccountNumber string
	AccountName   string
	BankName      string
	CustomerCode  string
}

// UnmarshalJSON reads Paystack's nested bank/customer shape.
func (v *VirtualAccount) UnmarshalJSON(raw []byte) error {
	var out struct {
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
		Bank          struct {
			Name string `json:"name"`
		} `json:"bank"`
		Customer struct {
			CustomerCode string `json:"customer_code"`
		} `json:"customer"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return err
	}
	v.AccountNumber = out.AccountNumber
	v.AccountName = out.AccountName
	v.BankName = out.Bank.Name
	v.CustomerCode = out.Customer.CustomerCode
	return nil
}

// CreateCustomer creates a customer in Paystack. Paystack deduplicates by
// email and returns the existing customer, so retries are safe. The internal
// user reference belongs in metadata, not in a top-level reference field.
func (c *Client) CreateCustomer(ctx context.Context, in CreateVirtualAccountInput) (string, error) {
	type customerPayload struct {
		FirstName string            `json:"first_name"`
		LastName  string            `json:"last_name"`
		Email     string            `json:"email"`
		Phone     string            `json:"phone,omitempty"`
		Metadata  map[string]string `json:"metadata,omitempty"`
	}
	payload := customerPayload{
		FirstName: in.FirstName,
		LastName:  in.LastName,
		Email:     in.Email,
		Phone:     in.Phone,
		Metadata:  map[string]string{"paysplit_user_id": in.CustomerRef},
	}

	var out struct {
		CustomerCode string `json:"customer_code"`
	}

	err := c.do(ctx, http.MethodPost, "/customer", "", payload, &out)
	if err != nil {
		return "", err
	}
	return out.CustomerCode, nil
}

// CreateDedicatedAccount creates a dedicated virtual account for a customer.
func (c *Client) CreateDedicatedAccount(ctx context.Context, customerCode string, preferredBank string) (VirtualAccount, error) {
	payload := map[string]any{
		"customer":       customerCode,
		"preferred_bank": preferredBank,
	}

	var out VirtualAccount
	err := c.do(ctx, http.MethodPost, "/dedicated_account", "", payload, &out)
	if err != nil {
		return VirtualAccount{}, err
	}
	return out, nil
}

// InitializeCheckoutInput holds the checkout parameters.
type InitializeCheckoutInput struct {
	AmountKobo   int64
	Email        string
	CustomerCode string
	CallbackURL  string
	Reference    string
}

// InitializeCheckoutResult holds the checkout result.
type InitializeCheckoutResult struct {
	AuthorizationURL string `json:"authorization_url"`
	AccessCode       string `json:"access_code"`
	Reference        string `json:"reference"`
}

// InitializeCheckout starts a payment checkout. Live keys are refused unless
// PAYSTACK_ALLOW_LIVE_TRANSFERS=true.
func (c *Client) InitializeCheckout(ctx context.Context, in InitializeCheckoutInput) (InitializeCheckoutResult, error) {
	if !c.LiveMoneyAllowed() {
		return InitializeCheckoutResult{}, errors.New("paystack: refusing live checkout: set PAYSTACK_ALLOW_LIVE_TRANSFERS=true to allow it")
	}
	payload := map[string]any{
		"amount":       in.AmountKobo,
		"email":        in.Email,
		"callback_url": in.CallbackURL,
	}
	if in.CustomerCode != "" {
		payload["customer"] = in.CustomerCode
	}
	if in.Reference != "" {
		payload["reference"] = in.Reference
	}

	var out InitializeCheckoutResult
	err := c.do(ctx, http.MethodPost, "/transaction/initialize", in.Reference, payload, &out)
	if err != nil {
		return InitializeCheckoutResult{}, err
	}
	return out, nil
}

// VerifyTransactionInput holds the transaction reference.
type VerifyTransactionInput struct {
	Reference string
}

// VerifyTransactionResult holds verification result.
type VerifyTransactionResult struct {
	Status   string `json:"status"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
	PaidAt   string `json:"paid_at"`
}

// VerifyTransaction checks a transaction status.
func (c *Client) VerifyTransaction(ctx context.Context, in VerifyTransactionInput) (VerifyTransactionResult, error) {
	var out VerifyTransactionResult
	err := c.do(ctx, http.MethodGet, "/transaction/verify/"+in.Reference, "", nil, &out)
	if err != nil {
		return VerifyTransactionResult{}, err
	}
	return out, nil
}

// CreateTransferRecipientInput creates a transfer recipient.
type CreateTransferRecipientInput struct {
	BeneficiaryName string
	BankCode        string
	AccountNumber   string
	Currency        string
}

// CreateTransferRecipientResult holds the recipient result.
type CreateTransferRecipientResult struct {
	RecipientCode string `json:"recipient_code"`
	Reference     string `json:"reference"`
	Currency      string `json:"currency"`
	BankCode      string `json:"bank_code"`
	AccountName   string `json:"account_name"`
}

// Bank is one Paystack bank.
type Bank struct {
	Name string `json:"name"`
	Code string `json:"code"`
	Slug string `json:"slug"`
}

// ResolveResult is a resolved bank account.
type ResolveResult struct {
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
	BankCode      string `json:"bank_code"`
}

// CreateTransferRecipient creates a transfer recipient (RCP_... code).
func (c *Client) CreateTransferRecipient(ctx context.Context, in CreateTransferRecipientInput) (CreateTransferRecipientResult, error) {
	payload := map[string]any{
		"type":           "nuban",
		"name":           in.BeneficiaryName,
		"bank_code":      in.BankCode,
		"account_number": in.AccountNumber,
		"currency":       in.Currency,
	}

	var out CreateTransferRecipientResult
	err := c.do(ctx, http.MethodPost, "/transferrecipient", "", payload, &out)
	if err != nil {
		return CreateTransferRecipientResult{}, err
	}
	return out, nil
}

// TransferInput is one payout.
type TransferInput struct {
	Reference       string
	AmountKobo      int64
	RecipientCode   string
	BeneficiaryName string
}

// Transfer is the provider result.
type Transfer struct {
	ID            int64  `json:"id"`
	Reference     string `json:"reference"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}

// CreateTransfer sends money out. The reference is the idempotency key.
func (c *Client) CreateTransfer(ctx context.Context, in TransferInput) (Transfer, error) {
	if !c.TestMode() && !c.AllowLiveTransfers {
		return Transfer{}, errors.New("paystack: refusing live transfer: set PAYSTACK_ALLOW_LIVE_TRANSFERS=true to allow it")
	}
	payload := map[string]any{
		"source":    "balance",
		"reference": in.Reference,
		"amount":    in.AmountKobo,
		"recipient": in.RecipientCode,
	}

	var out Transfer
	err := c.do(ctx, http.MethodPost, "/transfer", in.Reference, payload, &out)
	if err != nil {
		return Transfer{}, err
	}
	return out, nil
}

// TransferVerifyResult holds transfer verification result.
type TransferVerifyResult struct {
	Status   string `json:"status"`
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// VerifyTransfer checks a transfer status by reference.
func (c *Client) VerifyTransfer(ctx context.Context, reference string) (TransferVerifyResult, error) {
	var out TransferVerifyResult
	err := c.do(ctx, http.MethodGet, "/transfer/verify/"+reference, "", nil, &out)
	if err != nil {
		return TransferVerifyResult{}, err
	}
	return out, nil
}
