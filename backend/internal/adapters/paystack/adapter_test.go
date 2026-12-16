package paystack

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(srv.URL, "sk_test_secret", "sk_test_secret")
}

func TestDoParsesErrorEnvelope(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"status":false,"message":"Insufficient balance","code":"insufficient_balance","type":"validation_error"}`)
	})

	_, err := c.VerifyTransaction(context.Background(), VerifyTransactionInput{Reference: "ref-1"})
	if err == nil {
		t.Fatal("expected an error")
	}
	if !IsCode(err, "insufficient_balance") {
		t.Fatalf("expected insufficient_balance, got %v", err)
	}
}

func TestDoRejectsStatusFalseOn200(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"status":false,"message":"Invalid key","code":401}`)
	})

	_, err := c.VerifyTransaction(context.Background(), VerifyTransactionInput{Reference: "ref-1"})
	if err == nil {
		t.Fatal("status:false must be an error even with HTTP 200")
	}
	if !IsCode(err, "401") {
		t.Fatalf("expected numeric code 401, got %v", err)
	}
}

func TestInitializeCheckoutSendsReference(t *testing.T) {
	var got map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, `{"status":true,"data":{"authorization_url":"https://pay.test/abc","access_code":"ac","reference":"pspi-1"}}`)
	})

	res, err := c.InitializeCheckout(context.Background(), InitializeCheckoutInput{
		AmountKobo: 50000,
		Email:      "a@example.test",
		Reference:  "pspi-1",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if got["reference"] != "pspi-1" {
		t.Fatalf("payload reference = %v", got["reference"])
	}
	if res.Reference != "pspi-1" {
		t.Fatalf("result reference = %q", res.Reference)
	}
}

func TestCreateCustomerOmitsReferenceAndUsesMetadata(t *testing.T) {
	var got map[string]any
	var idemKey, method, path string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		idemKey = r.Header.Get("Idempotency-Key")
		method = r.Method
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, `{"status":true,"data":{"customer_code":"CUS_123"}}`)
	})

	code, err := c.CreateCustomer(context.Background(), CreateVirtualAccountInput{
		CustomerRef: "user-123",
		FirstName:   "Ada",
		LastName:    "Lovelace",
		Email:       "ada@example.test",
		Phone:       "08012345678",
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	if code != "CUS_123" {
		t.Fatalf("customer code = %q", code)
	}
	if method != http.MethodPost || path != "/customer" {
		t.Fatalf("request = %s %s", method, path)
	}
	if idemKey != "" {
		t.Fatalf("unexpected Idempotency-Key = %q", idemKey)
	}
	if _, ok := got["reference"]; ok {
		t.Fatalf("customer payload must omit reference: %v", got)
	}
	metadata, ok := got["metadata"].(map[string]any)
	if !ok || metadata["paysplit_user_id"] != "user-123" {
		t.Fatalf("metadata = %v", got["metadata"])
	}
}

func TestCreateDedicatedAccountUsesUnderscorePath(t *testing.T) {
	var got map[string]any
	var path string
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &got)
		_, _ = io.WriteString(w, `{"status":true,"data":{"id":637,"account_number":"0123456789","account_name":"PAYSPLIT / ADA","bank":{"name":"Paystack Test Bank"},"customer":{"customer_code":"CUS_123"}}}`)
	})

	va, err := c.CreateDedicatedAccount(context.Background(), "CUS_123", "test-bank")
	if err != nil {
		t.Fatalf("create dedicated account: %v", err)
	}
	if path != "/dedicated_account" {
		t.Fatalf("path = %q", path)
	}
	if got["customer"] != "CUS_123" || got["preferred_bank"] != "test-bank" {
		t.Fatalf("payload = %v", got)
	}
	if va.AccountNumber != "0123456789" || va.AccountName != "PAYSPLIT / ADA" || va.BankName != "Paystack Test Bank" {
		t.Fatalf("virtual account = %+v", va)
	}
}

