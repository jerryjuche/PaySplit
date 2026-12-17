# PaySplit Web UI Implementation Plan

Source of truth for visuals: `figma/web image/` (28 screenshots).
Rule: re-read the matching image before building each screen. Do not code a screen from memory.

## 1. Goal and guardrails

Build the web app to match the Figma screens, using the existing APIs and business logic.

- Keep all live API calls. Do not use mock data. No hard-coded design numbers in place of real data.
- Do not change backend contracts unless a screen needs data the API does not return. List of needed backend changes is in section 6.
- Keep the admin console (`/admin`) on its current desktop layout. There are no Figma screens for admin.
- Preserve the mobile experience on small screens (<= 600px). Figma screens are desktop web (>= 1024px).
- Keep existing routes. Add `/` landing for logged-out users. Do not break deep links.
- Only change the web app files needed for each phase. Keep styles in `web/src/styles.css` using new `web-*` class names. Do not rename or delete old `m-*`, `home-*`, `mn-*`, `pf-*`, `admin-*` classes until the phase is checked.
- Do not commit the `figma/` folder unless the user asks.

## 2. Current web app (what exists now)

Routes in `web/src/App.tsx`:

| Route | Page | Current shape |
|---|---|---|
| `/` | `HomeRedirect` | Sends users to `/login` or `/dashboard` |
| `/login`, `/register`, `/forgot-password`, `/reset-password`, `/verify` | `LoginPage`, `RegisterPage`, `PasswordPages`, `VerifyEmailPage` | Mobile `AuthFrame` screens, no landing page |
| `/welcome` | `WelcomePage` | Mobile welcome modal screen |
| `/dashboard` | `DashboardPage` | Mobile home shell with desktop fill overrides |
| `/activity` | `ActivityPage` | Mobile shell, transactions and split runs tabs |
| `/wallets` | `WalletsPage` | Mobile shell, wallet list, sheets for add/edit |
| `/beneficiaries` | `BeneficiariesPage` | Mobile shell, beneficiary list, sheets |
| `/rules` | `RulesPage` | Mobile shell, rules, run preview, rule sheet |
| `/profile`, `/profile/details`, `/profile/account-details`, `/profile/password`, `/profile/notifications`, `/profile/devices` | `ProfilePages` | Mobile profile screens |
| `/onboarding` | `OnboardingPage` | Mobile onboarding checklist |
| `/kyc` | `KYCPage` | Mobile shell, 3 steps |
| `/salary-partitions` | `SalaryPartitionsPage` | Mobile shell, 5-step split setup |
| `/settings` | `SettingsPage` | Mobile shell |
| `/admin` | `AdminPage` | Desktop console (keep) |

Shared pieces:

- `web/src/ui.tsx`: money/date helpers, `Badge`, `StatusBadge`, `Button`, `Card`, `Field`, `Input`, `Select`, `Alert`, `Empty`, `PageHeader`, `Stat`, `Loading`, `ErrorText`.
- `web/src/components/ProfileIcons.tsx`: line icons (`BellIcon`, `CopyIcon`, `ChevronRightIcon`, etc.).
- `web/src/components/Layout.tsx`: old sidebar shell, used now only by `/admin`.
- `web/src/components/MobileShell.tsx` + `MobileTabBar.tsx`: mobile frame, top bar, bottom tabs.
- `web/src/components/AuthFrame.tsx`: `phone-stage` / `phone-frame`, used by auth, welcome, onboarding, profile screens.
- `web/src/styles.css` (7119 lines): design tokens at top, sections for app shell, auth, KYC, wallets, rules, activity, admin, mobile shell, home, profile, partitions. Desktop overrides near line 4399+ remove phone frames and widen frames.
- `web/src/api.ts`: typed client for every backend route.
- `web/src/types.ts`: API types.
- `web/src/auth.tsx`, `live.tsx`: session and SSE live updates.

Key helpers already available: `koboToNaira`, `nairaToKobo`, `formatDate`, `formatDateTime`, `titleCase`, `StatusBadge`, `useLiveEvent`, `api.exportStatement`, `api.receipt`, `api.transactions`, `api.previewSplit`, `api.runNow`.

