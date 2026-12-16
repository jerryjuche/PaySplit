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
- Transaction references allow only letters, digits, `-`, `.`, and `=`. PaySplit pay-ins use `pspi-<uuidhex>`.
- Customer creation must not send a top-level `reference`; PaySplit stores the user ID in `metadata.paysplit_user_id`. Paystack deduplicates customers by email and returns the existing customer.
- `PAYSTACK_PREFERRED_BANK`: optional dedicated-account bank slug. Defaults to `test-bank` for `sk_test_` keys and `titan-paystack` for live keys.
- Dedicated accounts require Dedicated Virtual Accounts to be enabled for the Paystack business. PaySplit never fabricates a test NUBAN; `feature_unavailable` is returned as `503 salary_account_unavailable`. If Paystack does not enable DVAs, set `DVA_PROVIDER=monnify` (see Monnify below); Paystack is still used for payouts, bank lookups and admin checkout.
- Test-mode payouts: use Paystack's official transfer fixture, Zenith Bank (`057`) with account `1000000001`. In test mode the backend resolves this exact pair locally (`QA TEST`) so it works after the 3/day live lookup limit, and Paystack accepts it for transfer recipients. Paystack's resolve-only test bank code `001` is not accepted by `/transferrecipient`, so do not use it for beneficiaries.

### Flow

1. User registers with customer code.
2. Create customer (`POST /customer`) then create dedicated account via `POST /dedicated_account` (Paystack API).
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
- `feature_unavailable` (HTTP 403): Dedicated Virtual Accounts are not enabled for the business; surface as `503 salary_account_unavailable` until Paystack enables them.
- HTTP 429 in test mode: 3/day live bank lookup limit; use Zenith Bank (`057`) with account `1000000001` or a live key.

### To confirm in the sandbox

Use Paystack test mode. The dashboard provides a test card number and details.

After configuring the webhook URL in the Paystack dashboard, trigger a test transaction and verify the event arrives at the endpoint with a valid signature.

## Monnify (salary accounts / DVA)

- Base URL: `MONNIFY_BASE_URL`. Sandbox: `https://sandbox.monnify.com`; live: `https://api.monnify.com`.
- Credentials: `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE`.
- Provider selection: `DVA_PROVIDER=monnify`. When unset, Monnify is selected automatically if all three credentials are present; otherwise Paystack.
- Auth: `POST /api/v1/auth/login` with `{"apiKey": ..., "secretKey": ...}` returns `responseBody.accessToken`. The client caches the token and sends `Authorization: Bearer <token>` on API calls.
- Login: `POST /api/v1/auth/login` with `Authorization: Basic base64(apiKey:secretKey)` and no body.
- Reserved account (DVA): `POST /api/v2/bank-transfer/reserved-accounts` with `accountReference`, `accountName`, `currencyCode: "NGN"`, `contractCode`, `customerEmail`, `customerName`, `bvn` (or `nin`), `getAllAvailableBanks: true`. The returned `accounts` array supplies `accountNumber` and `bankName`; `reservationReference` is the Monnify reservation ID.
- Idempotency: `accountReference` is `ps-<user-id>`. Monnify returns the existing account when the same reference is sent again.
- Webhook URL to configure in the Monnify dashboard: `https://<your-service>.onrender.com/v1/webhooks/monnify`.
- Webhook signature: `monnify-signature` header is lowercase hex HMAC-SHA512 of the raw body using `MONNIFY_SECRET_KEY`. Monnify sends this header in production only, so sandbox calls without it are accepted when `APP_ENV` is not production. The transaction is always verified with Monnify before credit. There is no timestamp header; replay protection relies on the unique `transactionReference`.
- Events acted on: `SUCCESSFUL_TRANSACTION`. Others are logged and ignored.
- Verification: the webhook body is never trusted alone. The handler calls `GET /api/v2/transactions/{transactionReference}` and requires `paymentStatus` `PAID` (or `OVERPAID`) and currency `NGN` before splitting.
- Amounts: Monnify sends decimal naira strings (for example `"2500.75"`). They are converted to `int64` kobo with `ParseAmountKobo`; no floats.
- Account lookup: `eventData.product.reference` (the account reference) is matched against `virtual_accounts.provider_ref` with provider `monnify`, falling back to the destination account number.
- Dedupe: `salary_payments (provider, provider_ref)` uses `transactionReference`, so a retry cannot split the same salary twice.
- Payouts, bank listing and account resolution still use Paystack. Paystack's `/webhooks/paystack` remains required for `transfer.*` events.

### To confirm in the sandbox

Create a reserved account for a verified test customer, confirm the returned bank/account number, then simulate a bank transfer to that NUBAN and check that Monnify delivers `SUCCESSFUL_TRANSACTION` with a valid `monnify-signature`.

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