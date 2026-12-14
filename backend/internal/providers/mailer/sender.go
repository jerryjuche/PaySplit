package mailer

import "context"

// Sender is the transactional email capability used by the API and worker.
type Sender interface {
	Enabled() bool
	Send(ctx context.Context, to, subject, html string) error
}

var _ Sender = (*Client)(nil)