## 3. Figma design system (read from the screenshots)

Re-check the exact pixels from the image before each screen. These are the shared rules seen across the screens.

### Colors

| Token | Value | Use |
|---|---|---|
| `--web-navy` | `#05121f` → `#0b2b45` gradient | Dashboard hero band, landing background |
| `--web-blue` | `#22a6f2` (hover `#158fd8`) | Primary buttons, active tab underline, links, chart bars |
| `--web-ink` | `#0d1726` | Headings, amounts |
| `--web-muted` | `#667085` | Captions, helper text |
| `--web-bg` | `#f7f9fc` | Page background below hero |
| `--web-card` | `#ffffff` | Cards, tables, modals |
| `--web-line` | `#e6eaf0` | Input borders, dividers, table lines |
| `--web-green` | `#2e9e6b` / soft `#e8f7ef` | Success pills, positive amounts, target progress |
| `--web-amber` | `#f59e0b` / soft `#fff4e5` | Pending pills, "Unavailable" chip |
| `--web-red` | `#e5484d` / soft `#fdecec` | Danger, negative amounts, delete |
| `--web-purple`, `--web-orange`, `--web-green-tile` | tinted pairs | Wallet icon tiles and card tints |

Existing root tokens (`--accent`, `--ink`, `--line`, `--radius`) stay. New tokens use the `--web-*` prefix to avoid changing mobile screens.

### Type

- Font: Inter (already set). Headings semibold, tight tracking. Numbers large and bold (`850,000` style, `font-variant-numeric: tabular-nums`).
- Page title 28–32px. Section title 18–20px. Table text 13px. Captions 12px.

### Layout

- Desktop shell: white top bar, 72px high, sticky; logo left; centered nav links `Dashboard`, `Transactions`, `Destination`, `Split Rules`; right side round icon buttons (search, bell) and a profile chip (avatar + first name). Active nav item has a blue 2px underline.
- Content max width ~1240px, centered, 24px side padding.
- Cards: white, 16–20px radius, `1px solid #edf0f5`, soft shadow `0 8px 24px rgba(15, 23, 42, 0.05)`.
- Pills for status and categories.
- Tables: header row with muted 12px labels, 56px rows, checkbox at left, chevron at right. Row hover light blue.
- Modal: centered, white, 20px radius, title row with close X, two-column fields, footer buttons.
- Buttons: primary blue pill/rounded 10px with white text; secondary white with border; ghost blue text; small icon buttons round.

## 4. Screen map (image → route → file → wiring)

Read the image named in column 2 before coding that screen.

