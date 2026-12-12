# Provider notes

What the code expects from each provider, and what to check in the sandbox.

## HePaid

- Base URL: `HEPAID_BASE_URL` has no `/v1` suffix. The client adds `/v1/...`.
- Auth: `Authorization: Bearer <HEPAID_SECRET_KEY>`.
- Writes send `Idempotency-Key`. Transfers reuse the transfer reference.
- Envelope: `{"success": bool, "data": ..., "error": {"code", "message"}}`.
- Amounts are `int64` minor units (kobo).
- Rate limit: 300 requests per minute.

### Flow

1. `POST /v1/virtual-accounts` after KYC. One account per customer and gateway.
2. Customer receives salary on that account.
3. HePaid sends `virtual_account.credited` to `/v1/webhooks/hepaid`.
4. We split the amount and write the ledger.
5. For each transfer rule, the worker calls `POST /v1/transfers`.
6. HePaid sends `transfer.succeeded`, `transfer.failed` or `transfer.reversed`.

### Webhook signature

Header: `HePaid-Signature: t=<unix>,v1=<hex>`.

```
v1 = HMAC-SHA256(secret, t + "." + raw_body)
```

The code checks a 5 minute window and accepts any `v1` value. It reads the
event id from `HePaid-Event-Id` first.

### Error codes handled

- `insufficient_balance`, `transfers_not_available`: no retry, refund the wallet.
- `idempotency_key_reused`, `duplicate_reference`: treat as already sent.
- `422 identity_required`: KYC must come first.
- `422 gateway_refused`: only one virtual account per gateway.

### To confirm in the sandbox

The request bodies come from the API contract and must be checked once against
the live docs. The client sends:

```json
// POST /v1/virtual-accounts
{"customer": {"reference": "...", "first_name": "...", "last_name": "...", "email": "...", "phone": "...", "bvn": "..."}}

// POST /v1/transfers/resolve
{"bank_code": "...", "account_number": "..."}

// POST /v1/transfers
{"reference": "...", "amount": 25000, "bank_code": "...", "account_number": "...", "account_name": "...", "narration": "..."}
```

The webhook credit event is read from `data.amount` (number or digit string),
`data.reference`, `data.sender_name` and `data.virtual_account.account_number`.
If HePaid nests these differently, only `internal/httpapi/webhooks.go` changes.

## Dojah

- Base URL: `https://sandbox.dojah.io`.
- Headers: `AppId: DOJAH_APP_ID`, `Authorization: DOJAH_SECRET_KEY`.
- Calls: `GET /api/v1/kyc/bvn/full?bvn=...`, `GET /api/v1/kyc/nin?nin=...`.
- Sandbox test values: BVN `22222222222`, NIN `70123456789`, OTP `1234`.
- Webhook secret is per subscription: Developers → Webhooks → Secret.
- `x-dojah-signature` = hex HMAC-SHA256 of the raw body with that secret.

The KYC flow calls the API directly, so the webhook is optional. Leave
`DOJAH_WEBHOOK_SECRET` empty until a public URL exists.

## ZeptoMail

- Endpoint: `https://api.zeptomail.com/v1.1/email`.
- Header: `Authorization: Zoho-enczapikey <EMAIL_API_TOKEN>`.
- The sender must be on a verified domain (`EMAIL_FROM`).
- SMTP is not used because Render blocks the usual SMTP ports.

## Retries and dedupe

- `webhook_events (provider, event_id)` is unique.
- A failed event stays unprocessed and can be retried by a provider resend.
- `salary_payments (provider, provider_ref)` is unique.
- `transfers.idempotency_ref` is unique and is the provider reference.
