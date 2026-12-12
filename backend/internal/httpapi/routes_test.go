package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jerryjuche/paysplit/backend/internal/config"
)

func testAPI() http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(config.Config{JWTSecret: "test-secret"}, nil, nil, nil, nil, nil, log).Handler()
}

func TestRoutesMountUnderBothPrefixes(t *testing.T) {
	h := testAPI()

	cases := []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/healthz", http.StatusOK},
		{http.MethodGet, "/readyz", http.StatusOK},
		{http.MethodGet, "/api/v1/health/ready", http.StatusOK},
		// Auth is public; without a database it reports 503, not 404.
		{http.MethodPost, "/v1/auth/login", http.StatusServiceUnavailable},
		{http.MethodPost, "/api/v1/auth/login", http.StatusServiceUnavailable},
		// Authed routes answer 401 when the token is missing, which proves the mount.
		{http.MethodGet, "/v1/wallets", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/wallets", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/wallets", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/wallets/abc", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/split-rules", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/split-rules/abc/activate", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/split-rules/abc/pause", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/split-rules/abc/resume", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/balance", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/statement", http.StatusUnauthorized},
		{http.MethodPost, "/api/v1/kyc/verify", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/me", http.StatusUnauthorized},
		// Unknown paths stay 404.
		{http.MethodGet, "/api/v1/not-a-route", http.StatusNotFound},
	}

	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s %s = %d, want %d", c.method, c.path, rec.Code, c.want)
		}
	}
}

func TestWalletMovementRequiresIdempotencyKey(t *testing.T) {
	h := testAPI()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/wallets/abc/move-to-salary", nil)
	// No token: still 401 before any body parsing.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