| # | Image(s) | Screen | Route / file | Main components | API and links |
|---|---|---|---|---|---|
| 1 | `landing.png`, `landing-full.png` | Public landing page | New `LandingPage.tsx`; `/` when logged out | Public top nav (logo, About PaySplit, Blog, Contact, Login, Get Started), hero headline, store badges, laptop mockup | `Login → /login`, `Get Started → /register`. About/Blog/Contact have no pages yet: show small info modal or non-navigating scroll anchors. Store badges are visual only (no mobile app). If already logged in, `/` still redirects to `/dashboard` or `/admin`. |
| 2 | `login.png`, `register.png`, `verify-email.png` | Auth dialogs over landing | `LoginPage.tsx`, `RegisterPage.tsx`, `VerifyEmailPage.tsx` | Modal card over blurred landing backdrop, close X, fields, primary button, links | Existing `api.login`, `api.register`, `api.verifyEmail`, `api.resendVerification`. Keep `EMAIL_NOT_VERIFIED` redirect, `ApiError` handling. On narrow screens stack as a full page. |
| 3 | `welcome.png` | Welcome modal | `WelcomePage.tsx` (`/welcome`) | Check badge, two step cards, `Go to Dashboard`, `Continue to KYC` | Existing buttons stay. Style as modal card. |
| 4 | `kyc-profile-basics.png`, `kyc-profile-basics-scrolled.png`, `kyc-identity-region.png`, `kyc-identity-details.png`, `kyc-liveness.png`, `kyc-approved.png` | KYC flow | `KYCPage.tsx` (`/kyc`) | Step 1 Profile Basics (country, phone), Step 2 region + BVN/NIN, Step 3 liveness, approved modal | Existing `api.kycStatus`, `api.updateMe`, `api.initiateKYC`, `api.verifyKYC`, `api.refreshKYC`. Restyle desktop card/wizard. Keep Nigeria-only rule. Do not build international fields. |
| 5 | `salary-partitions-income.png`, `salary-partitions-wallets.png`, `salary-partitions-recipients.png`, `salary-partitions-rules.png`, `salary-partitions-rules-scrolled.png` | Salary partition setup modal | `SalaryPartitionsPage.tsx` (`/salary-partitions`) | 4-step stepper header (Income, Wallets, Recipients, Rules), step forms, Go Back / Next, Activate Split Rule | Existing `api.updateMe`, `api.createWallet`, `api.createBeneficiary`/`api.resolveAccount`, `api.addRule`/`api.activateRule`. Map existing 5-step logic to Figma 4 steps; keep current data flow. It opens over the dashboard backdrop on desktop. |
| 6 | `dashboard.png`, `dashboard-cashflow.png`, `dashboard-activity.png`, `dashboard-full.png` | Dashboard | `DashboardPage.tsx` (`/dashboard`) | Top nav shell, dark hero (greeting, date, Export, + Create Wallet), notification carousel card, 4 stat cards (Salary Account Balance with copy, Split Allocation, Total in Wallets, Expected Next Split Run + fund status), cash flow chart card with range selector, salary partition donut card, Recent Activity & Splits table, Wallets list | `api.dashboard()`, `api.exportStatement('csv')`, links to `/wallets`, `/activity`, `/rules`, `/salary-partitions`, `/profile`. Data from existing `Dashboard` type. Fund status: `salary_awaited` / next date. |
| 7 | `create-wallet-modal.png` | Create New Wallet modal | Shared `WalletFormModal` used by `WalletsPage` and Dashboard `+ Create Wallet` | Name, category, target amount, accent color, `No Targeted Amount` checkbox, Save / Create Rule | `api.createWallet`, then optional redirect to rule modal with wallet preselected. Backend has no accent color: derive color from category/wallet id so it is stable across reloads. |
| 8 | `create-split-rule-modal.png` | Create Split Rule modal | Shared `RuleFormModal` used by `RulesPage` and dashboard | Rule name, priority, destination cards (Wallet / Beneficiary), destination select, fixed/percentage toggle, value, Activate Split Rule | `api.wallets`, `api.beneficiaries`, `api.banks`, `api.addRule`, `api.activateRule`, `api.updateRule`. Enforce KYC gate message from `kyc_required`. |
| 9 | `transactions.png` | Transactions page | `ActivityPage.tsx` (`/activity`), label "Transactions" in nav | Page title + breadcrumb, `Export Statement CSV`, search + filter chips `All / Wallet / Beneficiary`, table (checkbox, Reference, Destination, Category, Date, Status, Amount, chevron), footer count + pagination, row detail drawer | `api.transactions({ q, type, status, wallet_id, beneficiary_id, from, to, limit, offset })`, `api.transaction(id)` for detail, `api.exportStatement('csv')`, `api.receipt(id)`. Keep split runs tab or move under "Split runs" filter. |
| 10 | `destinations.png` | Destinations page | `WalletsPage.tsx` + `BeneficiariesPage.tsx` (keep `/wallets` and `/beneficiaries` URLs; nav `Destination` goes to `/wallets`) | Tabs `Wallets` / `Beneficiary`, `+ Create Wallet`, wallet cards (tinted tile, name, category, amount, target, progress bar, created date, View wallet), `All Wallet Activity` table with search + `All / Money In / Money Out`, pagination | `api.wallets`, `api.walletActivity(id)`, `api.beneficiaries`, `api.createWallet`, `api.updateWallet`, `api.deleteWallet`, `api.moveWalletToSalary`. Beneficiary tab reuses current beneficiary flows and API. |
| 11 | `split-rules.png` | Split Rules page | `RulesPage.tsx` (`/rules`) | Title + breadcrumb, `+ Add New Rule`, summary banner (Monthly Salary Overview, Total Allocated, Salary Account Remainder, progress bar with legend), `All Salary Rules` table (rule name, destination, method, date created, allocated this month, edit/pause/delete icons), search + `All / Active / Paused`, run preview | `api.rules(status)`, `api.wallets`, `api.beneficiaries`, `api.previewSplit`, `api.runNow`, `api.activateRule`, `api.pauseRule`, `api.resumeRule`, `api.deleteRule`, `api.addRule`, `api.updateRule`. "Allocated this month" needs backend addition (section 6). |
| 12 | `profile-settings.png` | Profile & Setting page | `ProfilePages.tsx` (`/profile`), keep `/profile/...` sub-routes working | Left card: avatar, name, tier, Account ID, member since, Change profile photo, Account Details (masked/visible account number, bank), Wallets list, Help; right cards: Personal details (first/last name, email, phone), Salary Income Source (employer, monthly salary, expected payday), Notifications (tabs Push/SMS/Email toggles), Security (password, Change password) | `api.me`, `api.updateMe`, `api.notifications`, `api.updateNotifications`, `api.changePassword`, `api.wallets`. Save buttons per section. No photo upload API: keep initials avatar, hide or explain "Change profile photo" if not supported. |
| 13 | `profile-menu.png` | Profile dropdown | New `ProfileMenu` in top nav | Avatar chip; dropdown card with name, account number, bank, `Log out`, `View Profile` | `useAuth().logout`, navigate `/login`; `/profile`; account number from dashboard or virtual account API. |
| 14 | `welcome` backdrop etc. | Live updates | Existing `live.tsx` | Toasts stay; refresh data on `money.updated` / `admin.updated` | No change. |

