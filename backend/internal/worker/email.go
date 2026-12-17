// Package worker also delivers transactional email from the durable outbox.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jerryjuche/paysplit/backend/internal/providers/mailer"
	"github.com/jerryjuche/paysplit/backend/internal/store"
)

// EmailWorker drains email_outbox.
type EmailWorker struct {
	db          *store.Store
	mail        mailer.Sender
	log         *slog.Logger
	interval    time.Duration
	lastSummary time.Time
}

// NewEmail builds the email delivery worker.
func NewEmail(db *store.Store, mail mailer.Sender, log *slog.Logger) *EmailWorker {
	return &EmailWorker{db: db, mail: mail, log: log, interval: 5 * time.Second}
}

// Run blocks until the context ends.
func (w *EmailWorker) Run(ctx context.Context) {
	w.log.Info("email worker started", "interval", w.interval)
	if w.mail == nil || !w.mail.Enabled() {
		w.log.Warn("email worker disabled: EMAIL_API_TOKEN or EMAIL_FROM is missing")
	}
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

func (w *EmailWorker) drain(ctx context.Context) {
	if w.mail == nil || !w.mail.Enabled() {
		return
	}
	// Queue the previous month's split summary once every six hours.
	if w.lastSummary.IsZero() || time.Since(w.lastSummary) >= 6*time.Hour {
		w.lastSummary = time.Now()
		if n, err := w.db.SendMonthlySplitSummaries(ctx, time.Now()); err != nil {
			w.log.Error("queue monthly split summaries", "error", err)
		} else if n > 0 {
			w.log.Info("queued monthly split summaries", "count", n)
		}
	}
	emails, err := w.db.ClaimEmails(ctx, 10)
	if err != nil {
		w.log.Error("claim email outbox", "error", err)
		return
	}
	for _, m := range emails {
		if ctx.Err() != nil {
			return
		}
		sendCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := w.mail.Send(sendCtx, m.To, m.Subject, m.HTML)
		cancel()
		if err != nil {
			w.log.Warn("send email", "id", m.ID, "error", err)
			if markErr := w.db.MarkEmailFailed(ctx, m.ID, m.Attempts, err.Error(), backoff(m.Attempts)); markErr != nil {
				w.log.Error("mark email failed", "id", m.ID, "error", markErr)
			}
			continue
		}
		if err := w.db.MarkEmailSent(ctx, m.ID); err != nil {
			w.log.Error("mark email sent", "id", m.ID, "error", err)
		}
	}
}

func backoff(attempts int) time.Duration {
	steps := attempts
	if steps > 6 {
		steps = 6
	}
	return time.Duration(1<<steps) * 30 * time.Second
}
