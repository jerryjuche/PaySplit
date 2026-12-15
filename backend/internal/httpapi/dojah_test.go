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

func TestParseDojahOutcomeCompleted(t *testing.T) {
	body := []byte(`{
		"reference_id": "ps_test_ref",
		"verification_status": "Completed",
		"status": true,
		"id_type": "BVN",
		"value": "22222222222",
		"data": {
			"government_data": {"status": true},
			"selfie": {"status": true}
		}
	}`)
	got, err := parseDojahOutcome(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.Reference != "ps_test_ref" || got.EventID != "ps_test_ref|completed" {
		t.Fatalf("reference/event id = %q/%q", got.Reference, got.EventID)
	}
	if got.IDStatus != "passed" || got.LivenessStatus != "passed" || got.EventStatus != "completed" {
		t.Fatalf("stages = %q/%q/%q", got.IDStatus, got.LivenessStatus, got.EventStatus)
	}
	if got.Value != "22222222222" {
		t.Fatalf("value = %q", got.Value)
	}
}

func TestParseDojahOutcomePendingAndFailed(t *testing.T) {
	pending := []byte(`{
		"reference_id": "ps_pending",
		"verification_status": "Pending",
		"status": true,
		"data": {"government_data": {"status": true}, "selfie": {"status": true}}
	}`)
	got, err := parseDojahOutcome(pending)
	if err != nil {
		t.Fatalf("parse pending: %v", err)
	}
	if got.IDStatus != "pending" || got.LivenessStatus != "pending_review" {
		t.Fatalf("pending stages = %q/%q", got.IDStatus, got.LivenessStatus)
	}

	failed := []byte(`{
		"reference_id": "ps_failed",
		"verification_status": "Completed",
		"status": false,
		"data": {"government_data": {"status": true}, "selfie": {"status": false}}
	}`)
	got, err = parseDojahOutcome(failed)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if got.EventStatus != "failed" || got.LivenessStatus != "failed" {
		t.Fatalf("failed = %q/%q", got.EventStatus, got.LivenessStatus)
	}
}

func TestParseDojahOutcomeLegacy(t *testing.T) {
	body := []byte(`{"id":"dojah-id","event":"kyc.id_check","data":{"widget_ref":"ps_legacy","id_verified":true,"id_last4":"8901","status":"pending"}}`)
	got, err := parseDojahOutcome(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.Reference != "ps_legacy" || got.EventID != "dojah-id" {
		t.Fatalf("reference/event id = %q/%q", got.Reference, got.EventID)
	}
	if got.IDStatus != "passed" || got.LivenessStatus != "in_progress" {
		t.Fatalf("legacy stages = %q/%q", got.IDStatus, got.LivenessStatus)
	}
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

func TestVerifyDoojahSignatureV2(t *testing.T) {
	secret := "top-secret"
	sum := sha256.Sum256([]byte(secret))
	good := hex.EncodeToString(sum[:])

	if !verifyDojahSignatureV2(secret, good) {
		t.Fatal("valid v2 signature rejected")
	}
	if verifyDojahSignatureV2(secret, "wrong") {
		t.Fatal("wrong v2 signature accepted")
	}
	if verifyDojahSignatureV2("", good) {
		t.Fatal("empty secret accepted")
	}

	webhookSum := sha256.Sum256([]byte("webhook-secret"))
	if verifyDojahSignatureV2(secret, hex.EncodeToString(webhookSum[:])) {
		t.Fatal("v2 signature derived from webhook secret accepted")
	}
}
