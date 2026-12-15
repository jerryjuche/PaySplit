package paystack

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// TestBankCode is the bank code Paystack accepts for test-mode account resolution.
const TestBankCode = "001"

var testBank = Bank{Name: "Paystack Test Bank", Code: TestBankCode, Slug: "test-bank"}

// Bank cache: Paystack banks change rarely.
var (
	bankMu      sync.Mutex
	bankCache   []Bank
	bankExpires time.Time
)

// ListBanks returns Nigerian banks. It caches the result for one hour.
// Paystack omits its test bank from the live list, so test-mode clients get
// it added explicitly to keep beneficiary and split-rule testing possible.
func (c *Client) ListBanks(ctx context.Context) ([]Bank, error) {
	bankMu.Lock()
	defer bankMu.Unlock()
	if len(bankCache) == 0 || !time.Now().Before(bankExpires) {
		var banks []Bank
		q := url.Values{"country": {"nigeria"}, "currency": {"NGN"}, "perPage": {"100"}}
		if err := c.do(ctx, http.MethodGet, "/bank?"+q.Encode(), "", nil, &banks); err != nil {
			return nil, err
		}
		bankCache = banks
		bankExpires = time.Now().Add(time.Hour)
	}

	banks := append([]Bank(nil), bankCache...)
	if c.TestMode() {
		banks = append([]Bank{testBank}, banks...)
	}
	return banks, nil
}

// ResolveAccount checks that an account number belongs to a bank.
func (c *Client) ResolveAccount(ctx context.Context, accountNumber, bankCode string) (ResolveResult, error) {
	q := url.Values{"account_number": {accountNumber}, "bank_code": {bankCode}}
	var out ResolveResult
	err := c.do(ctx, http.MethodGet, "/bank/resolve?"+q.Encode(), "", nil, &out)
	if err != nil {
		return ResolveResult{}, err
	}
	return out, nil
}
