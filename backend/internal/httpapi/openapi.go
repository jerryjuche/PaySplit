package httpapi

import "net/http"

const openapiYAML = `openapi: 3.0.3
info:
  title: PaySplit API
  version: 1.0.0
  description: Split a salary into wallets, payouts and savings. Money is int64 kobo.
servers:
  - url: /api/v1
security:
  - bearerAuth: []
paths:
  /auth/register:
    post:
      summary: Create an account
      security: []
      responses: { "201": { description: Created } }
  /auth/login:
    post:
      summary: Log in
      security: []
      responses: { "200": { description: Tokens } }
  /me:
    get:
      summary: Current user
      responses: { "200": { description: User } }
  /kyc/initiate:
    post:
      summary: Start Dojah EasyOnboard
      responses: { "201": { description: Widget config } }
  /kyc/callback:
    post:
      summary: Widget callback (never marks verified)
      responses: { "202": { description: Pending } }
  /banks:
    get:
      summary: List Nigerian banks
      responses: { "200": { description: Banks } }
  /banks/resolve:
    post:
      summary: Resolve an account number
      responses: { "200": { description: Account name } }
  /beneficiaries:
    get:
      summary: List beneficiaries
      responses: { "200": { description: Beneficiaries, account numbers masked } }
    post:
      summary: Add a beneficiary
      responses: { "201": { description: Created } }
  /beneficiaries/{id}:
    get:
      summary: Get a beneficiary
      responses: { "200": { description: Beneficiary } }
    patch:
      summary: Update a beneficiary
      responses: { "200": { description: Updated } }
    delete:
      summary: Soft-delete a beneficiary
      responses: { "204": { description: Deleted } }
  /wallets:
    get:
      summary: List wallets with derived balances
      responses: { "200": { description: Wallets } }
    post:
      summary: Create a wallet
      responses: { "201": { description: Created } }
  /wallets/{id}/move-to-salary:
    post:
      summary: Move wallet money back to salary
      parameters:
        - in: header
          name: Idempotency-Key
          required: true
          schema: { type: string }
      responses: { "200": { description: Movement } }
  /split-rules:
    get:
      summary: List split rules (status=all|active|paused|draft)
      responses: { "200": { description: Rules } }
    post:
      summary: Add a split rule
      responses: { "201": { description: Created } }
  /split-rules/{id}/activate:
    post:
      summary: Activate a rule
      responses: { "200": { description: Active }, "422": { description: Percent total exceeded } }
  /splits/run-now/preview:
    get:
      summary: Simulate run-now
      responses: { "200": { description: Preview } }
  /splits/run-now:
    post:
      summary: Split unallocated salary now
      parameters:
        - in: header
          name: Idempotency-Key
          required: true
          schema: { type: string }
      responses: { "200": { description: Run } }
  /splits/history:
    get:
      summary: Split run history
      responses: { "200": { description: Runs } }
  /dashboard:
    get:
      summary: Customer home view
      responses: { "200": { description: Dashboard } }
  /transactions:
    get:
      summary: List transactions
      responses: { "200": { description: Transactions } }
  /transactions/{id}:
    get:
      summary: Get a transaction
      responses: { "200": { description: Transaction } }
  /transactions/{id}/receipt:
    get:
      summary: PDF receipt for a successful transaction
      responses: { "200": { description: PDF } }
  /statements/export:
    get:
      summary: CSV or PDF statement
      parameters:
        - in: query
          name: format
          schema: { type: string, enum: [csv, pdf] }
        - in: query
          name: from
          schema: { type: string, format: date }
        - in: query
          name: to
          schema: { type: string, format: date }
      responses: { "200": { description: File } }
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
      bearerFormat: JWT
`

func (a *API) openapi(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(openapiYAML))
}

func (a *API) apiDocs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!doctype html>
<html>
<head>
  <meta charset="utf-8" />
  <title>PaySplit API docs</title>
  <meta name="viewport" content="width=device-width, initial-scale=1" />
</head>
<body>
  <script id="api-reference" data-url="/api/v1/openapi.yaml"></script>
  <script src="https://cdn.jsdelivr.net/npm/@scalar/api-reference"></script>
</body>
</html>`))
}
