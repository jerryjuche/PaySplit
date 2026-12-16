# PaySplit backend

Go 1.22 API for PaySplit. It receives salary payments from Paystack or Monnify
reserved accounts, splits them by the user's rules, and pays out according to
the split allocations through Paystack.

## Run locally

```bash
cd backend
cp .env.example .env          # then fill the values
go run ./cmd/api
```

`DATABASE_URL` is optional for a first boot. Without it the service starts in
setup mode: `/healthz` works and money endpoints return `503`. This lets Render
show a live service before the database is connected.

Migrations run at start, in name order, under a Postgres advisory lock.

## Test

```bash
go vet ./...
go test -race ./...
```

The core tests need no database. They cover the split engine (priority order,
tie-break, percent of the original salary, floor rounding, skip-not-partial,
remainder to savings) and the ledger (balanced only, append-only, refund sign).

## API

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| GET | `/healthz` | no | Liveness. Always 200 when the process runs. |
| GET | `/readyz` | no | Database and provider state. |
| POST | `/v1/auth/register` | no | Create an account, return tokens. |
| POST | `/v1/auth/login` | no | Log in. |
| POST | `/v1/auth/refresh` | no | Rotate the refresh token. |
| POST | `/v1/auth/logout` | no | Revoke a refresh token. |
| GET | `/v1/me` | yes | Current user. |
| POST | `/v1/kyc/verify` | yes | Verify BVN or NIN. |
| GET | `/v1/virtual-account` | yes | The user's salary account. |
| POST | `/v1/virtual-account` | yes | Create the salary account (Monnify reserved account or Paystack DVA). |
| GET | `/v1/split-rules` | yes | List rules. |
| PUT | `/v1/split-rules` | yes | Replace all rules. |
| POST | `/v1/split-rules` | yes | Add one rule. |
| DELETE | `/v1/split-rules/{id}` | yes | Delete one rule. |
| GET | `/v1/balance` | yes | Wallet and savings balance. |
| GET | `/v1/statement` | yes | Ledger lines. |
| GET | `/v1/salary-payments` | yes | Received salaries. |
| GET | `/v1/split-runs/{id}` | yes | One split with its lines. |
| POST | `/v1/webhooks/paystack` | signature | Paystack salary credits and transfer events. |
| POST | `/v1/webhooks/monnify` | signature | Monnify reserved-account salary credits. |
| POST | `/v1/webhooks/dojah` | signature | Optional KYC events. |

Full spec: `docs/openapi.yaml`.

Rules use basis points: `value_bps: 2500` is 25% of the original salary.
The left-over money goes to savings. A rule that no longer fits is skipped,
never paid in part.

## Paystack webhook URL

After the first Render deploy, the receiver URL is:

```https://<your-service>.onrender.com/v1/webhooks/paystack```

Put that URL in the Paystack dashboard (Developers → Webhooks) and set the
signing secret in the Render dashboard Environment Variables as
`PAYSTACK_SECRET_KEY`. The secret is needed once `APP_ENV=production`: unsigned
calls are rejected with `503`. Paystack events are still needed for payout
(`transfer.*`) status updates even when Monnify provisions salary accounts.

## Salary accounts (DVA) with Monnify

Paystack's Dedicated Virtual Accounts are not available on every business.
When they are unavailable (`feature_unavailable`), use Monnify for salary
accounts while keeping Paystack for payouts, bank lookups and checkout:

- Set `MONNIFY_API_KEY`, `MONNIFY_SECRET_KEY`, `MONNIFY_CONTRACT_CODE` and
  `MONNIFY_BASE_URL` (sandbox: `https://sandbox.monnify.com`, live:
  `https://api.monnify.com`).
- `DVA_PROVIDER` defaults to `monnify` when those credentials are set and
  `paystack` otherwise. Set it explicitly to pin the choice.
- Add the Monnify webhook URL in the Monnify dashboard:
  `https://<your-service>.onrender.com/v1/webhooks/monnify`. Monnify signs
  `monnify-signature` with HMAC-SHA512 using `MONNIFY_SECRET_KEY`.
- The user calls `POST /v1/virtual-account`; the account reference is
  `ps-<user-id>`, so retries return the same reserved account.
- Only salary accounts change provider. Payouts (`worker`) and admin pay-in
  checkout still require Paystack.

## KYC

`KYC_PROVIDER=dojah` uses `DOJAH_APP_ID` and `DOJAH_SECRET_KEY`. The Dojah
sandbox has no business registration requirement. Test values: BVN
`22222222222`, NIN `70123456789`.

`KYC_PROVIDER=fake` approves any 11 digit number. Use it only on a local
machine, never on Render.

## Money rules

- All amounts are `int64` kobo. No floats.
- Every money move is a balanced ledger transaction.
- `ledger_entries` rejects UPDATE and DELETE.
- A database trigger rejects an unbalanced transaction and an overdraft.
- Salary payments are unique by provider reference, so a webhook retry cannot
  split the same salary twice.
## Route groups

- Auth and profile: register, login, refresh, logout, me.
- KYC: initiate, callback, verify.
- Account: virtual account, banks, beneficiaries.
- Wallets: list, create, get, update, delete, move-to-salary, fund.
- Rules: list, replace, add, get, update, delete, activate, pause, resume.
- Money: balance, statement, salary payments, split runs, run-now preview and execution, history.
- Dashboard and transactions: dashboard, list, detail, PDF receipt.
- Statements: CSV or PDF export.
- Admin: login, profile, password, overview, users, transactions, pay-ins, runs, reconciliation, dead jobs.
- Webhooks: Paystack, Monnify, Dojah.

Full request and response shapes: `/docs` or `/openapi.yaml`.
