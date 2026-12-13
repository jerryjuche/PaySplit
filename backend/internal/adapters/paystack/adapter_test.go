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
		_, _ = io.WriteString(w, `{"status":true,"data":{"authorization_url":"https://pay.test/abc","access_code":"ac","reference":"ps_pi_1"}}`)
	})

	res, err := c.InitializeCheckout(context.Background(), InitializeCheckoutInput{
		AmountKobo: 50000,
		Email:      "a@example.test",
		Reference:  "ps_pi_1",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if got["reference"] != "ps_pi_1" {
		t.Fatalf("payload reference = %v", got["reference"])
	}
	if res.Reference != "ps_pi_1" {
		t.Fatalf("result reference = %q", res.Reference)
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
