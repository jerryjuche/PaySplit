package paystack

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"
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
	if len(bankCache) > 0 && time.Now().Before(bankExpires) {
		return bankCache, nil
	}

	var banks []Bank
	q := url.Values{"country": {"nigeria"}, "currency": {"NGN"}, "perPage": {"100"}}
	if err := c.do(ctx, http.MethodGet, "/bank?"+q.Encode(), "", nil, &banks); err != nil {
		return nil, err
	}
	bankCache = banks
	bankExpires = time.Now().Add(time.Hour)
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
