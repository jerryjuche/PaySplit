// Package httpapi is the JSON API. It uses net/http only.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/monnify"
	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/config"
	"github.com/jerryjuche/paysplit/backend/internal/providers/dojah"
	"github.com/jerryjuche/paysplit/backend/internal/providers/mailer"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// Verifier checks a BVN or a NIN and drives hosted verification sessions.
type Verifier interface {
	VerifyBVN(ctx context.Context, bvn string) (dojah.Result, error)
	VerifyNIN(ctx context.Context, nin string) (dojah.Result, error)
	InitiateVerification(ctx context.Context, in dojah.InitiateRequest) (dojah.InitiateResponse, error)
	GetVerification(ctx context.Context, referenceID string) (dojah.Verification, error)
}

// FakeVerifier approves any 11 digit id. It is used when KYC_PROVIDER=fake.
type FakeVerifier struct{}

func (FakeVerifier) VerifyBVN(_ context.Context, bvn string) (dojah.Result, error) {
	return dojah.Result{Reference: bvn, FirstName: "Test"}, nil
}

func (FakeVerifier) VerifyNIN(_ context.Context, nin string) (dojah.Result, error) {
	return dojah.Result{Reference: nin, FirstName: "Test"}, nil
}

func (FakeVerifier) InitiateVerification(_ context.Context, in dojah.InitiateRequest) (dojah.InitiateResponse, error) {
	return dojah.InitiateResponse{Ucode: "fake-" + in.ReferenceID, ReferenceID: in.ReferenceID}, nil
}

func (FakeVerifier) GetVerification(_ context.Context, referenceID string) (dojah.Verification, error) {
	return dojah.Verification{ReferenceID: referenceID, VerificationStatus: "Ongoing"}, nil
}

// API holds the dependencies of every handler.
type API struct {
	cfg      config.Config
	db       *store.Store
	paystack *paystack.Client
	monnify  *monnify.Client
	kyc      Verifier
	mail     mailer.Sender
	log      *slog.Logger
}

// New wires the API.
func New(cfg config.Config, db *store.Store, ps *paystack.Client, mn *monnify.Client, kyc Verifier, mail mailer.Sender, log *slog.Logger) *API {
	return &API{cfg: cfg, db: db, paystack: ps, monnify: mn, kyc: kyc, mail: mail, log: log}
}

type ctxKey string

const userIDKey ctxKey = "user_id"

type route struct {
	pattern string
	handler http.Handler
}

// Handler returns the routed handler with middleware.
// Every route is served under /v1 and /api/v1 so Next.js rewrites and old checks both work.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", a.health)
	mux.HandleFunc("GET /readyz", a.ready)
	mux.HandleFunc("GET /auth-test", a.authTestPage)
	mux.HandleFunc("GET /kyc-test", a.kycTestPage)

	for _, prefix := range []string{"/v1", "/api/v1"} {
		for _, r := range a.routes(prefix) {
			mux.Handle(r.pattern, r.handler)
		}
	}

	// Health alias that some checks call.
	mux.Handle("GET /api/v1/health/ready", http.HandlerFunc(a.ready))

	return a.recoverer(a.cors(a.logRequests(a.securityHeaders(a.rateLimit(mux)))))
}

