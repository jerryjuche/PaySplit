package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKYCTestPageServesHostedHarness(t *testing.T) {
	h := testAPI()
	req := httptest.NewRequest(http.MethodGet, "/kyc-test", nil)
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
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"widget.dojah.io", "https://*.dojah.io", "frame-ancestors 'none'"} {
		if !strings.Contains(csp, want) {
			t.Fatalf("content security policy missing %q: %s", want, csp)
		}
	}

	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	html := string(body)
	for _, want := range []string{
		`var API = "/v1"`,
		"paysplit.authLab.tokens",
		"paysplit.kycLab.widgetId",
		"/auth/login",
		"/users/profile",
		"/kyc/initiate",
		"/kyc/status",
		"/kyc/refresh",
		"/admin/auth/login",
		"/kyc/approve",
		`request("GET", "/readyz")`,
		"https://widget.dojah.io/widget.js",
		`id="kycForm"`,
		`id="openWidgetBtn"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("kyc test page missing %q", want)
		}
	}
}