## 5. Component plan

New folder `web/src/components/web/` for desktop components. Reuse icons from `ProfileIcons.tsx`; add missing icons there.

1. `WebShell.tsx`
   - Sticky white top bar: `Logo`, primary nav (`Dashboard` `/dashboard`, `Transactions` `/activity`, `Destination` `/wallets`, `Split Rules` `/rules`), search button, bell button, `ProfileMenu`.
   - `Logo`: blue circular mark with white slash + "PaySplit" wordmark. Reuse on landing and auth.
   - `ProfileMenu`: click outside and Escape close; keyboard focusable.
   - Renders `<main className="web-main">` with max-width wrap.
   - Search button opens `SearchDialog`: one input, filters pages plus calls `api.transactions({ q })`, `api.wallets`, `api.rules` and shows results. If not built in Phase 1, hide until Phase 8 (no dead buttons).
   - Bell button links to `/profile/notifications` (or opens dashboard notification list).
   - Mobile breakpoint: on <= 600px keep existing `MobileShell` pages; `WebShell` only wraps desktop pages, or renders a simple top bar with back navigation. Decide per page during its phase; mobile behavior must keep working.
2. `web/Modal.tsx`: overlay, backdrop blur, focus trap, Escape close, scroll lock, title + close X, footer slot. Reuse for auth, wallet, rule, KYC, partition flows.
3. `web/StatCard.tsx`: label, icon/link chevron, big amount or date, subtext (e.g. `6 Split running`, `↑ 72% of Salary`), optional right chip (`Unavailable`).
4. `web/CashflowChart.tsx`: upgrade from `DashboardPage` SVG. Positive bars up, negative bars down (allocation out vs in), dashed zero line, month labels, y ticks, point tooltip, `Wallets` and `Beneficiaries` legend, range selector (6 months / custom). Use real `data.cashflow`; show empty state when no data.
5. `web/PartitionDonut.tsx`: 2-segment donut (blue savings, dark transfers) with center `Salary Remaining`, amount, `% Left`, and two footer links (Wallets, Beneficiaries).
6. `web/ActivityTable.tsx`: shared table for dashboard recent activity, transactions, wallet activity. Props: rows, columns config, selectable checkboxes, row click, search/filter slot, footer with count and pagination. Data mapping for reference, destination, category, status pill, signed amount (blue for incoming, red for outgoing), date.
7. `web/WalletCard.tsx`: tinted card by color, icon tile, name, category, balance, target and progress bar, created date, View wallet link. Derive color class from category: Savings green, Emergency orange, Investment purple, default blue.
8. `web/WalletFormModal.tsx` and `web/RuleFormModal.tsx`: Figma field layout, validation messages, loading states, wired to existing API logic; extract form logic out of pages so page and dashboard modal share it.
9. `web/ProfileLayout.tsx`: two-column profile page for `/profile`.
10. `web/DataStates.tsx`: skeletons/spinners, empty states, inline errors consistent with Figma.

