# Tool choices

PaySplit is a full-stack salary automation product. This document records the
tools, platforms, languages and frameworks used, and the reason each one was
chosen. It applies to the whole repository (`backend/` and `web/`).

## Languages

| Choice | Why |
| --- | --- |
| Go 1.22 | Strong standard library, fast compile, simple deployment as one binary. Good fit for an API with workers and webhooks. |
| TypeScript | Type safety for the React frontend. Catches errors before runtime. |
| SQL (PostgreSQL) | Relational model fits users, wallets, rules, ledger entries and transactions. |

## Backend

| Area | Choice | Why |
| --- | --- | --- |
| HTTP | `net/http` with Go 1.22 method and path patterns | Go 1.22 patterns are enough. No router dependency. |
| Database driver | `pgx/v5` + `pgxpool` | Fast, typed Postgres access with real transactions. |
| Migrations | Embedded SQL files, applied at start | No extra binary. A Postgres advisory lock stops two instances from migrating together. |
| Auth | JWT HS256 access token (15 min) + hashed refresh token (30 days) | Stateless access, revocable refresh. |
| Passwords | bcrypt cost 12 | Standard, slow by design. |
| Money | `int64` kobo, `BIGINT` columns | No float rounding. Basis points give exact percentages. |
| Ledger | Append-only double entry | Balance is a sum, never a mutable column. The database rejects imbalance, UPDATE and DELETE. |
| Corrections | Refund entries on failure | Never edit an old entry. |
| KYC | Port with Dojah and fake adapters | Tests and local work need no live KYC. |
| Money movement | Worker with retry and backoff | Provider errors and outages must not lose a transfer. |

## Frontend

| Area | Choice | Why |
| --- | --- | --- |
| UI library | React 19 | Component model, large ecosystem, familiar for a full-stack assessment. |
| Language | TypeScript | Type safety across pages, API calls and state. |
| Build tool | Vite 6 | Fast dev server and build. Proxies `/api` to the backend in development. |
| Routing | React Router 7 | Client-side routes for customer and admin shells. |
| Animation | Motion | Small, focused animation library for UI transitions. |
| Styling | Plain CSS | Full control, no extra dependency, matches the design tokens. |

## Database

| Choice | Why |
| --- | --- |
| PostgreSQL on Supabase | Managed Postgres with a connection string. Free tier is enough for this project. Session pooler (port 5432) keeps long-lived connections stable. |

## Providers

| Provider | Role | Why |
| --- | --- | --- |
| Dojah | KYC and liveness (BVN and NIN checks) | Sandbox needs no business registration. Used for identity and license checks. Test values: BVN `22222222222`, NIN `70123456789`. |
| Monnify | Salary collection accounts (DVA) | Creates the dedicated virtual account that receives the salary. Optional provider. |
| Paystack | Payouts, bank lookup, admin pay-in checkout | Handles moving money out and looking up bank accounts. |
| ZeptoMail | Transactional email over HTTPS | Render blocks SMTP ports 465 and 587, so email goes over HTTPS. |

Notes:

- Dojah runs in sandbox mode for this project.
- Monnify is used for account creation (salary DVA). Paystack stays the provider for payouts, bank lookups and admin checkout.
- Paystack is used for account lookups and payouts.
- Email uses ZeptoMail over HTTPS so it works on the Render free tier.

## Platforms

| Platform | Role | Why |
| --- | --- | --- |
| Render | Backend hosting (free tier) | Docker build from `backend/`, health check on `/healthz`, auto deploy from `main`. |
| Vercel | Frontend hosting | Builds with `npm run build`, serves the React app, proxies `/api` to Render. |
| Supabase | Postgres database | Managed database with a simple connection string. |
| GitHub | Source control and CI | GitHub Actions run `gofmt`, `go vet` and `go test -race` on push and pull request. |

## Email over HTTP

Render blocks SMTP ports 465 and 587. ZeptoMail sends email over HTTPS, so
transactional email works on the Render free tier. This is why SMTP-based
email was not used.

## KYC sandbox

Dojah runs in sandbox mode. Test values: BVN `22222222222`, NIN `70123456789`.
`KYC_PROVIDER=fake` approves any 11 digit number and is for local use only.

## Testing

| Area | Tool | Why |
| --- | --- | --- |
| Backend core | `go test -race` | Tests the split engine and ledger without a database. |
| Backend integration | `TEST_DATABASE_URL` | Runs database tests against a real Postgres. |
| Frontend | `npm run typecheck`, `npm run build` | TypeScript checks and a production build. |
| CI | GitHub Actions | Runs on push to `main` and `development`, and on pull requests. |

## Security

- JWT access tokens with hashed refresh tokens.
- Role-based admin access.
- Webhook signature verification for Paystack, Monnify and Dojah.
- KYC approval only from verified provider results.
- Live Paystack transfers refused unless explicitly enabled.
- Append-only ledger and database guards for balance safety.
- Idempotent salary processing by provider reference.
- Setup mode keeps `/healthz` green before the database is connected.