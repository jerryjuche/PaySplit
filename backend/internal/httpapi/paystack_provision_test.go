package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
)

func decodeAPIError(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return body.Error.Code, body.Error.Message
}

func TestWriteSalaryAccountProvisionErrorMapsFeatureUnavailable(t *testing.T) {
	rec := httptest.NewRecorder()
	err := fmt.Errorf("create dedicated account: %w", &paystack.APIError{
		Status:  http.StatusForbidden,
		Code:    "feature_unavailable",
		Message: "Dedicated NUBAN is not available for your business",
	})
	writeSalaryAccountProvisionError(rec, err)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	code, msg := decodeAPIError(t, rec)
	if code != "salary_account_unavailable" {
		t.Fatalf("code = %q", code)
	}
	if !strings.Contains(msg, "Dedicated Virtual Accounts") {
		t.Fatalf("message = %q", msg)
	}
}

func TestWriteSalaryAccountProvisionErrorFallsBackToProviderError(t *testing.T) {
	rec := httptest.NewRecorder()
	writeSalaryAccountProvisionError(rec, fmt.Errorf("create dedicated account: %w", &paystack.APIError{
		Status:  http.StatusBadGateway,
		Code:    "provider_error",
		Message: "upstream failure",
	}))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	code, _ := decodeAPIError(t, rec)
	if code != "provider_error" {
		t.Fatalf("code = %q", code)
	}
}

func TestResolveProviderError(t *testing.T) {
	status, code, msg := resolveProviderError(&paystack.APIError{
		Status:  http.StatusTooManyRequests,
		Code:    "429",
		Message: "Test mode daily limit of 3 live bank resolves exceeded",
	})
	if status != http.StatusTooManyRequests || code != "provider_rate_limited" {
		t.Fatalf("test-mode limit = %d %q", status, code)
	}
	if !strings.Contains(msg, "057") || !strings.Contains(msg, "1000000001") {
		t.Fatalf("message = %q", msg)
	}

	status, code, _ = resolveProviderError(&paystack.APIError{
		Status:  http.StatusUnprocessableEntity,
		Code:    "invalid_account",
		Message: "Could not resolve account",
	})
	if status != http.StatusUnprocessableEntity || code != "resolve_failed" {
		t.Fatalf("generic error = %d %q", status, code)
	}
}
