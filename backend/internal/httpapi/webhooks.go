package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/providers/hepaid"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// flexInt64 reads an int64 from a JSON number or a string of digits.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(raw []byte) error {
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(n)
	return nil
}

type hepaidEvent struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Event string `json:"event"`
	Data  struct {
		ID             string    `json:"id"`
		Reference      string    `json:"reference"`
		Amount         flexInt64 `json:"amount"`
		Status         string    `json:"status"`
		FailureReason  string    `json:"failure_reason"`
		SenderName     string    `json:"sender_name"`
		AccountNumber  string    `json:"account_number"`
		VirtualAccount struct {
			AccountNumber string `json:"account_number"`
		} `json:"virtual_account"`
		Customer struct {
			Reference string `json:"reference"`
		} `json:"customer"`
	} `json:"data"`
}

func (e hepaidEvent) eventType() string {
	if e.Type != "" {
		return e.Type
	}
	return e.Event
}

func (a *API) hepaidWebhook(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Cannot read the body.")
		return
	}

	if a.cfg.HePaid.WebhookSecret == "" {
		if a.cfg.IsProduction() {
			a.log.Error("hepaid webhook rejected: HEPAID_WEBHOOK_SECRET is empty")
			writeError(w, http.StatusServiceUnavailable, "webhook_unconfigured", "The webhook secret is not set.")
			return
		}
		a.log.Warn("hepaid webhook signature not checked: HEPAID_WEBHOOK_SECRET is empty")
	} else if err := hepaid.VerifyWebhook(a.cfg.HePaid.WebhookSecret, r.Header, body, time.Now()); err != nil {
		a.log.Warn("hepaid webhook signature rejected", "error", err)
		writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
		return
	}

	var event hepaidEvent
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The body is not JSON.")
		return
	}

	eventID := firstNonEmpty(
		r.Header.Get("HePaid-Event-Id"),
		event.ID,
		event.Data.ID,
		event.Data.Reference,
	)
	if eventID == "" {
		eventID = hashBody(body)
	}

	fresh, err := a.db.BeginWebhook(r.Context(), "hepaid", eventID, body)
	if err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		return
	}

	if err := a.handleHePaidEvent(r, event); err != nil {
		a.log.Error("hepaid event failed", "id", eventID, "type", event.eventType(), "error", err)
		writeError(w, http.StatusInternalServerError, "event_failed", "The event could not be processed.")
		return
	}

	if err := a.db.MarkWebhookProcessed(r.Context(), "hepaid", eventID); err != nil {
		a.log.Error("mark webhook processed", "id", eventID, "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

func (a *API) handleHePaidEvent(r *http.Request, event hepaidEvent) error {
	switch event.eventType() {
	case "virtual_account.credited", "virtual_account.credit", "payment.received":
		return a.handleSalaryCredit(r, event)
	case "transfer.succeeded", "transfer.failed", "transfer.reversed":
		reference := firstNonEmpty(event.Data.Reference, event.Data.ID)
		return a.db.SettleTransferByRef(r.Context(), reference, transferStatus(event.eventType()), event.Data.FailureReason)
	default:
		a.log.Info("hepaid event ignored", "type", event.eventType())
		return nil
	}
}

func (a *API) handleSalaryCredit(r *http.Request, event hepaidEvent) error {
	number := firstNonEmpty(event.Data.VirtualAccount.AccountNumber, event.Data.AccountNumber)
	if number == "" {
		return errors.New("webhook: no virtual account number")
	}

	va, err := a.db.VirtualAccountByNumber(r.Context(), "hepaid", number)
	if errors.Is(err, store.ErrNotFound) {
		return errors.New("webhook: unknown virtual account " + number)
	}
	if err != nil {
		return err
	}

	amount := int64(event.Data.Amount)
	if amount <= 0 {
		return errors.New("webhook: amount must be positive")
	}

	reference := firstNonEmpty(event.Data.Reference, event.Data.ID, event.ID)
	if reference == "" {
		return errors.New("webhook: no payment reference")
	}

	run, err := a.db.ProcessSalary(r.Context(), store.SalaryInput{
		UserID:           va.UserID,
		VirtualAccountID: va.ID,
		Provider:         "hepaid",
		ProviderRef:      reference,
		AmountKobo:       amount,
		SenderName:       event.Data.SenderName,
	})
	if errors.Is(err, store.ErrDuplicate) {
		a.log.Info("salary already processed", "reference", reference)
		return nil
	}
	if err != nil {
		return err
	}

	a.log.Info("salary split", "run", run.ID, "amount_kobo", run.TotalKobo, "allocations", len(run.Allocations))

	if a.mail != nil && a.mail.Enabled() {
		if user, err := a.db.UserByID(r.Context(), va.UserID); err == nil {
			ctx := contextWithoutCancel(r)
			go func() {
				_ = a.mail.Send(ctx, user.Email, "Your salary was split",
					"<p>Hi "+user.FullName+",</p><p>Your salary of "+formatNaira(run.TotalKobo)+" was split into "+
						strconv.Itoa(len(run.Allocations))+" destinations.</p>")
			}()
		}
	}

	return nil
}

func transferStatus(eventType string) string {
	switch eventType {
	case "transfer.succeeded":
		return "succeeded"
	case "transfer.reversed":
		return "reversed"
	default:
		return "failed"
	}
}

// dojahWebhook only verifies and records. The KYC flow uses direct API calls.
func (a *API) dojahWebhook(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Cannot read the body.")
		return
	}

	secret := a.cfg.Dojah.WebhookSecret
	if secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		if !strings.EqualFold(hex.EncodeToString(mac.Sum(nil)), r.Header.Get("x-dojah-signature")) {
			writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
			return
		}
	}

	var event struct {
		ID    string `json:"id"`
		Event string `json:"event"`
	}
	_ = json.Unmarshal(body, &event)

	eventID := firstNonEmpty(event.ID, event.Event, hashBody(body))
	if _, err := a.db.BeginWebhook(r.Context(), "dojah", eventID, body); err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	_ = a.db.MarkWebhookProcessed(r.Context(), "dojah", eventID)

	writeJSON(w, http.StatusOK, map[string]string{"status": "received"})
}

