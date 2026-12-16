// Package monnify talks to the Monnify API for salary collection accounts.
// Paystack stays the provider for payouts, bank lookups and checkout; Monnify
// only provisions reserved (dedicated virtual) accounts and reports payments
// into them. Amounts arrive from Monnify as decimal naira strings and are
// converted to int64 kobo without floats.
package monnify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client is a small, typed Monnify API client.
type Client struct {
	baseURL      string
	apiKey       string
	secretKey    string
	contractCode string
	http         *http.Client

	mu          sync.Mutex
	token       string
	tokenExpiry time.Time
}

// New builds a client. baseURL is the Monnify host, without /api.
func New(baseURL, apiKey, secretKey, contractCode string) *Client {
	return &Client{
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       apiKey,
		secretKey:    secretKey,
		contractCode: contractCode,
		http:         &http.Client{Timeout: 25 * time.Second},
	}
}

// Name is the provider key stored on virtual accounts and salary payments.
func (c *Client) Name() string { return "monnify" }

// Configured reports whether the required credentials are present.
func (c *Client) Configured() bool {
	return c != nil && c.apiKey != "" && c.secretKey != "" && c.contractCode != "" && c.baseURL != ""
}

// APIError is a Monnify error with its response code.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("monnify: %d %s: %s", e.Status, e.Code, e.Message)
}

// IsCode reports whether a provider error carries the given response code.
func IsCode(err error, code string) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Code == code
	}
	return false
}

type envelope struct {
	RequestSuccessful bool            `json:"requestSuccessful"`
	ResponseMessage   string          `json:"responseMessage"`
	ResponseCode      string          `json:"responseCode"`
	ResponseBody      json.RawMessage `json:"responseBody"`
}

// do makes an HTTP request with a bearer token and decodes the response envelope.
func (c *Client) do(ctx context.Context, method, path, token string, in any, out any) error {
	auth := ""
	if token != "" {
		auth = "Bearer " + token
	}
	return c.doWithAuth(ctx, method, path, auth, in, out)
}

// doWithAuth makes an HTTP request with a raw Authorization header and decodes
// the response envelope.
func (c *Client) doWithAuth(ctx context.Context, method, path, auth string, in any, out any) error {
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
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("monnify: request: %w", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}

	if res.StatusCode >= 300 {
		var env envelope
		_ = json.Unmarshal(raw, &env)
		apiErr := &APIError{Status: res.StatusCode, Code: env.ResponseCode, Message: env.ResponseMessage}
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
		return fmt.Errorf("monnify: decode: %w", err)
	}
	if !env.RequestSuccessful {
		apiErr := &APIError{Status: res.StatusCode, Code: env.ResponseCode, Message: env.ResponseMessage}
		if apiErr.Code == "" {
			apiErr.Code = "api_error"
		}
		if apiErr.Message == "" {
			apiErr.Message = "monnify request failed"
		}
		return apiErr
	}
	if len(env.ResponseBody) == 0 || string(env.ResponseBody) == "null" {
		return nil
	}
	return json.Unmarshal(env.ResponseBody, out)
}

// VerifyWebhookSignature checks the Monnify webhook signature.
// Monnify sends monnify-signature = lowercase hex HMAC-SHA512(secretKey, raw_body).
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

// accessToken logs in and caches the bearer token until shortly before expiry.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.token != "" && time.Now().Before(c.tokenExpiry.Add(-60*time.Second)) {
		return c.token, nil
	}

	// Monnify login uses Basic auth (apiKey:secretKey) with no request body.
	basic := base64.StdEncoding.EncodeToString([]byte(c.apiKey + ":" + c.secretKey))
	var out struct {
		AccessToken string `json:"accessToken"`
		ExpiresIn   int64  `json:"expiresIn"`
	}
	if err := c.doWithAuth(ctx, http.MethodPost, "/api/v1/auth/login", "Basic "+basic, nil, &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.AccessToken) == "" {
		return "", errors.New("monnify: login returned an empty access token")
	}

	ttl := time.Duration(out.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 45 * time.Minute
	}
	c.token = out.AccessToken
	c.tokenExpiry = time.Now().Add(ttl)
	return c.token, nil
}

