// Package worker sends pending payouts to Paystack.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/adapters/paystack"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// Worker drains the transfer queue.
type Worker struct {
	db       *store.Store
	paystack *paystack.Client
	log      *slog.Logger
	interval time.Duration
}

// New builds a worker.
func New(db *store.Store, client *paystack.Client, log *slog.Logger) *Worker {
	return &Worker{db: db, paystack: client, log: log, interval: 10 * time.Second}
}

// Run blocks until the context ends.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.drain(ctx)
		}
	}
}

func (w *Worker) drain(ctx context.Context) {
	// Re-verify transfers whose webhook never arrived.
	if stale, err := w.db.ProcessingTransfers(ctx, 2*time.Minute, 5); err != nil {
		w.log.Error("load processing transfers", "error", err)
	} else {
		for _, t := range stale {
			if ctx.Err() != nil {
				return
			}
			w.settleIfKnown(ctx, t)
		}
	}

	for {
		transfers, err := w.db.PendingTransfers(ctx, 5)
		if err != nil {
			w.log.Error("load pending transfers", "error", err)
			return
		}
		if len(transfers) == 0 {
			return
		}

		for _, t := range transfers {
			if ctx.Err() != nil {
				return
			}
			w.send(ctx, t)
		}
	}
}

func (w *Worker) send(ctx context.Context, t store.Transfer) {
	claimed, err := w.db.ClaimTransfer(ctx, t.ID)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			w.log.Error("claim transfer", "id", t.ID, "error", err)
		}
		return
	}

	if strings.TrimSpace(claimed.RecipientCode) == "" {
		w.fail(ctx, claimed, "missing Paystack recipient code")
		return
	}

	result, err := w.paystack.CreateTransfer(ctx, paystack.TransferInput{
		Reference:     claimed.Reference,
		AmountKobo:    claimed.AmountKobo,
		RecipientCode: claimed.RecipientCode,
	})
	if err != nil {
		// The request may have reached Paystack before the connection broke.
		// Verify the reference before retrying so the beneficiary is paid once.
		if _, ok := w.settleIfKnown(ctx, claimed); ok {
			return
		}
		w.handleFailure(ctx, claimed, err)
		return
	}

	switch normalizePaystackStatus(result.Status) {
	case "succeeded":
		if err := w.db.CompleteTransfer(ctx, claimed.ID, result.Reference); err != nil {
			w.log.Error("complete transfer", "id", claimed.ID, "error", err)
			return
		}
		w.log.Info("transfer sent", "id", claimed.ID, "amount_kobo", claimed.AmountKobo)
	case "processing":
		// Paystack owns it now. The webhook or a later verify settles it.
		w.log.Info("transfer pending", "id", claimed.ID, "amount_kobo", claimed.AmountKobo)
	case "failed", "reversed":
		w.fail(ctx, claimed, "paystack: "+result.Status)
	default:
		if settled, _ := w.settleIfKnown(ctx, claimed); !settled {
			w.handleFailure(ctx, claimed, errors.New("paystack: unknown transfer status "+result.Status))
		}
	}
}

// settleIfKnown checks a reference with Paystack and settles the transfer when
// the provider already has a terminal answer.
func (w *Worker) settleIfKnown(ctx context.Context, t store.Transfer) (bool, bool) {
	verified, err := w.paystack.VerifyTransfer(ctx, t.Reference)
	if err != nil {
		return false, false
	}
	switch normalizePaystackStatus(verified.Status) {
	case "succeeded":
		if err := w.db.CompleteTransfer(ctx, t.ID, ""); err != nil {
			w.log.Error("complete verified transfer", "id", t.ID, "error", err)
		}
		return true, true
	case "failed", "reversed":
		w.fail(ctx, t, "paystack: "+verified.Status)
		return true, true
	case "processing":
		// Paystack owns it now. The webhook or a later verify settles it.
		_ = w.db.TouchTransfer(ctx, t.ID)
		return true, false
	default:
		return false, false
	}
}

func (w *Worker) handleFailure(ctx context.Context, t store.Transfer, sendErr error) {
	reason := sendErr.Error()
	lower := strings.ToLower(reason)

	if paystack.IsCode(sendErr, "insufficient_balance") || paystack.IsCode(sendErr, "transfer_unavailable") ||
		strings.Contains(lower, "insufficient") || strings.Contains(lower, "transfer_unavailable") {
		w.log.Error("transfer blocked by provider", "id", t.ID, "error", sendErr)
		w.fail(ctx, t, reason)
		return
	}

	// A duplicate reference means the provider may already have the money.
	if strings.Contains(lower, "duplicate") || strings.Contains(lower, "already") {
		if settled, _ := w.settleIfKnown(ctx, t); settled {
			return
		}
	}

	if t.Attempts >= 3 {
		w.fail(ctx, t, reason)
		return
	}

	backoff := time.Duration(t.Attempts) * 30 * time.Second
	if err := w.db.FailTransfer(ctx, t.ID, reason, backoff); err != nil {
		w.log.Error("retry transfer", "id", t.ID, "error", err)
	}
}

func (w *Worker) fail(ctx context.Context, t store.Transfer, reason string) {
	if err := w.db.FailTransfer(ctx, t.ID, reason, 0); err != nil {
		w.log.Error("fail transfer", "id", t.ID, "error", err)
	}
}

func normalizePaystackStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success", "successful", "processed":
		return "succeeded"
	case "failed", "reversed":
		return strings.ToLower(strings.TrimSpace(status))
	case "pending", "queued", "processing", "ongoing", "otp":
		return "processing"
	default:
		return ""
	}
}
