package paystack

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"testing"
)

func TestVerifyWebhookSignatureValid(t *testing.T) {
	secret := "sk_test_test_secret"
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body))

	expectedSig := hex.EncodeToString(mac.Sum(nil))
	signature := "v1=" + expectedSig

	result := VerifyWebhookSignature(secret, body, signature)
	if !result {
		t.Fatal("valid signature should be accepted")
	}
}

func TestVerifyWebhookSignatureInvalidSecret(t *testing.T) {
	secret := "sk_test_wrong_secret"
	body := `{"event":"charge.success","data":{"reference":"abc-123","amount":50000}}`
	signature := "v1=fakehex"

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
	result := VerifyWebhookSignature("wrong_secret", body, "v1=abc")
	if result {
		t.Fatal("wrong secret should be rejected")
	}

	// Wrong body
	body2 := `{"event":"charge.success","data":{"reference":"xyz","amount":99999}}`
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body2))
	expectedSig := "v1=" + hex.EncodeToString(mac.Sum(nil))

	result = VerifyWebhookSignature(secret, body, expectedSig)
	if result {
		t.Fatal("wrong body should be rejected")
	}
}