// CreateReservedAccountInput holds customer details for a reserved account.
type CreateReservedAccountInput struct {
	AccountReference string
	AccountName      string
	CustomerEmail    string
	CustomerName     string
	BVN              string
	NIN              string
}

// ReservedAccount is the Monnify result for a reserved account.
type ReservedAccount struct {
	AccountReference     string
	AccountNumber        string
	AccountName          string
	BankName             string
	ReservationReference string
}

// CreateReservedAccount provisions a dedicated virtual account (reserved
// account) with all available banks. AccountReference is the idempotency key:
// retrying with the same reference returns the existing account.
func (c *Client) CreateReservedAccount(ctx context.Context, in CreateReservedAccountInput) (ReservedAccount, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return ReservedAccount{}, err
	}

	payload := map[string]any{
		"accountReference":     in.AccountReference,
		"accountName":          in.AccountName,
		"currencyCode":         "NGN",
		"contractCode":         c.contractCode,
		"customerEmail":        in.CustomerEmail,
		"customerName":         in.CustomerName,
		"getAllAvailableBanks": true,
	}
	if strings.TrimSpace(in.BVN) != "" {
		payload["bvn"] = strings.TrimSpace(in.BVN)
	}
	if strings.TrimSpace(in.NIN) != "" {
		payload["nin"] = strings.TrimSpace(in.NIN)
	}

	var out struct {
		AccountNumber        string `json:"accountNumber"`
		AccountName          string `json:"accountName"`
		BankName             string `json:"bankName"`
		AccountReference     string `json:"accountReference"`
		ReservationReference string `json:"reservationReference"`
		Accounts             []struct {
			BankCode      string `json:"bankCode"`
			BankName      string `json:"bankName"`
			AccountNumber string `json:"accountNumber"`
		} `json:"accounts"`
	}
	if err := c.do(ctx, http.MethodPost, "/api/v2/bank-transfer/reserved-accounts", token, payload, &out); err != nil {
		return ReservedAccount{}, err
	}

	result := ReservedAccount{
		AccountReference:     out.AccountReference,
		AccountNumber:        strings.TrimSpace(out.AccountNumber),
		AccountName:          strings.TrimSpace(out.AccountName),
		BankName:             strings.TrimSpace(out.BankName),
		ReservationReference: strings.TrimSpace(out.ReservationReference),
	}
	if result.AccountNumber == "" {
		for _, a := range out.Accounts {
			if strings.TrimSpace(a.AccountNumber) != "" {
				result.AccountNumber = strings.TrimSpace(a.AccountNumber)
				if result.BankName == "" {
					result.BankName = strings.TrimSpace(a.BankName)
				}
				break
			}
		}
	}
	if result.AccountReference == "" {
		result.AccountReference = in.AccountReference
	}
	return result, nil
}

