package paystack

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Paystack's official test-mode transfer fixture. Code 001 resolves accounts
// but is rejected by /transferrecipient; this pair is accepted for recipients.
const (
	TestTransferBankCode      = "057"
	TestTransferAccountNumber = "1000000001"
	TestTransferAccountName   = "QA TEST"
)

// Bank cache: Paystack banks change rarely.
var (
	bankMu      sync.Mutex
	bankCache   []Bank
	bankExpires time.Time
)

// ListBanks returns Nigerian banks. It caches the result for one hour.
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
	return append([]Bank(nil), bankCache...), nil
}

// ResolveAccount checks that an account number belongs to a bank. In test mode
// Paystack's official transfer fixture is resolved locally so it works even
// after the 3/day live lookup limit and matches what /transferrecipient accepts.
func (c *Client) ResolveAccount(ctx context.Context, accountNumber, bankCode string) (ResolveResult, error) {
	if c.TestMode() && bankCode == TestTransferBankCode && accountNumber == TestTransferAccountNumber {
		return ResolveResult{
			AccountNumber: accountNumber,
			AccountName:   TestTransferAccountName,
			BankCode:      bankCode,
		}, nil
	}
	q := url.Values{"account_number": {accountNumber}, "bank_code": {bankCode}}
	var out ResolveResult
	err := c.do(ctx, http.MethodGet, "/bank/resolve?"+q.Encode(), "", nil, &out)
	if err != nil {
		return ResolveResult{}, err
	}
	return out, nil
}
