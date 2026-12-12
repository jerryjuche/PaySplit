package hepaid

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"testing"
	"time"
)

func signedHeader(secret, body string, at time.Time) http.Header {
	timestamp := strconv.FormatInt(at.Unix(), 10)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write([]byte(body))

	h := http.Header{}
	h.Set("HePaid-Signature", "t="+timestamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	return h
}

func TestVerifyWebhookAcceptsValidSignature(t *testing.T) {
	secret := "whsec_test"
	body := `{"id":"evt_1","type":"virtual_account.credited"}`
	now := time.Unix(1_700_000_000, 0)

	if err := VerifyWebhook(secret, signedHeader(secret, body, now), []byte(body), now); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
}

func TestVerifyWebhookRejectsBadSignature(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	header := signedHeader("whsec_test", `{"id":"evt_1"}`, now)

	if err := VerifyWebhook("other_secret", header, []byte(`{"id":"evt_1"}`), now); err == nil {
		t.Fatal("wrong secret must fail")
	}
	if err := VerifyWebhook("whsec_test", header, []byte(`{"id":"evt_2"}`), now); err == nil {
		t.Fatal("changed body must fail")
	}
}

func TestVerifyWebhookRejectsStaleSignature(t *testing.T) {
	secret := "whsec_test"
	body := `{"id":"evt_1"}`
	signedAt := time.Unix(1_700_000_000, 0)

	err := VerifyWebhook(secret, signedHeader(secret, body, signedAt), []byte(body), signedAt.Add(6*time.Minute))
	if err != ErrStaleSignature {
		t.Fatalf("stale: got %v", err)
	}
}

func TestVerifyWebhookRejectsMissingHeader(t *testing.T) {
	if err := VerifyWebhook("whsec_test", http.Header{}, []byte("{}"), time.Now()); err != ErrNoSignature {
		t.Fatalf("missing: got %v", err)
	}
}