// GetReservedAccount retrieves an existing reserved account by its account
// reference. Use it to recover an account that was created earlier but whose
// result was lost, instead of creating a duplicate.
func (c *Client) GetReservedAccount(ctx context.Context, accountReference string) (ReservedAccount, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return ReservedAccount{}, err
	}

	var out struct {
		AccountNumber        string `json:"accountNumber"`
		AccountName          string `json:"accountName"`
		BankName             string `json:"bankName"`
		AccountReference     string `json:"accountReference"`
		ReservationReference string `json:"reservationReference"`
		Accounts             []struct {
			BankCode      string `json:"bankCode"`
			BankName      string `json:"bankName"`
			AccountNumber string `json:"accountNumber"`
		} `json:"accounts"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v2/bank-transfer/reserved-accounts/"+url.PathEscape(strings.TrimSpace(accountReference)), token, nil, &out); err != nil {
		return ReservedAccount{}, err
	}

	result := ReservedAccount{
		AccountReference:     out.AccountReference,
		AccountNumber:        strings.TrimSpace(out.AccountNumber),
		AccountName:          strings.TrimSpace(out.AccountName),
		BankName:             strings.TrimSpace(out.BankName),
		ReservationReference: strings.TrimSpace(out.ReservationReference),
	}
	if result.AccountNumber == "" {
		for _, a := range out.Accounts {
			if strings.TrimSpace(a.AccountNumber) != "" {
				result.AccountNumber = strings.TrimSpace(a.AccountNumber)
				if result.BankName == "" {
					result.BankName = strings.TrimSpace(a.BankName)
				}
				break
			}
		}
	}
	if result.AccountReference == "" {
		result.AccountReference = strings.TrimSpace(accountReference)
	}
	return result, nil
}

// Amount is a naira amount Monnify may send as a JSON string or number.
type Amount string

// UnmarshalJSON accepts both `"100.00"` and `100.00`.
func (a *Amount) UnmarshalJSON(raw []byte) error {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		*a = ""
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var str string
		if err := json.Unmarshal(raw, &str); err != nil {
			return err
		}
		*a = Amount(str)
		return nil
	}
	*a = Amount(s)
	return nil
}

// VerifyTransactionResult holds a verified Monnify transaction.
type VerifyTransactionResult struct {
	Status     string
	AmountKobo int64
	Currency   string
	Reference  string
	PaymentRef string
}

// VerifyTransaction checks a transaction's status and amount with Monnify.
func (c *Client) VerifyTransaction(ctx context.Context, reference string) (VerifyTransactionResult, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return VerifyTransactionResult{}, err
	}

	var out struct {
		TransactionReference string `json:"transactionReference"`
		PaymentReference     string `json:"paymentReference"`
		PaymentStatus        string `json:"paymentStatus"`
		Amount               Amount `json:"amount"`
		TotalPayable         Amount `json:"totalPayable"`
		Currency             string `json:"currency"`
		CurrencyCode         string `json:"currencyCode"`
	}
	if err := c.do(ctx, http.MethodGet, "/api/v2/transactions/"+url.PathEscape(reference), token, nil, &out); err != nil {
		return VerifyTransactionResult{}, err
	}

	rawAmount := string(out.Amount)
	if strings.TrimSpace(rawAmount) == "" {
		rawAmount = string(out.TotalPayable)
	}
	amountKobo, err := ParseAmountKobo(rawAmount)
	if err != nil {
		return VerifyTransactionResult{}, err
	}

	currency := strings.TrimSpace(out.Currency)
	if currency == "" {
		currency = strings.TrimSpace(out.CurrencyCode)
	}
	return VerifyTransactionResult{
		Status:     strings.TrimSpace(out.PaymentStatus),
		AmountKobo: amountKobo,
		Currency:   currency,
		Reference:  strings.TrimSpace(out.TransactionReference),
		PaymentRef: strings.TrimSpace(out.PaymentReference),
	}, nil
}

// ParseAmountKobo converts a decimal naira string ("100", "100.5",
// "1,250.00") into int64 kobo. It never uses floating point.
func ParseAmountKobo(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, ",", "")
	if s == "" {
		return 0, errors.New("monnify: empty amount")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("monnify: negative amount %q", raw)
	}

	parts := strings.SplitN(s, ".", 2)
	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil || whole < 0 {
		return 0, fmt.Errorf("monnify: invalid amount %q", raw)
	}

	var frac int64
	if len(parts) == 2 {
		f := parts[1]
		if f == "" {
			f = "0"
		}
		if len(f) > 2 {
			for _, r := range f[2:] {
				if r != '0' {
					return 0, fmt.Errorf("monnify: amount %q has more than 2 decimal places", raw)
				}
			}
			f = f[:2]
		}
		for len(f) < 2 {
			f += "0"
		}
		frac, err = strconv.ParseInt(f, 10, 64)
		if err != nil || frac < 0 {
			return 0, fmt.Errorf("monnify: invalid amount %q", raw)
		}
	}

	if whole > (math.MaxInt64-frac)/100 {
		return 0, fmt.Errorf("monnify: amount %q is too large", raw)
	}
	return whole*100 + frac, nil
}
