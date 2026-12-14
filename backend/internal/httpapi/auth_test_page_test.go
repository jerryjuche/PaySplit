package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthTestPageServesLiveHarness(t *testing.T) {
	h := testAPI()
	req := httptest.NewRequest(http.MethodGet, "/auth-test", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("content type = %q", got)
	}
	if got := rec.Header().Get("X-Robots-Tag"); !strings.Contains(got, "noindex") {
		t.Fatalf("x-robots-tag = %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got == "" {
		t.Fatal("missing content security policy")
	}

	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`var API = "/v1"`,
		"/auth/register",
		"/auth/verify-email",
		"/auth/resend-verification",
		"/auth/login",
		"/auth/refresh",
		"/auth/logout",
		"/auth/forgot-password",
		"/auth/reset-password",
		"reset_token",
		`id="forgotForm"`,
		`id="resetForm"`,
		"/me",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("auth test page missing %q", want)
		}
	}
}
