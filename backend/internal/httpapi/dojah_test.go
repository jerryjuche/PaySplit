package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyDoojahSignature(t *testing.T) {
	body := []byte(`{"event":"kyc.verified"}`)
	good := sign("top-secret", body)

	if !verifyDojahSignature("top-secret", body, good) {
		t.Fatal("valid signature rejected")
	}
	if !verifyDojahSignature("top-secret", body, "  "+good+"  ") {
		t.Fatal("signature with whitespace rejected")
	}
	if verifyDojahSignature("top-secret", body, sign("wrong", body)) {
		t.Fatal("wrong secret accepted")
	}
	if verifyDojahSignature("top-secret", []byte(`{"event":"tampered"}`), good) {
		t.Fatal("tampered body accepted")
	}
	if verifyDojahSignature("", body, good) {
		t.Fatal("empty secret accepted")
	}
}
