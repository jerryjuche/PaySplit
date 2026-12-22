// Package mailer sends email over the ZeptoMail HTTPS API.
// SMTP is not used because Render blocks the usual SMTP ports.
package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const defaultEndpoint = "https://api.zeptomail.com/v1.1/email"

// Client sends one HTML email at a time.
type Client struct {
	endpoint string
	token    string
	from     string
	fromName string
	http     *http.Client
}

// New builds a client. An empty token disables sending (logged, no error).
func New(token, from, fromName string) *Client {
	return &Client{
		endpoint: defaultEndpoint,
		token:    token,
		from:     from,
		fromName: fromName,
		http:     &http.Client{Timeout: 20 * time.Second},
	}
}

// Enabled reports if the client can send.
func (c *Client) Enabled() bool { return c.token != "" && c.from != "" }

type address struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
}

type payload struct {
	From address `json:"from"`
	To   []struct {
		EmailAddress address `json:"email_address"`
	} `json:"to"`
	Subject  string `json:"subject"`
	HTMLBody string `json:"htmlbody"`
}

// Send delivers one email. It does nothing when the token is empty.
func (c *Client) Send(ctx context.Context, to, subject, html string) error {
	if !c.Enabled() {
		return nil
	}

	body := payload{
		From:     address{Address: c.from, Name: c.fromName},
		Subject:  subject,
		HTMLBody: html,
	}
	body.To = append(body.To, struct {
		EmailAddress address `json:"email_address"`
	}{EmailAddress: address{Address: to}})

	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Zoho-enczapikey "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("mailer: request: %w", err)
	}
	defer res.Body.Close()

	bodyOut, _ := io.ReadAll(io.LimitReader(res.Body, 8192))
	if res.StatusCode >= 300 {
		return fmt.Errorf("mailer: %d: %s", res.StatusCode, bytes.TrimSpace(bodyOut))
	}

	// ZeptoMail answers 201 for an accepted request. Only the EM_104 code
	// means the message entered the delivery queue. Any other body is a
	// failure, even when the HTTP status is 2xx.
	var reply struct {
		Data []struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"data"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(bodyOut, &reply); err != nil {
		return fmt.Errorf("mailer: unexpected response: %s", bytes.TrimSpace(bodyOut))
	}
	if len(reply.Data) == 0 || reply.Data[0].Code != "EM_104" {
		return fmt.Errorf("mailer: request not accepted: %s", bytes.TrimSpace(bodyOut))
	}

	return nil
}