CSS: append a `/* ===== Web desktop design ===== */` section in `web/src/styles.css` near the end. Add `--web-*` tokens in `:root`. Use new `.web-*` classes. Do not alter existing mobile classes unless a fix is needed and checked on mobile widths.

## 6. Small backend additions needed

Keep these minimal and covered by existing Go tests.

1. **Transaction count for pagination** (`FR-22`, Transactions page footer `Showing X of Y`, pagination):
   - `store.ListTransactions` returns rows only. Add `CountTransactions(ctx, userID, filter)` and the same for admin list (`CountAdminTransactions`).
   - Return `{"transactions": [...], "total": N}` from `GET /transactions` and `GET /admin/transactions`. Existing clients ignore extra fields.
2. **Allocated this month per rule** (`FR-17`, Split Rules table):
   - Add `allocated_this_month_kobo` to `SplitRule` from `ListRulesFiltered` (sum of successful `split_allocations.amount_kobo` for that rule in current UTC month), or compute from `GET /split-rules/{id}` history on the client. Prefer the SQL aggregate so the list needs one request.
3. **Wallet accent color (optional)**:
   - No column exists. First version: derive color on the client from category/id (stable). If the user wants the saved accent color in `Create New Wallet`, add migration `020_wallet_accent_color.sql`, `accent_color` to wallets table/API. Decide before Phase 4.
4. **Profile photo (optional)**:
   - No storage or upload route. Keep initials avatar. Do not show a broken upload control; if the Figma control stays, label it "Photo coming soon" or omit it.
5. **Dashboard split count**:
   - Derive from active rules count (`api.rules('active')`) or add `active_rule_count` and `target_wallet_count` to dashboard payload if client calls get heavy. Client derivation is fine first.

Do not change auth, ledger, split execution or transfer logic for this UI work.

## 7. Phased steps

Each phase: read the images for that phase again, implement, then run checks and a visual check. Do not start a phase until the previous one builds.

### Phase 0 — Readiness
1. Re-read the landing, auth, dashboard, transactions, destinations, split rules, profile, and modal images in full.
2. Add `--web-*` tokens and base `.web-*` layout styles at the end of `styles.css`.
3. Build `Logo`, `WebShell`, `ProfileMenu`, `Modal`, `web/DataStates.tsx`.
4. Check `npm run typecheck` and `npm run build`.

### Phase 1 — Landing and auth
1. Add `LandingPage` at `/` for logged-out users; keep logged-in redirect in `HomeRedirect`.
2. Restyle `LoginPage`, `RegisterPage`, `VerifyEmailPage`, `PasswordPages` to the modal-over-landing design using `Modal`/existing auth state.
3. Wire all links: `Get Started` → `/register`, `Login` → `/login`, close → `/`, verify → `/welcome`, unverified login → `/verify`, register → `/verify`.
4. Check mobile width: forms become full-width page, no overflow.

### Phase 2 — Desktop shell and Dashboard
1. Wrap customer routes with `WebShell` on desktop (keep `MobileShell` at <= 600px; use one conditional shell component so page content stays shared).
2. Rebuild `DashboardPage` layout to match `dashboard*.png`: hero, notification carousel, stat cards, cashflow chart, donut, recent activity table, wallets list, create wallet and create rule modal triggers.
3. Keep existing loading, error, `next_step` prompt, `salary_awaited` alert, live refresh, copy account.
4. Wire `Export` (CSV statement), `Create Wallet` (`WalletFormModal`), `View Full Ledger` (`/activity`), `See rules` (`/rules`), wallet rows (`/wallets`).
5. Check `dashboard-full.png` for the complete page proportions.

