package monnify

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestParseAmountKobo(t *testing.T) {
	cases := []struct {
		in   string
		want int64
	}{
		{"100", 10_000},
		{"100.5", 10_050},
		{"100.50", 10_050},
		{"0.01", 1},
		{"1,250.00", 125_000},
		{"0", 0},
		{"100.500", 10_050},
		{"100.", 10_000},
	}
	for _, tc := range cases {
		got, err := ParseAmountKobo(tc.in)
		if err != nil {
			t.Fatalf("ParseAmountKobo(%q) error: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("ParseAmountKobo(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}

	for _, bad := range []string{"", "-1", "abc", "10.123", "1.2.3"} {
		if _, err := ParseAmountKobo(bad); err == nil {
			t.Fatalf("ParseAmountKobo(%q) expected error", bad)
		}
	}
}

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "monnify-secret"
	body := `{"eventType":"SUCCESSFUL_TRANSACTION"}`
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body))
	sig := hex.EncodeToString(mac.Sum(nil))

	if !VerifyWebhookSignature(secret, body, sig) {
		t.Fatal("valid signature rejected")
	}
	if VerifyWebhookSignature(secret, body, strings.ToUpper(sig)+"x") {
		t.Fatal("invalid signature accepted")
	}
	if VerifyWebhookSignature("", body, sig) {
		t.Fatal("empty secret accepted")
	}
	if VerifyWebhookSignature(secret, body, "") {
		t.Fatal("empty signature accepted")
	}
}

func TestClientReservedAccountAndVerify(t *testing.T) {
	var logins, reserved, verifyCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		ok := func(body any) {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestSuccessful": true,
				"responseMessage":   "success",
				"responseCode":      "0",
				"responseBody":      body,
			})
		}

		switch r.URL.Path {
		case "/api/v1/auth/login":
			logins.Add(1)
			// api-key:secret-key base64 = YXBpLWtleTpzZWNyZXQta2V5
			if r.Header.Get("Authorization") != "Basic YXBpLWtleTpzZWNyZXQta2V5" {
				t.Errorf("login auth header = %q", r.Header.Get("Authorization"))
			}
			body, _ := io.ReadAll(r.Body)
			if len(strings.TrimSpace(string(body))) != 0 {
				t.Errorf("login body must be empty, got %q", string(body))
			}
			ok(map[string]any{"accessToken": "token-123", "expiresIn": 3600})
		case "/api/v2/bank-transfer/reserved-accounts":
			reserved.Add(1)
			if r.Header.Get("Authorization") != "Bearer token-123" {
				t.Errorf("auth header = %q", r.Header.Get("Authorization"))
			}
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			if in["accountReference"] != "ps-user-1" || in["contractCode"] != "contract-1" {
				t.Errorf("reserved payload = %+v", in)
			}
			if in["getAllAvailableBanks"] != true || in["currencyCode"] != "NGN" {
				t.Errorf("reserved payload = %+v", in)
			}
			if in["bvn"] != "22222222226" {
				t.Errorf("reserved payload bvn = %v", in["bvn"])
			}
			ok(map[string]any{
				"accountReference":     "ps-user-1",
				"accountName":          "ADA LOVELACE",
				"reservationReference": "RES-1",
				"accounts": []map[string]string{
					{"bankCode": "035", "bankName": "Moniepoint MFB", "accountNumber": "9000000001"},
				},
			})
		case "/api/v2/transactions/TRX-1":
			verifyCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer token-123" {
				t.Errorf("auth header = %q", r.Header.Get("Authorization"))
			}
			ok(map[string]any{
				"transactionReference": "TRX-1",
				"paymentReference":     "PAY-1",
				"paymentStatus":        "PAID",
				"amount":               "2500.75",
				"currencyCode":         "NGN",
			})
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := New(srv.URL, "api-key", "secret-key", "contract-1")
	if !c.Configured() {
		t.Fatal("client should be configured")
	}

	acct, err := c.CreateReservedAccount(context.Background(), CreateReservedAccountInput{
		AccountReference: "ps-user-1",
		AccountName:      "Ada Lovelace",
		CustomerEmail:    "ada@example.com",
		CustomerName:     "Ada Lovelace",
		BVN:              "22222222226",
	})
	if err != nil {
		t.Fatalf("CreateReservedAccount: %v", err)
	}
	if acct.AccountNumber != "9000000001" || acct.BankName != "Moniepoint MFB" ||
		acct.AccountName != "ADA LOVELACE" || acct.ReservationReference != "RES-1" {
		t.Fatalf("account = %+v", acct)
	}

	verified, err := c.VerifyTransaction(context.Background(), "TRX-1")
	if err != nil {
		t.Fatalf("VerifyTransaction: %v", err)
	}
	if verified.Status != "PAID" || verified.AmountKobo != 250_075 || verified.Currency != "NGN" {
		t.Fatalf("verified = %+v", verified)
	}
	if verified.PaymentRef != "PAY-1" || verified.Reference != "TRX-1" {
		t.Fatalf("verified refs = %+v", verified)
	}

	if logins.Load() != 1 {
		t.Fatalf("login calls = %d, want 1 (token should be cached)", logins.Load())
	}
	if reserved.Load() != 1 || verifyCalls.Load() != 1 {
		t.Fatalf("calls reserved=%d verify=%d", reserved.Load(), verifyCalls.Load())
	}
}

func TestClientAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/auth/login" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"requestSuccessful": true,
				"responseBody":      map[string]any{"accessToken": "t", "expiresIn": 3600},
			})
			return
		}
		// Monnify can report failure with HTTP 200 and requestSuccessful=false.
		_ = json.NewEncoder(w).Encode(map[string]any{
			"requestSuccessful": false,
			"responseCode":      "99",
			"responseMessage":   "contract not found",
		})
	}))
	defer srv.Close()

	c := New(srv.URL, "api-key", "secret-key", "bad-contract")
	_, err := c.CreateReservedAccount(context.Background(), CreateReservedAccountInput{
		AccountReference: "ps-user-1",
		AccountName:      "Ada",
		CustomerEmail:    "ada@example.com",
		CustomerName:     "Ada",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !IsCode(err, "99") {
		t.Fatalf("error = %v, want code 99", err)
	}
	if !strings.Contains(err.Error(), "contract not found") {
		t.Fatalf("error = %v", err)
	}
}
