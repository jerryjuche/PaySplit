package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// events streams live updates to the signed-in customer over SSE.
func (a *API) events(w http.ResponseWriter, r *http.Request) {
	a.serveEvents(w, r, userIDFrom(r), "user")
}

// adminEvents streams live updates to signed-in admins over SSE.
func (a *API) adminEvents(w http.ResponseWriter, r *http.Request) {
	a.serveEvents(w, r, userIDFrom(r), "admin")
}

// serveEvents keeps one long-lived HTTP response open and pushes new rows
// from live_events. The client sends last_event_id to replay missed events.
func (a *API) serveEvents(w http.ResponseWriter, r *http.Request, userID, audience string) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "stream_unsupported", "Live updates are not supported here.")
		return
	}

	var after int64
	raw := firstNonEmpty(r.URL.Query().Get("last_event_id"), r.Header.Get("Last-Event-ID"))
	if raw != "" {
		if n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && n > 0 {
			after = n
		}
	} else if latest, err := a.db.LatestEventID(r.Context(), userID, audience); err == nil {
		// A fresh connection starts at the newest event, not old history.
		after = latest
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	poll := time.NewTicker(750 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	life := time.NewTimer(20 * time.Minute)
	defer life.Stop()
	prune := time.NewTicker(10 * time.Minute)
	defer prune.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-life.C:
			return
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-prune.C:
			if err := a.db.PruneLiveEvents(r.Context()); err != nil {
				a.log.Warn("prune live events", "error", err)
			}
		case <-poll.C:
			events, err := a.db.EventsAfter(r.Context(), userID, audience, after, 50)
			if err != nil {
				if r.Context().Err() != nil || errors.Is(err, context.Canceled) {
					return
				}
				a.log.Warn("read live events", "error", err)
				continue
			}
			for _, ev := range events {
				after = ev.ID
				body, err := json.Marshal(ev)
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.ID, ev.Type, body); err != nil {
					return
				}
			}
			if len(events) > 0 {
				flusher.Flush()
			}
		}
	}
}

// publish sends a live event and logs a failure without failing the request.
func (a *API) publish(ctx context.Context, userID, audience, typ string, payload map[string]any) {
	if a.db == nil {
		return
	}
	if err := a.db.PublishEvent(ctx, userID, audience, typ, payload); err != nil {
		a.log.Warn("publish live event", "type", typ, "error", err)
	}
}

// publishKYC sends the current KYC status to the user and to admins.
func (a *API) publishKYC(ctx context.Context, userID string, payload map[string]any) {
	status := map[string]any{
		"kyc_status":      payload["kyc_status"],
		"id_check_status": payload["id_check_status"],
		"liveness_status": payload["liveness_status"],
		"next_step":       payload["next_step"],
	}
	a.publish(ctx, userID, "user", "kyc.updated", status)
	a.publish(ctx, userID, "admin", "admin.updated", map[string]any{
		"reason": "kyc_updated", "user_id": userID, "kyc_status": status["kyc_status"],
	})
}
