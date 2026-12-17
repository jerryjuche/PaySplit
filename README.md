# PaySplit

PaySplit is a salary automation product. It receives a user's salary into a
dedicated collection account, then splits it by user-defined rules into
Wallets, Beneficiary transfers, bills and savings. Users and administrators
can track every movement, balance and outcome.

The repository contains both parts of the product:

- `backend/` — Go 1.22 API, PostgreSQL store, workers and migrations.
- `web/` — React 19 + TypeScript + Vite web console.

Live deployment: API on Render, web at `https://paysplit.koder.sbs`.

## Product scope (v1)

Included:

- Registration and email verification.
- Onboarding: country, phone number, Nigeria KYC with BVN or NIN, liveness,
  and regional identity fields for supported jurisdictions.
- Restricted financial actions until required verification is approved.
- One dedicated virtual salary collection account per eligible user.
- Expected monthly salary date.
- Wallets with optional target amounts and progress.
- Beneficiaries with categories and details.
- Split rules: fixed amount or percentage, one rule per destination, priority,
  activate, pause, edit and delete.
- Automatic monthly split and manual Run Now.
- Insufficient-funds skip, partial completion and remainder left in salary.
- Wallet-to-salary-account movement where the provider supports it.
- Dashboard summaries, transaction history, details, receipts and statements.
- Settings, profile, security and notification preferences.
- Admin sign-in, password reset, profile, users, salary transactions,
  destinations, split rules, runs, reconciliation and dead-job review.
- Admin-initiated test salary pay-ins for verified users.

Excluded from v1:

- Linking personal bank accounts as salary funding.
- Manual Wallet funding from outside PaySplit.
- Direct Wallet withdrawals unless separately approved.
- Sender-specific or minimum-amount split conditions.
- Weekly, fortnightly or arbitrary split schedules.
- Automatic allocation of the remaining salary.
- Investment, lending or credit products.

## Core business rules

- Amounts are `int64` kobo. No floats.
- Percentage rules use the original confirmed salary as their base.
- Rules run in priority order. Equal priority uses creation order.
- A rule is skipped, not partially paid, when funds are insufficient.
- Remaining salary stays in the collection account.
- Each Wallet or Beneficiary has at most one rule.
- Every money move is a balanced double-entry ledger transaction.
- `ledger_entries` rejects UPDATE and DELETE.
- A database trigger rejects an unbalanced transaction and an overdraft.
- Salary payments are unique by provider reference, so retries do not split
  twice.
- Pending transfers are reconciled before retry or reuse.

## Architecture

```text
backend/
  cmd/api          entry point and wiring
  internal/        handlers, store, core, providers, worker, config
  migrations/      embedded SQL migrations, run in name order
  docs/            OpenAPI specification
web/
  src/components   shared UI shells and icons
  src/pages        route screens
```

Providers:

- Paystack: payouts, bank lookup, admin pay-in checkout.
- Monnify: salary collection accounts (DVA), optional provider.
- Dojah: KYC and liveness.
- ZeptoMail: transactional email over HTTPS.

## Run locally

Backend:

```bash
cd backend
cp .env.example .env   # fill in the values
go run ./cmd/api
```

`DATABASE_URL` is optional for a first boot. Without it the service starts in
setup mode: `/healthz` works and money endpoints return `503`.

Web:

```bash
cd web
npm install
npm run dev
```

Vite proxies `/api` to `http://localhost:8080`.

## Test

Backend:

```bash
cd backend
go vet ./...
go test -race ./...
```

Core tests need no database. Set `TEST_DATABASE_URL` for integration tests.

Web:

```bash
cd web
npm run typecheck
npm run build
```

## API docs

- Interactive docs: `/docs`
- OpenAPI spec: `/openapi.yaml` (also `backend/docs/openapi.yaml`)

Route groups: auth/profile, KYC, account and beneficiaries, wallets, rules,
money and statements, dashboard and transactions, admin, webhooks.

## Environment

Copy `backend/.env.example` to `backend/.env` and fill the values. Main
groups:

- Database: `DATABASE_URL`, `DATABASE_URL_TEST`
- Auth: `JWT_SECRET`, `REFRESH_TOKEN_PEPPER`
- KYC: `KYC_PROVIDER`, Dojah keys and webhook secret
- Paystack: keys, base URL, transfer guard
- Monnify: keys, contract code, base URL, DVA provider
- Email: API token, from address and name
- App: `APP_ENV`, `PORT`, `APP_BASE_URL`, `CORS_ORIGINS`

Set secrets in the Render dashboard. Do not commit `.env`.

## Deploy

Render uses `render.yaml` for the API:

- Docker build from `backend/`.
- Health check: `/healthz`.
- Auto deploy from `main`.
- Secrets marked `sync: false` are set in the dashboard.

The web app is built with `npm run build` and published to your frontend host.
The API must allow that host in `CORS_ORIGINS`.

## Security and reliability

- JWT access tokens with hashed refresh tokens.
- Role-based admin access.
- Webhook signature verification for Paystack, Monnify and Dojah.
- KYC approval only from verified provider results.
- Live Paystack transfers are refused unless explicitly enabled.
- Append-only ledger and database guards for balance safety.
- Idempotent salary processing by provider reference.
- Setup mode keeps `/healthz` green before the database is connected.

## Project requirements coverage

The implementation follows `PRD.txt`, version 1.2. Major requirement groups
are covered: registration and onboarding, KYC and eligibility, salary account,
wallets and beneficiaries, split rules and execution, dashboard and history,
settings and notifications, admin console, ledger and reliability. See
`PRD.txt` for the full acceptance criteria.