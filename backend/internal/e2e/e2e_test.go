//go:build e2e

// Package e2e drives the real HTTP API, store, worker and webhook path against
// a mock Paystack server. Run it with:
//
//	TEST_DATABASE_URL=... go test -tags e2e ./internal/e2e -v
package e2e

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/config"
	"github.com/jerryjuche/paysplit/backend/internal/httpapi"
	"github.com/jerryjuche/paysplit/backend/internal/store"
	"github.com/jerryjuche/paysplit/backend/internal/worker"
)

const salaryKobo int64 = 100_000

type mockPaystack struct {
	srv           *httptest.Server
	secret        string
	accountNumber string
	verifyCalls   atomic.Int32
	transferCalls atomic.Int32
}

func newMockPaystack(t *testing.T) *mockPaystack {
	t.Helper()
	m := &mockPaystack{
		secret:        fmt.Sprintf("sk_test_e2e_%d", time.Now().UnixNano()),
		accountNumber: fmt.Sprintf("99%08d", time.Now().UnixNano()%100_000_000),
	}
	m.srv = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockPaystack) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	ok := func(data any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"status": true, "message": "ok", "data": data})
	}
	decode := func(v any) {
		_ = json.NewDecoder(r.Body).Decode(v)
	}

	switch {
	case r.URL.Path == "/customer":
		ok(map[string]any{"customer_code": "CUS_e2e"})
	case r.URL.Path == "/dedicated_account":
		ok(map[string]any{
			"id":             637,
			"account_number": m.accountNumber,
			"account_name":   "PAYSPLIT / E2E",
			"bank":           map[string]any{"name": "Test Bank"},
			"customer":       map[string]any{"customer_code": "CUS_e2e"},
		})
	case r.URL.Path == "/transaction/initialize":
		var in struct {
			Reference string `json:"reference"`
		}
		decode(&in)
		ok(map[string]any{
			"authorization_url": "https://checkout.test/e2e",
			"access_code":       "access_e2e",
			"reference":         in.Reference,
		})
	case strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
		m.verifyCalls.Add(1)
		ref := strings.TrimPrefix(r.URL.Path, "/transaction/verify/")
		ok(map[string]any{
			"status":    "success",
			"amount":    salaryKobo,
			"currency":  "NGN",
			"reference": ref,
		})
	case r.URL.Path == "/bank/resolve":
		ok(map[string]any{
			"account_number": "0123456789",
			"account_name":   "LANDLORD TRUST",
			"bank_code":      "058",
		})
	case r.URL.Path == "/transferrecipient":
		ok(map[string]any{"recipient_code": "RCP_e2e"})
	case r.URL.Path == "/transfer":
		m.transferCalls.Add(1)
		var in struct {
			Reference string `json:"reference"`
		}
		decode(&in)
		ok(map[string]any{"id": 4242, "reference": in.Reference, "status": "success"})
	case strings.HasPrefix(r.URL.Path, "/transfer/verify/"):
		ref := strings.TrimPrefix(r.URL.Path, "/transfer/verify/")
		ok(map[string]any{"id": 4242, "reference": ref, "status": "success"})
	default:
		http.Error(w, "unexpected Paystack path: "+r.URL.Path, http.StatusNotFound)
	}
}

type client struct {
	t    *testing.T
	base string
}

