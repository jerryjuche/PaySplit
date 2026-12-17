# PaySplit web rebuild — professional review and phase plan

Date: December 17, 2026.

## Review summary

- Admin console was rebuilt first (top nav, no sidebar) to match the admin Figma images. All live API calls remain; no mock data.
- Customer screens were then rebuilt to the new desktop Figma SVGs, one phase per commit.
- Every phase passed `go build`, `go vet`, `go test ./internal/store/ ./internal/httpapi/`, `npx tsc --noEmit`, and `npm run build`.
- No browser visual check was run (no dev server/screenshot). Visual spacing should be checked by the user.

## Phases completed

1. Admin beneficiary delete endpoint + trash action (commit 9a5fa4f).
2. Customer desktop shell + dashboard (commit 191fa18).
3. Transactions page + detail and split-run modals (commit fcee926).
4. Destinations: wallets and beneficiaries (commit 09132a8).
5. Split rules page + create/edit modal (commit baa1629).
6. Profile & settings page (commit 5dc631c).
7. Salary partitions setup modal (commit 64f9fde).

## Remaining gaps

- Mobile responsive layout for the new desktop pages (deferred by user).
- KYC, onboarding, welcome, landing and settings pages still use the mobile shell.
- Admin console visual check against the admin PNGs is still open.
- Beneficiary delete is implemented for customers and admins; wallet delete exists.
- Card linking in the setup checklist (Link Account step) is not backed by a real API and stays a BVN/NIN step.
- No screenshots were taken to verify pixel accuracy.

## Suggested next steps

1. Run backend + `npm run dev`, open each route at 1440px and compare with the Figma images.
2. Decide if KYC/onboarding/settings should also move to the desktop shell.
3. Plan the mobile responsive pass once desktop is approved.
EOF