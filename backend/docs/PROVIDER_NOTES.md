# Provider notes

What the code expects from each provider, and what to check in the sandbox.

## Paystack

- Base URL: `PAYSTACK_BASE_URL` (test and production: `https://api.paystack.co`).
- Auth: `Authorization: Bearer <PAYSTACK_SECRET_KEY>` (used for API calls, not webhook).
- Webhook signature: `x-paystack-signature` header with HMAC-SHA512.
- Webhook URL to configure in Paystack dashboard: `https://<your-service>.onrender.com/v1/webhooks/paystack`.
- Webhook secret to set in Render dashboard: `PAYSTACK_SECRET_KEY`.
- Events: `charge.success` → salary credit, `transfer.success`/`transfer.failed`/`transfer.reversed` → settle transfer.
- Minimum transfer: 10000 kobo (per decision D11).
- Test-mode deterministic NUBAN fallback: `99` + 8 digits linked to `CUS_...` customer code.

### Flow

1. User registers with customer code.
2. Create dedicated account via `POST /dedicated_account` (Paystack API).
3. Initialize checkout or transfer as needed.
4. Paystack sends `charge.success` to `/v1/webhooks/paystack` when salary is received.
5. Backend splits salary by rules and writes ledger.
6. Paystack sends `transfer.success`/`transfer.failed`/`transfer.reversed` for payouts.

### Webhook signature

Header: `x-paystack-signature: <hmac-sha512-hex>`.

```
signature = lowercase hex of HMAC-SHA512(PAYSTACK_SECRET_KEY, raw_body)
```

The code verifies the signature using `PAYSTACK_SECRET_KEY`. There is no timestamp header, so replay protection relies on the unique event ID. That ID is read from `data.reference` or `data.id`.

### Error codes handled

- Network/timeout errors: retry webhook later.
- Duplicate provider reference: treat as already processed (`store.ErrDuplicate`).
- Invalid customer code: log and ignore event.

### To confirm in the sandbox

Use Paystack test mode. The dashboard provides a test card number and details.

After configuring the webhook URL in the Paystack dashboard, trigger a test transaction and verify the event arrives at the endpoint with a valid signature.

## Dojah

- Base URL: `https://sandbox.dojah.io`.
- Headers: `AppId: DOJAH_APP_ID`, `Authorization: DOJAH_SECRET_KEY`.
- Calls: `GET /api/v1/kyc/bvn/full?bvn=...`, `GET /api/v1/kyc/nin?nin=...`.
- Sandbox test values: BVN `22222222222`, NIN `70123456789`, OTP `1234`.
- Webhook secret is per subscription: Developers → Webhooks → Secret.
- `x-dojah-signature` = hex HMAC-SHA256 of the raw body with that secret.

The KYC flow calls the API directly, so the webhook is optional. Leave `DOJAH_WEBHOOK_SECRET` empty until a public URL exists.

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