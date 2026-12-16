package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/monnify"
	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// paystackEvent is the subset of a Paystack event the service acts on.
type paystackEvent struct {
	Event string `json:"event"`
	Data  struct {
		ID        int64  `json:"id"`
		Reference string `json:"reference"`
		Amount    int64  `json:"amount"`
		Currency  string `json:"currency"`
		Channel   string `json:"channel"`
		Status    string `json:"status"`
		Customer  struct {
			CustomerCode string `json:"customer_code"`
		} `json:"customer"`
		Authorization struct {
			ReceiverBankAccountNumber string `json:"receiver_bank_account_number"`
			AuthorizationCode         string `json:"authorization_code"`
		} `json:"authorization"`
	} `json:"data"`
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
	} else if !paystack.VerifyWebhookSignature(secret, string(body), r.Header.Get("x-paystack-signature")) {
		writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
		return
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

// monnifyEvent is the subset of a Monnify webhook the service acts on.
type monnifyEvent struct {
	EventType string `json:"eventType"`
	EventData struct {
		Product struct {
			Type      string `json:"type"`
			Reference string `json:"reference"`
		} `json:"product"`
		TransactionReference     string         `json:"transactionReference"`
		PaymentReference         string         `json:"paymentReference"`
		AmountPaid               monnify.Amount `json:"amountPaid"`
		Currency                 string         `json:"currency"`
		PaymentStatus            string         `json:"paymentStatus"`
		PaymentDescription       string         `json:"paymentDescription"`
		PaymentSourceInformation struct {
			BankCode      string `json:"bankCode"`
			AccountNumber string `json:"accountNumber"`
			AccountName   string `json:"accountName"`
		} `json:"paymentSourceInformation"`
		DestinationAccountInformation struct {
			BankName      string `json:"bankName"`
			BankCode      string `json:"bankCode"`
			AccountNumber string `json:"accountNumber"`
		} `json:"destinationAccountInformation"`
		AccountDetails struct {
			AccountNumber string `json:"accountNumber"`
			AccountName   string `json:"accountName"`
			BankCode      string `json:"bankCode"`
		} `json:"accountDetails"`
		Customer struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"customer"`
	} `json:"eventData"`
}

// monnifyWebhook handles Monnify events for reserved-account salary credits.
func (a *API) monnifyWebhook(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusServiceUnavailable, "database_unconfigured", "DATABASE_URL is not set.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "Cannot read the body.")
		return
	}

	secret := a.cfg.Monnify.SecretKey
	signature := r.Header.Get("monnify-signature")
	if a.cfg.IsProduction() {
		if secret == "" {
			writeError(w, http.StatusServiceUnavailable, "webhook_unconfigured", "The Monnify secret key is not set.")
			return
		}
		if !monnify.VerifyWebhookSignature(secret, string(body), signature) {
			writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
			return
		}
	} else if signature != "" && secret != "" && !monnify.VerifyWebhookSignature(secret, string(body), signature) {
		writeError(w, http.StatusUnauthorized, "bad_signature", "Signature check failed.")
		return
	}
	// Monnify sends no signature header in sandbox. Source safety still comes
	// from VerifyTransaction before any money is credited.

	var event monnifyEvent
	if err := json.Unmarshal(body, &event); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "The body is not JSON.")
		return
	}

	eventID := firstNonEmpty(event.EventData.TransactionReference, event.EventData.PaymentReference)
	if eventID == "" {
		eventID = hashBody(body)
	}

	fresh, err := a.db.BeginWebhook(r.Context(), "monnify", eventID, body)
	if err != nil {
		a.fail(w, "record webhook", err)
		return
	}
	if !fresh {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate_ignored"})
		return
	}

	if err := a.handleMonnifyEvent(r, event); err != nil {
		a.log.Error("monnify event failed", "id", eventID, "type", event.EventType, "error", err)
		writeError(w, http.StatusInternalServerError, "event_failed", "The event could not be processed.")
		return
	}

	if err := a.db.MarkWebhookProcessed(r.Context(), "monnify", eventID); err != nil {
		a.log.Error("mark webhook processed", "id", eventID, "error", err)
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

func (a *API) handleMonnifyEvent(r *http.Request, event monnifyEvent) error {
	switch event.EventType {
	case "SUCCESSFUL_TRANSACTION":
		return a.handleMonnifyCharge(r, event)
	default:
		a.log.Info("monnify event ignored", "type", event.EventType)
		return nil
	}
}

func (a *API) handleMonnifyCharge(r *http.Request, event monnifyEvent) error {
	ref := firstNonEmpty(event.EventData.TransactionReference, event.EventData.PaymentReference)
	if ref == "" {
		return errors.New("webhook: no reference")
	}
	if a.monnify == nil || !a.monnify.Configured() {
		return errors.New("webhook: monnify client is not configured")
	}

	// Never credit from the webhook body alone. Verify with Monnify first.
	verified, err := a.monnify.VerifyTransaction(r.Context(), ref)
	if err != nil {
		return err
	}
	status := strings.ToUpper(strings.TrimSpace(verified.Status))
	if status != "PAID" && status != "OVERPAID" {
		a.log.Info("monnify charge not successful", "reference", ref, "status", verified.Status)
		return nil
	}
	if verified.AmountKobo <= 0 {
		return errors.New("webhook: verified amount must be positive")
	}
	if raw := strings.TrimSpace(string(event.EventData.AmountPaid)); raw != "" {
		eventAmount, err := monnify.ParseAmountKobo(raw)
		if err != nil {
			return fmt.Errorf("webhook: %w", err)
		}
		if eventAmount > 0 && eventAmount != verified.AmountKobo {
			return fmt.Errorf("webhook: amount mismatch %d != %d", eventAmount, verified.AmountKobo)
		}
	}
	if verified.Currency != "" && !strings.EqualFold(verified.Currency, "NGN") {
		return fmt.Errorf("webhook: unsupported currency %q", verified.Currency)
	}

	// Salary credit to a reserved account. Prefer the account reference
	// (eventData.product.reference), then the destination account number.
	var va store.VirtualAccount
	accountRef := strings.TrimSpace(event.EventData.Product.Reference)
	if accountRef != "" {
		va, err = a.db.VirtualAccountByCustomerCode(r.Context(), "monnify", accountRef)
	} else {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		number := firstNonEmpty(
			event.EventData.DestinationAccountInformation.AccountNumber,
			event.EventData.AccountDetails.AccountNumber,
		)
		if number != "" {
			va, err = a.db.VirtualAccountByNumber(r.Context(), "monnify", number)
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		a.log.Info("monnify charge for unknown account", "reference", ref)
		return nil
	}
	if err != nil {
		return err
	}

	paymentRef := firstNonEmpty(event.EventData.TransactionReference, verified.Reference, ref)
	sender := firstNonEmpty(
		event.EventData.PaymentSourceInformation.AccountName,
		event.EventData.Customer.Name,
		"Monnify customer",
	)
	return a.processSalary(r, va.UserID, va.ID, "monnify", paymentRef, verified.AmountKobo, sender)
}

func (a *API) handlePaystackEvent(r *http.Request, event paystackEvent) error {
	switch event.Event {
	case "charge.success":
		return a.handlePaystackCharge(r, event)
	case "transfer.success", "transfer.failed", "transfer.reversed":
		status := "succeeded"
		if event.Event == "transfer.failed" {
			status = "failed"
		} else if event.Event == "transfer.reversed" {
			status = "reversed"
		}
		if err := a.db.SettleTransferByRef(r.Context(), event.Data.Reference, status, ""); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				a.log.Info("transfer webhook for unknown reference", "reference", event.Data.Reference)
				return nil
			}
			return err
		}
		return nil
	default:
		a.log.Info("paystack event ignored", "type", event.Event)
		return nil
	}
}

func (a *API) handlePaystackCharge(r *http.Request, event paystackEvent) error {
	if event.Data.Reference == "" {
		return errors.New("webhook: no reference")
	}
	if a.paystack == nil {
		return errors.New("webhook: paystack client is not configured")
	}
	if !a.paystack.LiveMoneyAllowed() {
		a.log.Warn("live paystack charge ignored: live money is disabled", "reference", event.Data.Reference)
		return nil
	}

	// Never credit from the webhook body alone. Verify with Paystack first.
	verified, err := a.paystack.VerifyTransaction(r.Context(), paystack.VerifyTransactionInput{
		Reference: event.Data.Reference,
	})
	if err != nil {
		return err
	}
	if !strings.EqualFold(verified.Status, "success") {
		a.log.Info("charge not successful", "reference", event.Data.Reference, "status", verified.Status)
		return nil
	}
	if verified.Amount <= 0 {
		return errors.New("webhook: verified amount must be positive")
	}
	if event.Data.Amount > 0 && event.Data.Amount != verified.Amount {
		return fmt.Errorf("webhook: amount mismatch %d != %d", event.Data.Amount, verified.Amount)
	}
	if verified.Currency != "" && !strings.EqualFold(verified.Currency, "NGN") {
		return fmt.Errorf("webhook: unsupported currency %q", verified.Currency)
	}

	// Admin test pay-in: our reference was attached to the checkout.
	intent, err := a.db.PayinIntentByReference(r.Context(), event.Data.Reference)
	if err == nil {
		if intent.AmountKobo != verified.Amount {
			return fmt.Errorf("webhook: payin amount mismatch %d != %d", intent.AmountKobo, verified.Amount)
		}
		// ProcessSalary is idempotent on the reference, so process before
		// marking paid. A crash between the two heals on the next retry.
		if err := a.processSalary(r, intent.UserID, "", "paystack", event.Data.Reference, verified.Amount, "Paystack checkout"); err != nil {
			return err
		}
		return a.db.MarkPayinIntentPaid(r.Context(), intent.ID)
	}
	if !errors.Is(err, store.ErrNotFound) {
		return err
	}

	// Salary credit to a dedicated account.
	var va store.VirtualAccount
	code := strings.TrimSpace(event.Data.Customer.CustomerCode)
	if code != "" {
		va, err = a.db.VirtualAccountByCustomerCode(r.Context(), "paystack", code)
	} else {
		err = store.ErrNotFound
	}
	if errors.Is(err, store.ErrNotFound) {
		if number := strings.TrimSpace(event.Data.Authorization.ReceiverBankAccountNumber); number != "" {
			va, err = a.db.VirtualAccountByNumber(r.Context(), "paystack", number)
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		a.log.Info("paystack charge for unknown account", "reference", event.Data.Reference)
		return nil
	}
	if err != nil {
		return err
	}

	return a.processSalary(r, va.UserID, va.ID, "paystack", event.Data.Reference, verified.Amount, "Paystack customer")
}

func (a *API) processSalary(r *http.Request, userID, virtualAccountID, provider, reference string, amount int64, sender string) error {
	run, err := a.db.ProcessSalary(r.Context(), store.SalaryInput{
		UserID:           userID,
		VirtualAccountID: virtualAccountID,
		Provider:         provider,
		ProviderRef:      reference,
		AmountKobo:       amount,
		SenderName:       sender,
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
		if user, err := a.db.UserByID(r.Context(), userID); err == nil {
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

func hashBody(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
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