### Phase 3 — Transactions
1. Extend backend with transaction total count (section 6.1) and add Go tests.
2. Rebuild `/activity` to `transactions.png`: title, breadcrumb, CSV export, search, tabs/filters `All / Wallet / Beneficiary`, table with checkboxes/chevrons/pagination, row detail drawer (reference, provider ref, fee, failure reason, refund/status, receipt download).
3. Keep split runs accessible (tab or filter). Live refresh on `money.updated`.
4. Check empty state and narrow mobile layout.

### Phase 4 — Destinations (Wallets and Beneficiary)
1. Rebuild `/wallets` to `destinations.png` with `Wallets` and `Beneficiary` tabs, wallet cards, wallet activity table with search and direction filter, create/edit wallet modal, wallet detail actions (move to salary, edit, delete).
2. Reuse beneficiary add/edit/resolve account logic from `BeneficiariesPage`; keep `/beneficiaries` route working and link the tab to it or render the component inside the tab.
3. Add derived wallet color tiles; decide on saved accent color (section 6.3).
4. Keep delete confirmation, insufficient balance errors, live refresh.

### Phase 5 — Split Rules
1. Add `allocated_this_month_kobo` to rules list (section 6.2) with tests.
2. Rebuild `/rules` to `split-rules.png`: summary banner + progress bar legend by destination/wallet, rules table with search and `All / Active / Paused` tabs, row actions edit/pause/resume/delete, add rule modal, run preview and Run Now.
3. Preserve KYC gate messaging and percent total validation errors.

### Phase 6 — Profile and settings
1. Rebuild `/profile` to `profile-settings.png` with left profile card and right sections. Use existing endpoints; save per section; notification tabs map to existing email/push/SMS preferences.
2. Keep `/profile/password`, `/profile/notifications`, `/profile/account-details` routes redirecting or showing the matching section.
3. Link profile chip menu `View Profile` and `Log out`.

### Phase 7 — Onboarding, KYC and Salary Partitions
1. Restyle `WelcomePage` modal, `KYCPage` steps and approved modal, `SalaryPartitionsPage` 4-step modal to match Figma images.
2. Desktop: these open over the dashboard backdrop. Mobile: existing full-screen flow.
3. Keep all validation, step resume logic, Nigeria-only KYC, BVN/NIN selection, face-check flow and post-activation behaviour.
4. Keep top nav breadcrumbs and back links consistent.

### Phase 8 — Polish and verification
1. Review each page at 1440px, 1280px, 1024px and 390px against its images. Re-read the image before each comparison.
2. Keyboard and focus check on modals, profile menu, search dialog; labels on all inputs.
3. Empty, loading, error and pending states on every table and card.
4. `npm run typecheck`, `npm run build`, `go build ./...`, `go vet ./...`, `go test ./...` when backend changed.
5. Optionally start the dev server with the local API and compare screenshots; report what was checked and what was not.
6. Do not delete old CSS classes until mobile width is checked.

## 8. Risks and decisions to confirm

- **Landing content**: About PaySplit, Blog, Contact have no pages. Use non-dead behaviour (small info dialog or in-page section) or ask for copy.
- **Store badges**: no mobile app exists. Keep visual but non-linking, or ask if they should link elsewhere.
- **Profile photo and wallet accent color**: no backend fields yet. Client fallback unless the user wants new columns.
- **Mobile vs desktop duplication**: keep one data source per page; branch layout with CSS/components to avoid two copies of business logic.
- **Pagination count**: needs the small backend change in section 6.1.
- **Transaction "Destination" and "Category" columns**: map `wallet_id` / `beneficiary_id` / `type` to names and categories. The transaction API returns IDs only; use loaded wallets/beneficiaries to resolve names. If a destination is deleted, fall back to memo/reference.
- **Date range picker**: Figma chart has `Dec 01 - Dec 09`; wire to available `cashflow` months first. Full date range can be added after the base chart matches.

## 9. Definition of done per screen

- Layout and spacing match the Figma image at desktop width.
- Every button and link works and calls the real API or navigates to a real route.
- Loading, empty, error and pending states exist.
- Mobile width still works.
- `npm run typecheck` and `npm run build` pass.
- The image was re-read before coding and the final comparison was viewed, not assumed.