func TestListBanksReturnsProviderBanksInTestMode(t *testing.T) {
	bankMu.Lock()
	oldCache, oldExpires := bankCache, bankExpires
	bankCache, bankExpires = nil, time.Time{}
	bankMu.Unlock()
	t.Cleanup(func() {
		bankMu.Lock()
		bankCache, bankExpires = oldCache, oldExpires
		bankMu.Unlock()
	})

	providerCalls := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		providerCalls++
		if r.URL.Path != "/bank" {
			t.Errorf("path = %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"status":true,"data":[{"name":"Access Bank","code":"044","slug":"access-bank"}]}`)
	})

	testBanks, err := c.ListBanks(context.Background())
	if err != nil {
		t.Fatalf("list test banks: %v", err)
	}
	if len(testBanks) != 1 || testBanks[0].Code != "044" {
		t.Fatalf("test banks = %+v", testBanks)
	}

	liveClient := New(c.baseURL, "sk_live_secret", "sk_live_secret")
	liveBanks, err := liveClient.ListBanks(context.Background())
	if err != nil {
		t.Fatalf("list live banks: %v", err)
	}
	if len(liveBanks) != 1 || liveBanks[0].Code != "044" {
		t.Fatalf("live banks = %+v", liveBanks)
	}
	if providerCalls != 1 {
		t.Fatalf("provider bank calls = %d, want 1 cached call", providerCalls)
	}
	if c.TestMode() != true || liveClient.TestMode() != false {
		t.Fatalf("test mode detection: test=%v live=%v", c.TestMode(), liveClient.TestMode())
	}
}

func TestResolveAccountUsesTestTransferFixture(t *testing.T) {
	calls := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/bank/resolve" {
			t.Errorf("path = %q", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"status":true,"data":{"account_number":"1000000001","account_name":"PROVIDER NAME","bank_code":"057"}}`)
	})

	res, err := c.ResolveAccount(context.Background(), TestTransferAccountNumber, TestTransferBankCode)
	if err != nil {
		t.Fatalf("resolve test fixture: %v", err)
	}
	if res.AccountName != TestTransferAccountName || res.BankCode != TestTransferBankCode || res.AccountNumber != TestTransferAccountNumber {
		t.Fatalf("fixture result = %+v", res)
	}
	if calls != 0 {
		t.Fatalf("test fixture called provider %d times, want 0", calls)
	}

	liveClient := New(c.baseURL, "sk_live_secret", "sk_live_secret")
	liveRes, err := liveClient.ResolveAccount(context.Background(), TestTransferAccountNumber, TestTransferBankCode)
	if err != nil {
		t.Fatalf("resolve live account: %v", err)
	}
	if liveRes.AccountName != "PROVIDER NAME" || calls != 1 {
		t.Fatalf("live result = %+v, calls = %d", liveRes, calls)
	}
}

func TestCreateTransferRefusesLiveKey(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("live transfer must not call provider")
	})
	c.secret = "sk_live_secret"
	if _, err := c.CreateTransfer(context.Background(), TransferInput{Reference: "r1", AmountKobo: 100, RecipientCode: "RCP_1"}); err == nil {
		t.Fatal("expected live transfer refusal")
	}
}

func TestVerifyWebhookSignatureValid(t *testing.T) {
	secret := "sk_test_test_secret"
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body))

	expectedSig := hex.EncodeToString(mac.Sum(nil))
	signature := expectedSig

	result := VerifyWebhookSignature(secret, body, signature)
	if !result {
		t.Fatal("valid signature should be accepted")
	}
}

func TestVerifyWebhookSignatureInvalidSecret(t *testing.T) {
	secret := "sk_test_wrong_secret"
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`
	signature := "deadbeef"

	result := VerifyWebhookSignature(secret, body, signature)
	if result {
		t.Fatal("wrong secret should be rejected")
	}
}

func TestVerifyWebhookSignatureMissing(t *testing.T) {
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`

	result := VerifyWebhookSignature("secret", body, "")
	if result {
		t.Fatal("missing signature should be rejected")
	}
}

func TestVerifyWebhookSignatureBadFormat(t *testing.T) {
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`

	result := VerifyWebhookSignature("secret", body, "invalid")
	if result {
		t.Fatal("bad format should be rejected")
	}
}

func TestVerifyWebhookSignatureRejection(t *testing.T) {
	secret := "sk_test_test_secret"
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`

	// Wrong secret
	result := VerifyWebhookSignature("wrong_secret", body, "deadbeef")
	if result {
		t.Fatal("wrong secret should be rejected")
	}

	// Wrong body
	body2 := `{"event":"charge.success","data":{"reference":"xyz","amount":99999}}`
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body2))
	expectedSig := hex.EncodeToString(mac.Sum(nil))

	result = VerifyWebhookSignature(secret, body, expectedSig)
	if result {
		t.Fatal("wrong body should be rejected")
	}
}