func hashBody(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// paystackWebhook handles Paystack events.
func (a *API) paystackWebhook(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Cannot read the body.")
		return
	}

	secret := a.cfg.Paystack.SecretKey
	if secret == "" {
		if a.cfg.IsProduction() {
			writeError(w, http.StatusServiceUnavailable, "webhook_unconfigured", "The Paystack secret key is not set.")
			return
		}
	} else {
		if !paystack.VerifyWebhookSignature(secret, string(body), r.Header.Get("x-paystack-signature")) {
			writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
			return
		}
	}

	type paystackEvent struct {
		Event string `json:"event"`
		Data  struct {
			ID        int64  `json:"id"`
			Reference string `json:"reference"`
			Amount    int64  `json:"amount"`
			Channel   string `json:"channel"`
			Customer  struct {
				CustomerCode string `json:"customer_code"`
			} `json:"customer"`
		} `json:"data"`
	}

	var event paystackEvent
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The body is not JSON.")
		return
	}

	eventID := firstNonEmpty(event.Data.Reference, fmt.Sprintf("%d", event.Data.ID))
	if eventID == "" {
		eventID = hashBody(body)
	}

	fresh, err := a.db.BeginWebhook(r.Context(), "paystack", eventID, body)
	if err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		return
	}

	if err := a.handlePaystackEvent(r, event); err != nil {
		a.log.Error("paystack event failed", "id", eventID, "type", event.Event, "error", err)
		writeError(w, http.StatusInternalServerError, "event_failed", "The event could not be processed.")
		return
	}

	if err := a.db.MarkWebhookProcessed(r.Context(), "paystack", eventID); err != nil {
		a.log.Error("mark webhook processed", "id", eventID, "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

func (a *API) handlePaystackEvent(r *http.Request, event struct {
	Event string `json:"event"`
	Data  struct {
		ID        int64  `json:"id"`
		Reference string `json:"reference"`
		Amount    int64  `json:"amount"`
		Channel   string `json:"channel"`
		Customer  struct {
			CustomerCode string `json:"customer_code"`
		} `json:"customer"`
	} `json:"data"`
}) error {
	switch event.Event {
	case "charge.success":
		if event.Data.Channel == "dedicated_nuban" {
			return a.handlePaystackSalaryCredit(r, event)
		}
		return nil
	case "transfer.success", "transfer.failed", "transfer.reversed":
		status := "succeeded"
		if event.Event == "transfer.failed" {
			status = "failed"
		} else if event.Event == "transfer.reversed" {
			status = "reversed"
		}
		return a.db.SettleTransferByRef(r.Context(), event.Data.Reference, status, "")
	default:
		a.log.Info("paystack event ignored", "type", event.Event)
		return nil
	}
}

func (a *API) handlePaystackSalaryCredit(r *http.Request, event struct {
	Event string `json:"event"`
	Data  struct {
		ID        int64  `json:"id"`
		Reference string `json:"reference"`
		Amount    int64  `json:"amount"`
		Channel   string `json:"channel"`
		Customer  struct {
			CustomerCode string `json:"customer_code"`
		} `json:"customer"`
	} `json:"data"`
}) error {
	if event.Data.Amount <= 0 {
		return errors.New("webhook: amount must be positive")
	}
	if event.Data.Customer.CustomerCode == "" {
		return errors.New("webhook: no customer code")
	}

	// Find user by customer code (stored in virtual_accounts)
	va, err := a.db.VirtualAccountByCustomerCode(r.Context(), "paystack", event.Data.Customer.CustomerCode)
	if errors.Is(err, store.ErrNotFound) {
		return errors.New("webhook: unknown customer " + event.Data.Customer.CustomerCode)
	}
	if err != nil {
		return err
	}

	run, err := a.db.ProcessSalary(r.Context(), store.SalaryInput{
		UserID:           va.UserID,
		VirtualAccountID: va.ID,
		Provider:         "paystack",
		ProviderRef:      event.Data.Reference,
		AmountKobo:       event.Data.Amount,
		SenderName:       "Paystack customer",
	})
	if errors.Is(err, store.ErrDuplicate) {
		a.log.Info("salary already processed", "reference", event.Data.Reference)
		return nil
	}
	if err != nil {
		return err
	}

	a.log.Info("salary split", "run", run.ID, "amount_kobo", run.TotalKobo, "allocations", len(run.Allocations))
	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

func formatNaira(kobo int64) string {
	return fmt.Sprintf("NGN %d.%02d", kobo/100, kobo%100)
}