func (c client) do(method, path, token, idem string, body any) (int, map[string]any) {
	c.t.Helper()
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal %s: %v", path, err)
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rdr)
	if err != nil {
		c.t.Fatalf("request %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	return res.StatusCode, out
}

func (c client) webhook(body, signature string) int {
	c.t.Helper()
	req, err := http.NewRequest(http.MethodPost, c.base+"/v1/webhooks/paystack", strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-paystack-signature", signature)
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		c.t.Fatalf("webhook: %v", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		c.t.Logf("webhook response %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return res.StatusCode
}

func sign(secret, body string) string {
	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func mustString(t *testing.T, m map[string]any, key string) string {
	t.Helper()
	v, ok := m[key].(string)
	if !ok {
		t.Fatalf("expected string %q, got %T in %v", key, m[key], m)
	}
	return v
}

func mustInt(t *testing.T, m map[string]any, key string) int64 {
	t.Helper()
	v, ok := m[key].(float64)
	if !ok {
		t.Fatalf("expected number %q, got %T in %v", key, m[key], m)
	}
	return int64(v)
}

func TestPaystackSalaryPath(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set TEST_DATABASE_URL to run the Paystack E2E")
	}

	ctx := context.Background()
	db, err := store.Open(ctx, dbURL)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(db.Close)
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	mock := newMockPaystack(t)
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg := config.Config{
		AppEnv:      "test",
		AppBaseURL:  "http://localhost",
		JWTSecret:   "e2e-jwt-secret",
		RefreshSalt: "e2e-refresh-salt",
		KYCProvider: "fake",
		CORSOrigins: []string{"http://localhost"},
		Dojah:       config.Dojah{WebhookSecret: "e2e-dojah-secret"},
		Paystack:    config.Paystack{SecretKey: mock.secret, PublicKey: "pk_test_e2e", BaseURL: mock.srv.URL},
	}
	ps := paystack.New(mock.srv.URL, mock.secret, mock.secret)
	mail := newCaptureMailer()
	api := httpapi.New(cfg, db, ps, nil, httpapi.FakeVerifier{}, mail, log)
	srv := httptest.NewServer(api.Handler())
	t.Cleanup(srv.Close)

	workerCtx, stopWorker := context.WithCancel(ctx)
	t.Cleanup(stopWorker)
	go worker.New(db, ps, log).Run(workerCtx)
	go worker.NewEmail(db, mail, log).Run(workerCtx)

	c := client{t: t, base: srv.URL}
	suffix := time.Now().UnixNano()

	adminPass := "adminpass12345"
	hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash admin password: %v", err)
	}
	adminEmail := fmt.Sprintf("e2e-admin-%d@example.test", suffix)
	admin, err := db.SeedAdmin(ctx, adminEmail, string(hash), false)
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	t.Cleanup(func() { _ = db.DeleteUser(context.Background(), admin.ID) })

	email := fmt.Sprintf("e2e-user-%d@example.test", suffix)
	code, resp := c.do(http.MethodPost, "/v1/auth/register", "", "", map[string]string{
		"email":            email,
		"password":         "password12345",
		"confirm_password": "password12345",
		"first_name":       "E2E",
		"last_name":        "User",
	})
	if code != http.StatusCreated {
		t.Fatalf("register: %d %v", code, resp)
	}
	user := resp["user"].(map[string]any)
	userID := mustString(t, user, "id")
	t.Cleanup(func() { _ = db.DeleteUser(context.Background(), userID) })
	token := mustString(t, resp["tokens"].(map[string]any), "access_token")
	if verified, _ := user["email_verified"].(bool); verified {
		t.Fatal("new user unexpectedly email verified")
	}
	if got := mustString(t, user, "kyc_status"); got != store.KYCStatusNotStarted {
		t.Fatalf("new user kyc_status = %q", got)
	}

	// Profile and KYC are blocked until the email is verified.
	code, resp = c.do(http.MethodPost, "/v1/kyc/initiate", token, "", map[string]string{"id_type": "bvn"})
	if code != http.StatusForbidden {
		t.Fatalf("kyc before email verification: %d %v", code, resp)
	}
	if got := mustString(t, resp["error"].(map[string]any), "code"); got != "EMAIL_NOT_VERIFIED" {
		t.Fatalf("gate code = %q", got)
	}
	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]string{"full_name": "E2E User"})
	if code != http.StatusForbidden {
		t.Fatalf("profile before email verification: %d %v", code, resp)
	}

	code, resp = c.do(http.MethodPost, "/v1/auth/verify-email", "", "", map[string]string{
		"email": email, "code": "000000",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("wrong code: %d %v", code, resp)
	}
	otp := mail.waitCode(t)
	code, resp = c.do(http.MethodPost, "/v1/auth/verify-email", "", "", map[string]string{
		"email": email, "code": otp,
	})
	if code != http.StatusOK {
		t.Fatalf("verify email: %d %v", code, resp)
	}
	code, resp = c.do(http.MethodPost, "/v1/auth/resend-verification", "", "", map[string]string{"email": email})
	if code != http.StatusAccepted {
		t.Fatalf("resend after verify: %d %v", code, resp)
	}

	code, resp = c.do(http.MethodPost, "/v1/kyc/initiate", token, "", map[string]string{"id_type": "bvn"})
	if code != http.StatusForbidden {
		t.Fatalf("kyc before profile: %d %v", code, resp)
	}
	if got := mustString(t, resp["error"].(map[string]any), "code"); got != "PROFILE_INCOMPLETE" {
		t.Fatalf("profile gate code = %q", got)
	}

	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]any{
		"full_name": "E2E User", "phone": "08012345678", "country": "NG", "expected_salary_day": 25,
	})
	if code != http.StatusOK {
		t.Fatalf("profile update: %d %v", code, resp)
	}
	profile := resp["user"].(map[string]any)
	if got := mustString(t, profile, "phone"); got != "+2348012345678" {
		t.Fatalf("canonical phone = %q", got)
	}
	if got := mustString(t, profile, "country"); got != "NG" {
		t.Fatalf("country = %q", got)
	}
	if got := mustInt(t, profile, "expected_salary_day"); got != 25 {
		t.Fatalf("expected_salary_day = %d", got)
	}

	code, resp = c.do(http.MethodGet, "/v1/me", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("me: %d %v", code, resp)
	}
	if verified, _ := resp["user"].(map[string]any)["email_verified"].(bool); !verified {
		t.Fatal("email_verified is still false")
	}

	code, resp = c.do(http.MethodGet, "/v1/dashboard", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("dashboard: %d %v", code, resp)
	}
	dashboard := resp["dashboard"].(map[string]any)
	nextSalary := mustString(t, dashboard, "next_salary_date")
	nextSplit := mustString(t, dashboard, "next_split_date")
	if nextSalary == "" || nextSplit != nextSalary {
		t.Fatalf("dashboard dates = %q / %q", nextSalary, nextSplit)
	}

	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]any{
		"expected_salary_day": 0,
	})
	if code != http.StatusOK {
		t.Fatalf("clear expected day: %d %v", code, resp)
	}
	if _, present := resp["user"].(map[string]any)["expected_salary_day"]; present {
		t.Fatal("expected_salary_day present after clearing")
	}
	code, resp = c.do(http.MethodGet, "/v1/dashboard", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("dashboard after clear: %d %v", code, resp)
	}
	if _, present := resp["dashboard"].(map[string]any)["next_salary_date"]; present {
		t.Fatal("next_salary_date present after clearing expected day")
	}
	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]any{
		"expected_salary_day": 25,
	})
	if code != http.StatusOK {
		t.Fatalf("restore expected day: %d %v", code, resp)
	}

	code, resp = c.do(http.MethodGet, "/v1/kyc/status", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("kyc status: %d %v", code, resp)
	}
	if got := mustString(t, resp, "kyc_status"); got != store.KYCStatusNotStarted {
		t.Fatalf("kyc_status = %q", got)
	}
	if complete, _ := resp["profile_complete"].(bool); !complete {
		t.Fatal("profile_complete = false after profile update")
	}
	if supported, _ := resp["country_supported"].(bool); !supported {
		t.Fatal("country_supported = false for NG")
	}

	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]any{"country": "US"})
	if code != http.StatusOK {
		t.Fatalf("international profile: %d %v", code, resp)
	}
	code, resp = c.do(http.MethodPost, "/v1/kyc/initiate", token, "", map[string]string{"id_type": "bvn"})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("kyc unsupported country: %d %v", code, resp)
	}
	if got := mustString(t, resp["error"].(map[string]any), "code"); got != "country_not_supported" {
		t.Fatalf("country gate code = %q", got)
	}
	code, resp = c.do(http.MethodPatch, "/v1/users/profile", token, "", map[string]any{"country": "NG"})
	if code != http.StatusOK {
		t.Fatalf("restore NG profile: %d %v", code, resp)
	}

	// FR-04 order: liveness cannot start before the BVN/NIN identity check.
	code, resp = c.do(http.MethodPost, "/v1/kyc/initiate", token, "", map[string]string{"id_type": "bvn"})
	if code != http.StatusConflict {
		t.Fatalf("kyc initiate before identity check: %d %v", code, resp)
	}
	code, resp = c.do(http.MethodPost, "/v1/kyc/verify", token, "", map[string]string{
		"id_type": "bvn", "id_number": "22222222222",
	})
	if code != http.StatusAccepted {
		t.Fatalf("kyc verify: %d %v", code, resp)
	}
	if got := mustString(t, resp, "id_check_status"); got != "passed" {
		t.Fatalf("id_check_status = %q", got)
	}
	code, resp = c.do(http.MethodPost, "/v1/kyc/initiate", token, "", map[string]string{"id_type": "bvn"})
	if code != http.StatusCreated {
		t.Fatalf("kyc initiate: %d %v", code, resp)
	}
	widgetRef := mustString(t, resp, "widget_ref")

	// ID check only: still in progress, and the salary account stays locked.
	idBody := fmt.Sprintf(
		`{"id":"dojah-id-%d","event":"kyc.id_check","data":{"widget_ref":%q,"id_verified":true,"id_last4":"8901","status":"pending"}}`,
		suffix, widgetRef)
	if code, resp := c.dojahWebhook(idBody, dojahSign(cfg.Dojah.WebhookSecret, idBody)); code != http.StatusOK || resp["verified"] != false {
		t.Fatalf("id webhook: %d %v", code, resp)
	}
	code, resp = c.do(http.MethodGet, "/v1/me", token, "", nil)
	if got := mustString(t, resp["user"].(map[string]any), "kyc_status"); got != store.KYCStatusInProgress {
		t.Fatalf("kyc after id check = %q", got)
	}
	code, resp = c.do(http.MethodPost, "/v1/virtual-account", token, "", nil)
	if code != http.StatusForbidden {
		t.Fatalf("virtual account before liveness: %d %v", code, resp)
	}

	// Liveness-only payload must keep the already-passed ID check.
	liveBody := fmt.Sprintf(
		`{"id":"dojah-live-%d","event":"kyc.liveness","data":{"widget_ref":%q,"liveness_ok":true,"status":"verified"}}`,
		suffix, widgetRef)
	if code, resp := c.dojahWebhook(liveBody, dojahSign(cfg.Dojah.WebhookSecret, liveBody)); code != http.StatusOK || resp["verified"] != true {
		t.Fatalf("liveness webhook: %d %v", code, resp)
	}
	code, resp = c.do(http.MethodGet, "/v1/me", token, "", nil)
	if got := mustString(t, resp["user"].(map[string]any), "kyc_status"); got != store.KYCStatusApproved {
		t.Fatalf("kyc after liveness = %q", got)
	}

	code, resp = c.do(http.MethodPost, "/v1/virtual-account", token, "", nil)
	if code != http.StatusCreated && code != http.StatusOK {
		t.Fatalf("virtual account: %d %v", code, resp)
	}
	va := resp["virtual_account"].(map[string]any)
	if got := mustString(t, va, "account_number"); got != mock.accountNumber {
		t.Fatalf("account_number = %q", got)
	}

	code, resp = c.do(http.MethodPost, "/v1/beneficiaries", token, "", map[string]string{
		"name":           "Landlord",
		"category":       "rent",
		"narration":      "Monthly rent",
		"bank_code":      "058",
		"bank_name":      "GTBank",
		"account_number": "0123456789",
	})
	if code != http.StatusCreated {
		t.Fatalf("beneficiary: %d %v", code, resp)
	}
	beneficiary := resp["beneficiary"].(map[string]any)
	if got := mustString(t, beneficiary, "category"); got != store.BeneficiaryCategoryRent {
		t.Fatalf("beneficiary category = %q", got)
	}
	if got := mustString(t, beneficiary, "narration"); got != "Monthly rent" {
		t.Fatalf("beneficiary narration = %q", got)
	}

	code, resp = c.do(http.MethodPut, "/v1/split-rules", token, "", map[string]any{
		"rules": []map[string]any{
			{"name": "Rent", "destination": "transfer", "value_bps": 5000,
				"account_name": "Landlord", "account_number": "0123456789", "bank_code": "058"},
			{"name": "Savings", "destination": "save", "value_bps": 3000},
		},
	})
	if code != http.StatusOK {
		t.Fatalf("rules: %d %v", code, resp)
	}

	code, resp = c.do(http.MethodPost, "/v1/admin/auth/login", "", "", map[string]string{
		"email": adminEmail, "password": adminPass,
	})
	if code != http.StatusOK {
		t.Fatalf("admin login: %d %v", code, resp)
	}
	adminToken := mustString(t, resp["tokens"].(map[string]any), "access_token")

	code, resp = c.do(http.MethodPost, "/v1/admin/pay-ins", adminToken,
		fmt.Sprintf("e2e-payin-%d", suffix), map[string]any{
			"user_id": userID, "amount_kobo": salaryKobo,
		})
	if code != http.StatusCreated {
		t.Fatalf("pay-in: %d %v", code, resp)
	}
	payin := resp["payin"].(map[string]any)
	reference := mustString(t, payin, "reference")
	if !strings.HasPrefix(reference, "pspi-") {
		t.Fatalf("pay-in reference = %q", reference)
	}

	transferBaseline := mock.transferCalls.Load()
	body := fmt.Sprintf(
		`{"event":"charge.success","data":{"reference":%q,"amount":%d,"currency":"NGN","customer":{"customer_code":"CUS_e2e"}}}`,
		reference, salaryKobo)
	if code := c.webhook(body, sign(mock.secret, body)); code != http.StatusOK {
		t.Fatalf("charge webhook: %d", code)
	}
	if got := mock.verifyCalls.Load(); got != 1 {
		t.Fatalf("charge verified %d times, want 1", got)
	}

	code, resp = c.do(http.MethodGet, "/v1/splits/history", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("split history: %d %v", code, resp)
	}
	runs := resp["runs"].([]any)
	if len(runs) != 1 {
		t.Fatalf("split runs = %d, want 1", len(runs))
	}
	runID := mustString(t, runs[0].(map[string]any), "id")

	code, resp = c.do(http.MethodGet, "/v1/splits/history/"+runID, token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("split detail: %d %v", code, resp)
	}
	run := resp["run"].(map[string]any)
	if got := mustInt(t, run, "total_kobo"); got != salaryKobo {
		t.Fatalf("total_kobo = %d", got)
	}
	if got := mustInt(t, run, "allocated_kobo"); got != 80_000 {
		t.Fatalf("allocated_kobo = %d", got)
	}
	if got := mustInt(t, run, "remainder_kobo"); got != 20_000 {
		t.Fatalf("remainder_kobo = %d", got)
	}
	allocs := run["allocations"].([]any)
	if len(allocs) != 2 {
		t.Fatalf("allocations = %d, want 2", len(allocs))
	}
	kinds := map[string]int64{}
	for _, raw := range allocs {
		a := raw.(map[string]any)
		kinds[mustString(t, a, "destination")] = mustInt(t, a, "amount_kobo")
	}
	if kinds["transfer"] != 50_000 || kinds["save"] != 30_000 {
		t.Fatalf("allocations = %v", kinds)
	}

	code, resp = c.do(http.MethodGet, "/v1/balance", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("balance: %d %v", code, resp)
	}
	bal := resp["balance"].(map[string]any)
	if got := mustInt(t, bal, "wallet_kobo"); got != 20_000 {
		t.Fatalf("wallet_kobo = %d, want 20000 salary remainder", got)
	}
	if got := mustInt(t, bal, "savings_kobo"); got != 30_000 {
		t.Fatalf("savings_kobo = %d, want 30000", got)
	}
	if got := mustInt(t, bal, "total_kobo"); got != 50_000 {
		t.Fatalf("total_kobo = %d, want 50000", got)
	}

	deadline := time.Now().Add(30 * time.Second)
	var transfers []store.Transfer
	for time.Now().Before(deadline) {
		transfers, err = db.TransfersByRun(ctx, runID)
		if err != nil {
			t.Fatalf("transfers: %v", err)
		}
		if len(transfers) == 1 && transfers[0].Status == "succeeded" {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if len(transfers) != 1 {
		t.Fatalf("transfers = %d, want 1", len(transfers))
	}
	tr := transfers[0]
	if tr.Status != "succeeded" || tr.AmountKobo != 50_000 || tr.RecipientCode != "RCP_e2e" {
		t.Fatalf("transfer = %+v", tr)
	}
	if got := mock.transferCalls.Load() - transferBaseline; got != 1 {
		t.Fatalf("transfer sent %d times this run, want 1", got)
	}

	// The transfer outcome must reach the allocation, run and transactions.
	code, resp = c.do(http.MethodGet, "/v1/splits/history/"+runID, token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("split detail after transfer: %d %v", code, resp)
	}
	run = resp["run"].(map[string]any)
	if got := mustString(t, run, "status"); got != "successful" {
		t.Fatalf("run status after transfer = %q, want successful", got)
	}
	for _, raw := range run["allocations"].([]any) {
		a := raw.(map[string]any)
		if got := mustString(t, a, "status"); got != "success" {
			t.Fatalf("allocation %s status = %q, want success", mustString(t, a, "name"), got)
		}
	}
	code, resp = c.do(http.MethodGet, "/v1/transactions?limit=20", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("transactions: %d %v", code, resp)
	}
	txnTypes := map[string]int{}
	for _, raw := range resp["transactions"].([]any) {
		tx := raw.(map[string]any)
		txnTypes[mustString(t, tx, "type")]++
		if typ := mustString(t, tx, "type"); (typ == "transfer" || typ == "split") && mustString(t, tx, "status") != "success" {
			t.Fatalf("transaction %+v is not success", tx)
		}
	}
	if txnTypes["salary"] != 1 || txnTypes["transfer"] != 1 || txnTypes["split"] != 1 {
		t.Fatalf("transaction types = %v, want one salary, one transfer, one split", txnTypes)
	}

	// A provider retry must be a no-op: no second verify, salary or payout.
	if code := c.webhook(body, sign(mock.secret, body)); code != http.StatusOK {
		t.Fatalf("replayed webhook: %d", code)
	}
	if got := mock.verifyCalls.Load(); got != 1 {
		t.Fatalf("verify called %d times after replay, want 1", got)
	}
	if again, _ := db.TransfersByRun(ctx, runID); len(again) != 1 {
		t.Fatalf("transfers after replay = %d, want 1", len(again))
	}

	code, resp = c.do(http.MethodGet, "/v1/salary-payments", token, "", nil)
	if code != http.StatusOK {
		t.Fatalf("salary payments: %d %v", code, resp)
	}
	payments := resp["salary_payments"].([]any)
	if len(payments) != 1 {
		t.Fatalf("salary payments = %d, want 1", len(payments))
	}
	if got := mustInt(t, payments[0].(map[string]any), "amount_kobo"); got != salaryKobo {
		t.Fatalf("salary amount = %d", got)
	}
	if got := mustString(t, payments[0].(map[string]any), "status"); got != "split" {
		t.Fatalf("salary status = %q", got)
	}

	t.Logf("paystack E2E passed: ref=%s run=%s transfer=%s", reference, runID, tr.Reference)
}

type captureMailer struct {
	mu    sync.Mutex
	codes chan string
	sent  []string
}

var sixDigits = regexp.MustCompile(`\b[0-9]{6}\b`)

func newCaptureMailer() *captureMailer {
	return &captureMailer{codes: make(chan string, 8)}
}

func (m *captureMailer) Enabled() bool { return true }

func (m *captureMailer) Send(_ context.Context, to, subject, html string) error {
	m.mu.Lock()
	m.sent = append(m.sent, subject+" -> "+to)
	m.mu.Unlock()
	if strings.Contains(strings.ToLower(subject), "verify") {
		if code := sixDigits.FindString(html); code != "" {
			select {
			case m.codes <- code:
			default:
			}
		}
	}
	return nil
}

func (m *captureMailer) waitCode(t *testing.T) string {
	t.Helper()
	select {
	case code := <-m.codes:
		return code
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for verification email")
		return ""
	}
}

func dojahSign(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c client) dojahWebhook(body, signature string) (int, map[string]any) {
	c.t.Helper()
	req, err := http.NewRequest(http.MethodPost, c.base+"/v1/webhooks/dojah", strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-dojah-signature", signature)
	res, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		c.t.Fatalf("dojah webhook: %v", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if res.StatusCode != http.StatusOK {
		c.t.Logf("dojah webhook response %d: %s", res.StatusCode, strings.TrimSpace(string(raw)))
	}
	return res.StatusCode, out
}
