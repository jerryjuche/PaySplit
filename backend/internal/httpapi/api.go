// Package httpapi is the JSON API. It uses net/http only.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/config"
	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/providers/dojah"
	"github.com/jerryjuche/paysplit/backend/internal/providers/hepaid"
	"github.com/jerryjuche/paysplit/backend/internal/providers/mailer"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// Verifier checks a BVN or a NIN.
type Verifier interface {
	VerifyBVN(ctx context.Context, bvn string) (dojah.Result, error)
	VerifyNIN(ctx context.Context, nin string) (dojah.Result, error)
}

// FakeVerifier approves any 11 digit id. It is used when KYC_PROVIDER=fake.
type FakeVerifier struct{}

func (FakeVerifier) VerifyBVN(_ context.Context, bvn string) (dojah.Result, error) {
	return dojah.Result{Reference: bvn, FirstName: "Test"}, nil
}

func (FakeVerifier) VerifyNIN(_ context.Context, nin string) (dojah.Result, error) {
	return dojah.Result{Reference: nin, FirstName: "Test"}, nil
}

// API holds the dependencies of every handler.
type API struct {
	cfg    config.Config
	db     *store.Store
	hepaid *hepaid.Client
	paystack *paystack.Client
	kyc    Verifier
	mail   *mailer.Client
	log    *slog.Logger
}

// New wires the API.
func New(cfg config.Config, db *store.Store, hp *hepaid.Client, ps *paystack.Client, kyc Verifier, mail *mailer.Client, log *slog.Logger) *API {
	return &API{cfg: cfg, db: db, hepaid: hp, paystack: ps, kyc: kyc, mail: mail, log: log}
}

type ctxKey string

const userIDKey ctxKey = "user_id"

// Handler returns the routed handler with middleware.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /readyz", a.ready)

	mux.HandleFunc("POST /v1/auth/register", a.register)
	mux.HandleFunc("POST /v1/auth/login", a.login)
	mux.HandleFunc("POST /v1/auth/refresh", a.refresh)
	mux.HandleFunc("POST /v1/auth/logout", a.logout)

	mux.Handle("GET /v1/me", a.requireAuth(http.HandlerFunc(a.me)))

	mux.Handle("POST /v1/kyc/verify", a.requireAuth(a.requireDB(http.HandlerFunc(a.verifyKYC))))
	mux.Handle("GET /v1/virtual-account", a.requireAuth(a.requireDB(http.HandlerFunc(a.getVirtualAccount))))
	mux.Handle("POST /v1/virtual-account", a.requireAuth(a.requireDB(http.HandlerFunc(a.createVirtualAccount))))

	mux.Handle("GET /v1/split-rules", a.requireAuth(a.requireDB(http.HandlerFunc(a.listRules))))
	mux.Handle("PUT /v1/split-rules", a.requireAuth(a.requireDB(http.HandlerFunc(a.replaceRules))))
	mux.Handle("POST /v1/split-rules", a.requireAuth(a.requireDB(http.HandlerFunc(a.addRule))))
	mux.Handle("DELETE /v1/split-rules/{id}", a.requireAuth(a.requireDB(http.HandlerFunc(a.deleteRule))))

	mux.Handle("GET /v1/balance", a.requireAuth(a.requireDB(http.HandlerFunc(a.balance))))
	mux.Handle("GET /v1/statement", a.requireAuth(a.requireDB(http.HandlerFunc(a.statement))))
	mux.Handle("GET /v1/salary-payments", a.requireAuth(a.requireDB(http.HandlerFunc(a.salaryPayments))))
	mux.Handle("GET /v1/split-runs/{id}", a.requireAuth(a.requireDB(http.HandlerFunc(a.splitRun))))
		mux.Handle("GET /api/v1/health/ready", a.requireAuth(a.requireDB(http.HandlerFunc(a.ready))))
		mux.Handle("GET /api/v1/wallets", a.requireAuth(a.requireDB(http.HandlerFunc(a.listWallets))))
		mux.Handle("POST /api/v1/wallets", a.requireAuth(a.requireDB(http.HandlerFunc(a.createWallet))))
		mux.Handle("GET /api/v1/wallets/{id}", a.requireAuth(a.requireDB(http.HandlerFunc(a.getWallet))))
		mux.Handle("PATCH /api/v1/wallets/{id}", a.requireAuth(a.requireDB(http.HandlerFunc(a.updateWallet))))
		mux.Handle("DELETE /api/v1/wallets/{id}", a.requireAuth(a.requireDB(http.HandlerFunc(a.deleteWallet))))
		mux.Handle("POST /api/v1/wallets/{id}/move-to-salary", a.requireAuth(a.requireDB(http.HandlerFunc(a.moveToSalary))))

	mux.HandleFunc("POST /v1/webhooks/hepaid", a.hepaidWebhook)
	mux.HandleFunc("POST /v1/webhooks/paystack", a.paystackWebhook)
	mux.HandleFunc("POST /v1/webhooks/dojah", a.dojahWebhook)

	return a.recoverer(a.cors(a.logRequests(mux)))
}

func (a *API) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (a *API) ready(w http.ResponseWriter, r *http.Request) {
	dbState := "unconfigured"
	if a.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := a.db.Ping(ctx); err != nil {
			dbState = "down"
		} else {
			dbState = "ok"
		}
	}

	hpState := "missing"
	if a.cfg.HePaid.SecretKey != "" && a.cfg.HePaid.BaseURL != "" {
		hpState = "configured"
	}

	status := http.StatusOK
	if dbState == "down" {
		status = http.StatusServiceUnavailable
	}

	writeJSON(w, status, map[string]any{
		"status":   map[bool]string{true: "ok", false: "degraded"}[status == http.StatusOK],
		"database": dbState,
		"hepaid":   hpState,
		"kyc":      a.cfg.KYCProvider,
		"env":      a.cfg.AppEnv,
	})
}

func (a *API) requireDB(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.db == nil {
			writeError(w, http.StatusServiceUnavailable, "database_unconfigured",
				"DATABASE_URL is not set on this service. Add it and redeploy.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return errors.New("invalid JSON body: " + err.Error())
	}
	return nil
}

func (a *API) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				a.log.Error("panic", "error", rec, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal", "unexpected error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (a *API) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && a.originAllowed(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *API) originAllowed(origin string) bool {
	for _, allowed := range a.cfg.CORSOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func (a *API) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		a.log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"ms", time.Since(start).Milliseconds())
	})
}
