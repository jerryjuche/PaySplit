// Package worker sends pending payouts to HePaid.
package worker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/providers/hepaid"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// Worker drains the transfer queue.
type Worker struct {
	db       *store.Store
	hepaid   *hepaid.Client
	log      *slog.Logger
	interval time.Duration
}

// New builds a worker.
func New(db *store.Store, client *hepaid.Client, log *slog.Logger) *Worker {
	return &Worker{db: db, hepaid: client, log: log, interval: 10 * time.Second}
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

	result, err := w.hepaid.CreateTransfer(ctx, hepaid.TransferInput{
		Reference:     claimed.Reference,
		AmountKobo:    claimed.AmountKobo,
		BankCode:      claimed.BankCode,
		AccountNumber: claimed.AccountNumber,
		AccountName:   claimed.AccountName,
		Narration:     "PaySplit payout",
	})
	if err != nil {
		w.handleFailure(ctx, claimed, err)
		return
	}

	if err := w.db.CompleteTransfer(ctx, claimed.ID, result.ID); err != nil {
		w.log.Error("complete transfer", "id", claimed.ID, "error", err)
		return
	}

	w.log.Info("transfer sent", "id", claimed.ID, "amount_kobo", claimed.AmountKobo)
}

func (w *Worker) handleFailure(ctx context.Context, t store.Transfer, sendErr error) {
	// The same reference may have been sent before. If the provider says the
	// reference is already used, the money most likely left. Do not refund.
	if hepaid.IsCode(sendErr, "idempotency_key_reused") || hepaid.IsCode(sendErr, "duplicate_reference") {
		if err := w.db.CompleteTransfer(ctx, t.ID, ""); err != nil {
			w.log.Error("close duplicate transfer", "id", t.ID, "error", err)
		}
		return
	}

	reason := sendErr.Error()
	if hepaid.IsCode(sendErr, "insufficient_balance") || hepaid.IsCode(sendErr, "transfers_not_available") {
		w.log.Error("transfer blocked by provider", "id", t.ID, "error", sendErr)
		if err := w.db.FailTransfer(ctx, t.ID, reason, 0); err != nil {
			w.log.Error("fail transfer", "id", t.ID, "error", err)
		}
		return
	}

	if t.Attempts >= 3 {
		if err := w.db.FailTransfer(ctx, t.ID, reason, 0); err != nil {
			w.log.Error("fail transfer", "id", t.ID, "error", err)
		}
		return
	}

	backoff := time.Duration(t.Attempts) * 30 * time.Second
	if err := w.db.FailTransfer(ctx, t.ID, reason, backoff); err != nil {
		w.log.Error("retry transfer", "id", t.ID, "error", err)
	}
}
