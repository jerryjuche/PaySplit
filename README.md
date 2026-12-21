# PaySplit

PaySplit is a salary automation product. It receives a user's salary into a
dedicated collection account, then splits it by user-defined rules into
Wallets, Beneficiary transfers, bills and savings. Users and administrators
can track every movement, balance and outcome.

This repository holds both parts of the product:

- `backend/` — Go 1.22 API, PostgreSQL store, background workers and migrations.
- `web/` — React 19 + TypeScript + Vite web console.


## Live demo

- Web app: https://paysplit.koder.sbs
- API: https://paysplit-api-final-v2.onrender.com
- API health: https://paysplit-api-final-v2.onrender.com/healthz
- Interactive API docs: https://paysplit-api-final-v2.onrender.com/docs
- Demo video (walkthrough): https://paysplit.koder.sbs/demo.mp4
- Intro video page: https://paysplit.koder.sbs/intro
- Intro video file: https://paysplit.koder.sbs/intro.mp4

## Tech stack

Backend:

- Go 1.22, `net/http` with Go 1.22 method and path patterns (no router lib).
- PostgreSQL via `pgx/v5` and `pgxpool`.
- Embedded SQL migrations, applied at start under a Postgres advisory lock.
- JWT HS256 access tokens (15 min) plus hashed refresh tokens (30 days).
- bcrypt cost 12 for passwords.

Frontend:

- React 19, TypeScript, Vite 6.
- React Router 7 for routing.
- Motion for animation.
- Deployed to Vercel. `/api/*` is proxied to the Render API.

## What the app does

Included in v1:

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

Key backend packages:

- `internal/config` — reads and checks environment variables.
- `internal/core` — pure ledger and splitter logic. No database, no HTTP.
- `internal/httpapi` — routes, handlers, middleware.
- `internal/store` — PostgreSQL access and ledger writes.
- `internal/adapters` — Paystack client.
- `internal/providers` — Dojah and ZeptoMail clients.
- `internal/worker` — payout queue with retry and backoff.

The web app is a single-page app. Routes are split into customer routes (under
`CustomerShell`) and admin routes (under `AdminShell`). Auth state lives in
`AuthProvider`. Live updates use server-sent events.

## Money flow (end to end)

1. A salary arrives as a webhook from Monnify into the user's
   dedicated collection account.
2. The backend records the salary payment, keyed by provider reference. A
   retry of the same webhook cannot split the same salary twice.
3. The splitter builds a plan: rules run in priority order (ties broken by
   creation time, then ID). Each percentage rule uses the original salary as its base. A rule that no longer fits is skipped, never paid in part.
4. The remainder goes to savings.
5. The worker pays out each allocation through Paystack, with retry and
   backoff on provider errors.
6. Every money move is a balanced double-entry ledger transaction. Balance is
   a sum of entries, never a mutable column.
7. Pending transfers are reconciled before retry or reuse.

## Providers and their roles

- Dojah: KYC and liveness. Used for BVN and NIN checks. Runs in sandbox for
  this project. Test values: BVN `22222222222`, NIN `70123456789`.
- Monnify: creates the salary collection account (DVA). Optional provider.
  Paystack stays the provider for payouts, bank lookups and admin checkout.
- Paystack: payouts, bank lookup, admin pay-in checkout.
- ZeptoMail: transactional email over HTTPS. Chosen because Render blocks
  SMTP ports 465 and 587, so email goes over HTTPS.
- Render: hosts the Go API on a free tier, Docker build from `backend/`.
- Vercel: hosts the React web app.
- GitHub Actions: runs CI on push and pull request.

## Key design rules

- Amounts are `int64` kobo. No floats anywhere.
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

## Project structure

```text
paysplit/
  backend/      Go API
  web/          React app
  figma/        design references
  PRD.txt       product requirements, version 1.2
  README.md     this file
```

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

Core tests need no database. They cover the split engine (priority order,
tie-break, percent of the original salary, floor rounding, skip-not-partial,
remainder to savings) and the ledger (balanced only, append-only, refund sign).
Set `TEST_DATABASE_URL` for integration tests.

Web:

```bash
cd web
npm run typecheck
npm run build
```

## API docs

- Interactive docs: `/docs`
- OpenAPI spec: `/openapi.yaml` (also `backend/docs/openapi.yaml`)

Route groups: auth and profile, KYC, account and beneficiaries, wallets, rules,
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

KYC provider note: `KYC_PROVIDER=dojah` uses the Dojah sandbox. `KYC_PROVIDER=fake`
approves any 11 digit number. Use `fake` only on a local machine, never on
Render.

## Deploy

Render uses `render.yaml` for the API:

- Docker build from `backend/`.
- Health check: `/healthz`.
- Auto deploy from `main`.
- Secrets marked `sync: false` are set in the dashboard.

The web app is built with `npm run build` and published to Vercel. The API
must allow the frontend host in `CORS_ORIGINS`.

GitHub Actions runs `gofmt`, `go vet` and `go test -race` on push to `main`
and `development`, and on pull requests.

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

## License

This project is provided as-is for assessment and portfolio purposes.