func (a *API) routes(prefix string) []route {
	authed := func(h http.HandlerFunc) http.Handler {
		return a.requireAuth(a.requireDB(a.requireVerifiedEmail(h)))
	}
	authOnly := func(h http.HandlerFunc) http.Handler {
		return a.requireAuth(a.requireDB(h))
	}
	r := func(method, path string, h http.Handler) route {
		return route{pattern: method + " " + prefix + path, handler: h}
	}

	return []route{
		// Auth
		r("POST", "/auth/register", http.HandlerFunc(a.register)),
		r("POST", "/auth/login", http.HandlerFunc(a.login)),
		r("POST", "/auth/refresh", http.HandlerFunc(a.refresh)),
		r("POST", "/auth/logout", http.HandlerFunc(a.logout)),
		r("DELETE", "/auth/delete", authOnly(http.HandlerFunc(a.deleteAccount))),
		r("POST", "/auth/verify-email", http.HandlerFunc(a.verifyEmail)),
		r("POST", "/auth/resend-verification", http.HandlerFunc(a.resendVerification)),
		r("POST", "/auth/forgot-password", http.HandlerFunc(a.forgotPassword)),
		r("POST", "/auth/reset-password", http.HandlerFunc(a.resetPassword)),
		r("GET", "/me", authOnly(http.HandlerFunc(a.me))),
		r("PATCH", "/users/profile", authed(a.updateProfile)),
		r("PATCH", "/users/password", authed(a.changePassword)),
		r("GET", "/users/notifications", authed(a.getNotifications)),
		r("PATCH", "/users/notifications", authed(a.updateNotifications)),
		r("POST", "/notifications/read", authed(a.markNotificationsRead)),
		r("GET", "/events", authOnly(a.events)),

		// KYC and salary account
		r("POST", "/kyc/initiate", authed(a.initiateKYC)),
		r("GET", "/kyc/status", authed(a.kycStatus)),
		r("POST", "/kyc/refresh", authed(a.refreshKYC)),
		r("POST", "/kyc/callback", http.HandlerFunc(a.dojahCallback)),
		r("POST", "/kyc/verify", authed(a.verifyKYC)),
		r("GET", "/virtual-account", authed(a.getVirtualAccount)),
		r("POST", "/virtual-account", authed(a.createVirtualAccount)),

		// Split rules
		r("GET", "/split-rules", authed(a.listRules)),
		r("PUT", "/split-rules", authed(a.replaceRules)),
		r("POST", "/split-rules", authed(a.addRule)),
		r("GET", "/split-rules/{id}", authed(a.getRule)),
		r("PATCH", "/split-rules/{id}", authed(a.updateRule)),
		r("DELETE", "/split-rules/{id}", authed(a.deleteRule)),
		r("POST", "/split-rules/{id}/activate", authed(a.activateRule)),
		r("POST", "/split-rules/{id}/pause", authed(a.pauseRule)),
		r("POST", "/split-rules/{id}/resume", authed(a.resumeRule)),

		// Banks and beneficiaries
		r("GET", "/banks", authed(a.listBanks)),
		r("POST", "/banks/resolve", authed(a.resolveBankAccount)),
		r("GET", "/beneficiaries", authed(a.listBeneficiaries)),
		r("POST", "/beneficiaries", authed(a.createBeneficiary)),
		r("GET", "/beneficiaries/{id}", authed(a.getBeneficiary)),
		r("PATCH", "/beneficiaries/{id}", authed(a.updateBeneficiary)),
		r("DELETE", "/beneficiaries/{id}", authed(a.deleteBeneficiary)),
		r("POST", "/beneficiaries/{id}/split-rule", authed(a.createBeneficiaryRule)),

		// Splits
		r("GET", "/splits/run-now/preview", authed(a.previewSplit)),
		r("POST", "/splits/run-now", authed(a.runNow)),
		r("GET", "/splits/history", authed(a.splitHistory)),
		r("GET", "/splits/history/{id}", authed(a.splitHistoryDetail)),

		// Dashboard and transactions
		r("GET", "/dashboard", authed(a.dashboard)),
		r("GET", "/transactions", authed(a.listTransactions)),
		r("GET", "/transactions/{id}", authed(a.getTransaction)),
		r("GET", "/transactions/{id}/receipt", authed(a.transactionReceipt)),
		r("GET", "/statements/export", authed(a.exportStatement)),

		// Admin
		r("POST", "/admin/auth/login", http.HandlerFunc(a.adminLogin)),
		r("POST", "/admin/auth/forgot-password", http.HandlerFunc(a.adminForgotPassword)),
		r("POST", "/admin/auth/reset-password", http.HandlerFunc(a.adminResetPassword)),
		r("GET", "/admin/events", a.adminAuthed(a.adminEvents)),
		r("GET", "/admin/profile", a.adminAuthed(a.adminProfile)),
		r("PATCH", "/admin/profile", a.adminAuthed(a.adminProfile)),
		r("PATCH", "/admin/password", a.adminAuthed(a.adminChangePassword)),
		r("GET", "/admin/overview", a.adminAuthed(a.adminOverview)),
		r("GET", "/admin/users", a.adminAuthed(a.adminUsers)),
		r("GET", "/admin/users/{id}", a.adminAuthed(a.adminUserDetail)),
		r("DELETE", "/admin/users/{id}", a.adminAuthed(a.adminDeleteUser)),
		r("POST", "/admin/users/{id}/kyc/approve", a.adminAuthed(a.adminApproveKYC)),
		r("DELETE", "/admin/users/{id}/beneficiaries/{beneficiaryId}", a.adminAuthed(a.adminDeleteBeneficiary)),
		r("GET", "/admin/transactions", a.adminAuthed(a.adminTransactions)),
		r("GET", "/admin/transactions/{id}", a.adminAuthed(a.adminTransactionDetail)),
		r("POST", "/admin/pay-ins", a.adminAuthed(a.adminPayInsCreate)),
		r("GET", "/admin/pay-ins", a.adminAuthed(a.adminPayInsList)),
		r("POST", "/admin/pay-ins/{id}/simulate", a.adminAuthed(a.adminPayInsSimulate)),
		r("GET", "/admin/payouts", a.adminAuthed(a.adminPayouts)),
		r("GET", "/admin/runs", a.adminAuthed(a.adminRuns)),
		r("GET", "/admin/runs/{id}", a.adminAuthed(a.adminRunDetail)),
		r("GET", "/admin/reconciliation", a.adminAuthed(a.adminReconciliation)),
		r("POST", "/admin/reconciliation/repair", a.adminAuthed(a.adminRepairRuns)),
		r("GET", "/admin/jobs/dead", a.adminAuthed(a.adminDeadJobs)),

		// Docs
		r("GET", "/openapi.yaml", http.HandlerFunc(a.openapi)),
		r("GET", "/docs", http.HandlerFunc(a.apiDocs)),

		// Wallets
		r("GET", "/wallets", authed(a.listWallets)),
		r("POST", "/wallets", authed(a.createWallet)),
		r("GET", "/wallets/{id}", authed(a.getWallet)),
		r("PATCH", "/wallets/{id}", authed(a.updateWallet)),
		r("DELETE", "/wallets/{id}", authed(a.deleteWallet)),
		r("POST", "/wallets/{id}/move-to-salary", authed(a.moveToSalary)),
		r("POST", "/wallets/{id}/allocate", authed(a.fundWallet)),

		// Money views
		r("GET", "/balance", authed(a.balance)),
		r("GET", "/statement", authed(a.statement)),
		r("GET", "/salary-payments", authed(a.salaryPayments)),
		r("GET", "/split-runs/{id}", authed(a.splitRun)),

		// Webhooks
		r("POST", "/webhooks/paystack", http.HandlerFunc(a.paystackWebhook)),
		r("POST", "/webhooks/monnify", http.HandlerFunc(a.monnifyWebhook)),
		r("POST", "/webhooks/dojah", http.HandlerFunc(a.handleDojahWebhook)),
	}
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

	psState := "missing"
	if a.cfg.Paystack.SecretKey != "" && a.cfg.Paystack.BaseURL != "" {
		psState = "configured"
	}

	status := http.StatusOK
	if dbState == "down" {
		status = http.StatusServiceUnavailable
	}

	dvaProvider := a.cfg.DVAProvider
	if dvaProvider == "" {
		dvaProvider = "paystack"
	}

	writeJSON(w, status, map[string]any{
		"status":                map[bool]string{true: "ok", false: "degraded"}[status == http.StatusOK],
		"database":              dbState,
		"paystack":              psState,
		"monnify":               map[bool]string{true: "configured", false: "missing"}[a.cfg.Monnify.Configured()],
		"dva_provider":          dvaProvider,
		"kyc":                   a.cfg.KYCProvider,
		"kyc_widget_configured": a.cfg.Dojah.WidgetID != "",
		"sandbox_tools_enabled": a.cfg.SandboxToolsEnabled,
		"env":                   a.cfg.AppEnv,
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

// decodeOptionalJSON accepts an empty body as a zero value.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	err := json.NewDecoder(r.Body).Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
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
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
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

// securityHeaders adds conservative browser protections to every response.
func (a *API) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

// rateLimit applies a small per-IP limit to sensitive authentication endpoints.
func (a *API) rateLimit(next http.Handler) http.Handler {
	type bucket struct {
		count int
		reset time.Time
	}
	var mu sync.Mutex
	buckets := make(map[string]*bucket)
	limitFor := func(path string) int {
		switch {
		case strings.HasPrefix(path, "/admin/auth/login"):
			return 5
		case strings.HasPrefix(path, "/auth"):
			return 10
		default:
			return 0
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := limitFor(r.URL.Path)
		if limit > 0 {
			ip := r.RemoteAddr
			if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
				ip = strings.Split(forwarded, ",")[0]
			}
			key := ip + ":" + r.URL.Path
			mu.Lock()
			now := time.Now()
			b := buckets[key]
			if b == nil || now.After(b.reset) {
				b = &bucket{reset: now.Add(time.Minute)}
				buckets[key] = b
			}
			b.count++
			over := b.count > limit
			mu.Unlock()
			if over {
				writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again later.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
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
