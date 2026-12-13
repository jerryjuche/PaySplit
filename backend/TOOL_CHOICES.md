# Tool choices

Short reasons for each dependency and design decision.

| Area | Choice | Why |
| --- | --- | --- |
| HTTP | `net/http` with `NewServeMux` patterns | Go 1.22 method and path patterns are enough. No router dependency. |
| Database | `pgx/v5` + `pgxpool` | Fast, typed Postgres access with real transactions. |
| Migrations | Embedded SQL files, applied at start | No extra binary. A Postgres advisory lock stops two instances from migrating together. |
| Auth | JWT HS256 access token (15 min) + hashed refresh token (30 days) | Stateless access, revocable refresh. |
| Passwords | bcrypt cost 12 | Standard, slow by design. |
| Money | `int64` kobo, `BIGINT` columns | No float rounding. Basis points give exact percentages. |
| Ledger | Append-only double entry | Balance is a sum, never a mutable column. The database rejects imbalance, UPDATE and DELETE. |
| Corrections | Refund entries on failure | Never edit an old entry. |
| Email | ZeptoMail HTTPS API | Render blocks SMTP ports 465 and 587. |
| KYC | Port with Dojah and fake adapters | Tests and local work need no live KYC or CAC. |
| Money movement | Worker with retry and backoff | Provider errors and outages must not lose a transfer. |

## Layout

```
cmd/api             main, config wiring, shutdown
internal/config     env reading and checks
internal/core       pure ledger and splitter (no DB, no HTTP)
internal/httpapi    routes, handlers, middleware
internal/store      Postgres and ledger writes
internal/adapters   Paystack client
internal/providers  Dojah, ZeptoMail clients
internal/worker     payout queue
migrations          SQL, embedded in the binary
```
