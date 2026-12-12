package hepaid

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Signature errors.
var (
	ErrNoSignature    = errors.New("hepaid: missing HePaid-Signature header")
	ErrBadSignature   = errors.New("hepaid: invalid signature")
	ErrStaleSignature = errors.New("hepaid: signature is outside the 5 minute window")
)

// VerifyWebhook checks HePaid-Signature: t=<unix>,v1=<hex hmac of "t.body">.
func VerifyWebhook(secret string, header http.Header, body []byte, now time.Time) error {
	if secret == "" {
		return errors.New("hepaid: no webhook secret configured")
	}

	raw := header.Get("HePaid-Signature")
	if raw == "" {
		raw = header.Get("X-HePaid-Signature")
	}
	if raw == "" {
		return ErrNoSignature
	}

	var timestamp string
	var provided []string
	for _, part := range strings.Split(raw, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			timestamp = value
		case "v1":
			provided = append(provided, value)
		}
	}

	if timestamp == "" || len(provided) == 0 {
		return ErrBadSignature
	}

	sec, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrBadSignature
	}
	if diff := now.Sub(time.Unix(sec, 0)); diff > 5*time.Minute || diff < -5*time.Minute {
		return ErrStaleSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))

	for _, got := range provided {
		if hmac.Equal([]byte(expected), []byte(got)) {
			return nil
		}
	}

	return ErrBadSignature
}
