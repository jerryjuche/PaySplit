# PaySplit

PaySplit is a Go backend for a salary-splitting fintech product. It receives a user's salary, splits it by user-defined rules, and routes each part to savings, transfers, bills, or a wallet. It also provides wallets, beneficiaries, statements, receipts, KYC, and an admin console.

## Scope

This repository contains the backend only. The frontend is a separate project.

## Features

- Salary ingestion through Paystack webhooks.
- Rule-based splitting with priority order, basis points, floor rounding, and remainder to savings.
- Wallets with move-to-salary and fund-from-salary flows.
- Beneficiaries with bank account resolution.
- Double-entry ledger with append-only entries and database guards.
- PDF receipts and CSV/PDF statements.
- KYC through Dojah, with a sandbox mode for local work.
- Admin authentication, user inspection, pay-ins, runs, reconciliation, and dead-job review.
- Setup mode when `DATABASE_URL` is missing, so `/healthz` stays green before the database is connected.

## Stack

- Go 1.22
- PostgreSQL with `pgx/v5`
- Embedded SQL migrations under a Postgres advisory lock
- JWT access tokens and hashed refresh tokens
- ZeptoMail for email
- Render for hosting

## Run locally

```bash
cd backend
cp .env.example .env   # fill in the values
go run ./cmd/api
```

`DATABASE_URL` is optional for a first boot. Without it the service starts in setup mode.

## Test

```bash
cd backend
go vet ./...
go test -race ./...
```

The core tests need no database. Set `TEST_DATABASE_URL` to run the integration tests.

## Project structure

```
backend/
  cmd/api          entry point and wiring
  internal/        handlers, store, core, providers, worker
  migrations/      embedded SQL migrations
  docs/            OpenAPI specification
```

## API docs

- Interactive docs: `/docs`
- OpenAPI spec: `/openapi.yaml`

## Deploy

Render uses `render.yaml`. Set secrets in the Render dashboard, not in the repository. See `backend/README.md` for environment variables.

## Money rules

- All amounts are `int64` kobo. No floats.
- Every money move is a balanced ledger transaction.
- `ledger_entries` rejects UPDATE and DELETE.
- A database trigger rejects an unbalanced transaction and an overdraft.
- Salary payments are unique by provider reference.