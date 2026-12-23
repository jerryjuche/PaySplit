import type {
  AdminOverview,
  AdminRunSummary,
  AdminTransaction,
  AdminTransfer,
  AdminUserDetail,
  AdminUserListItem,
  AuthResponse,
  Bank,
  Beneficiary,
  Dashboard,
  KYCInitiate,
  KYCStatus,
  PayinIntent,
  ReconciliationSummary,
  RunNowResult,
  SplitPreview,
  SplitRule,
  SplitRun,
  SplitRunSummary,
  Tokens,
  Transaction,
  User,
  VirtualAccount,
  Wallet,
} from './types'

const BASE = '/api'
const STORAGE_KEY = 'paysplit.tokens'

export class ApiError extends Error {
  status: number
  code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export function loadTokens(): Tokens | null {
  const raw = localStorage.getItem(STORAGE_KEY)
  if (!raw) return null
  try {
    return JSON.parse(raw) as Tokens
  } catch {
    localStorage.removeItem(STORAGE_KEY)
    return null
  }
}

export function saveTokens(tokens: Tokens | null) {
  if (tokens) localStorage.setItem(STORAGE_KEY, JSON.stringify(tokens))
  else localStorage.removeItem(STORAGE_KEY)
}

function authHeader(): Record<string, string> {
  const tokens = loadTokens()
  return tokens?.access_token ? { Authorization: `Bearer ${tokens.access_token}` } : {}
}

function toApiError(status: number, payload: unknown): ApiError {
  const body = (payload ?? {}) as {
    error?: string | { code?: string; message?: string }
    code?: string
    message?: string
  }
  const nested = typeof body.error === 'object' && body.error !== null ? body.error : undefined
  const code =
    nested?.code ?? (typeof body.error === 'string' ? body.error : undefined) ?? body.code ?? `http_${status}`
  const message =
    nested?.message ??
    body.message ??
    (typeof payload === 'string' && payload.trim() ? payload : `Request failed (${status})`)
  return new ApiError(status, code, message)
}

async function parseResponse<T>(res: Response): Promise<T> {
  const text = await res.text()
  let payload: unknown = null
  if (text) {
    try {
      payload = JSON.parse(text)
    } catch {
      payload = text
    }
  }
  if (!res.ok) throw toApiError(res.status, payload)
  return payload as T
}

async function rawRequest<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json')
  for (const [key, value] of Object.entries(authHeader())) headers.set(key, value)
  const res = await fetch(BASE + path, { ...init, headers })
  return parseResponse<T>(res)
}

let refreshInFlight: Promise<boolean> | null = null

async function refreshTokens(): Promise<boolean> {
  const tokens = loadTokens()
  if (!tokens?.refresh_token) return false
  if (!refreshInFlight) {
    refreshInFlight = (async () => {
      try {
        const res = await rawRequest<{ tokens: Tokens }>('/auth/refresh', {
          method: 'POST',
          body: JSON.stringify({ refresh_token: tokens.refresh_token }),
        })
        saveTokens(res.tokens)
        return true
      } catch {
        saveTokens(null)
        return false
      } finally {
        refreshInFlight = null
      }
    })()
  }
  return refreshInFlight
}

async function request<T>(path: string, init: RequestInit = {}, retry = true): Promise<T> {
  try {
    return await rawRequest<T>(path, init)
  } catch (err) {
    if (
      retry &&
      err instanceof ApiError &&
      err.status === 401 &&
      !path.startsWith('/auth/login') &&
      !path.startsWith('/auth/register') &&
      !path.startsWith('/auth/refresh') &&
      (await refreshTokens())
    ) {
      return request<T>(path, init, false)
    }
    throw err
  }
}

async function fetchBlob(path: string, retry = true): Promise<Blob> {
  const headers = new Headers()
  for (const [key, value] of Object.entries(authHeader())) headers.set(key, value)
  const res = await fetch(BASE + path, { headers })
  if (res.status === 401 && retry && (await refreshTokens())) {
    return fetchBlob(path, false)
  }
  if (!res.ok) {
    const text = await res.text().catch(() => '')
    let payload: unknown = null
    if (text) {
      try {
        payload = JSON.parse(text)
      } catch {
        payload = text
      }
    }
    throw toApiError(res.status, payload)
  }
  return res.blob()
}

function query(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') search.set(key, String(value))
  }
  const out = search.toString()
  return out ? `?${out}` : ''
}

export type RegisterInput = {
  email: string
  password: string
  confirm_password: string
  first_name: string
  last_name: string
  phone?: string
}

export const api = {
  register(input: RegisterInput) {
    return request<AuthResponse>('/auth/register', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },
  login(email: string, password: string) {
    return request<AuthResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    })
  },
  logout() {
    const tokens = loadTokens()
    saveTokens(null)
    if (!tokens?.refresh_token) return Promise.resolve()
    return request<unknown>('/auth/logout', {
      method: 'POST',
      body: JSON.stringify({ refresh_token: tokens.refresh_token }),
    }).catch(() => undefined)
  },
  me() {
    return request<{ user: User }>('/me')
  },
  loginAdmin(email: string, password: string) {
    return request<AuthResponse>('/admin/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    })
  },
  updateMe(input: Partial<User>) {
    return request<{ user: User }>('/users/profile', { method: 'PATCH', body: JSON.stringify(input) })
  },
  changePassword(current_password: string, new_password: string) {
    return request<{ status: string }>('/users/password', {
      method: 'PATCH',
      body: JSON.stringify({ current_password, new_password }),
    })
  },
  verifyEmail(email: string, code: string) {
    return request<{ user: User }>('/auth/verify-email', {
      method: 'POST',
      body: JSON.stringify({ email, code }),
    })
  },
  resendVerification(email: string) {
    return request<unknown>('/auth/resend-verification', {
      method: 'POST',
      body: JSON.stringify({ email }),
    })
  },
  forgotPassword(email: string) {
    return request<{ status: string }>('/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email }),
    })
  },
  resetPassword(token: string, new_password: string) {
    return request<{ status: string }>('/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({ token, new_password }),
    })
  },
  dashboard() {
    return request<{ dashboard: Dashboard }>('/dashboard')
  },
  virtualAccount() {
    return request<{ virtual_account: VirtualAccount }>('/virtual-account')
  },
  createVirtualAccount(input: { id_type: 'bvn' | 'nin'; id_number: string }) {
    return request<{ virtual_account: VirtualAccount }>('/virtual-account', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },
  kycStatus() {
    return request<KYCStatus>('/kyc/status')
  },
  initiateKYC() {
    return request<KYCInitiate>('/kyc/initiate', {
      method: 'POST',
      body: JSON.stringify({}),
    })
  },
  refreshKYC() {
    return request<KYCStatus>('/kyc/refresh', { method: 'POST' })
  },
  verifyKYC(input: { id_type: 'bvn' | 'nin'; id_number: string }) {
    return request<{ status: string; widget_ref: string; id_check_status: string; liveness_status: string }>(
      '/kyc/verify',
      { method: 'POST', body: JSON.stringify(input) },
    )
  },
  systemStatus() {
    return fetch('/readyz').then((res) => parseResponse<SystemStatus>(res))
  },
  wallets() {
    return request<{ wallets: Wallet[] }>('/wallets')
  },
  createWallet(input: { name: string; category: string; target_amount_kobo?: number; description?: string }) {
    return request<{ wallet: Wallet }>('/wallets', { method: 'POST', body: JSON.stringify(input) })
  },
  updateWallet(id: string, input: Partial<Wallet>) {
    return request<{ wallet: Wallet }>(`/wallets/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(input),
    })
  },
  deleteWallet(id: string) {
    return request<unknown>(`/wallets/${id}`, { method: 'DELETE' })
  },
  walletActivity(id: string, limit = 50) {
    return request<{ transactions: Transaction[] }>(`/transactions${query({ wallet_id: id, limit })}`)
  },
  fundWallet(id: string, amount_kobo: number, idempotencyKey: string) {
    return request<{ movement: { wallet_id: string; amount_kobo: number; status: string; replayed: boolean } }>(
      `/wallets/${id}/allocate`,
      { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify({ amount_kobo }) },
    )
  },
  moveWalletToSalary(id: string, amount_kobo: number, idempotencyKey: string) {
    return request<{ movement: { wallet_id: string; amount_kobo: number; status: string; replayed: boolean } }>(
      `/wallets/${id}/move-to-salary`,
      { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: JSON.stringify({ amount_kobo }) },
    )
  },
  rules(status = 'all') {
    return request<{ rules: SplitRule[] }>(`/split-rules${query({ status })}`)
  },
  replaceRules(rules: SplitRule[]) {
    return request<{ rules: SplitRule[] }>('/split-rules', {
      method: 'PUT',
      body: JSON.stringify({ rules }),
    })
  },
  addRule(rule: SplitRule) {
    return request<{ rule: SplitRule }>('/split-rules', {
      method: 'POST',
      body: JSON.stringify(rule),
    })
  },
  updateRule(id: string, patch: Partial<SplitRule>) {
    return request<{ rule: SplitRule }>(`/split-rules/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    })
  },
  deleteRule(id: string) {
    return request<unknown>(`/split-rules/${id}`, { method: 'DELETE' })
  },
  activateRule(id: string) {
    return request<{ rule: SplitRule }>(`/split-rules/${id}/activate`, {
      method: 'POST',
      body: JSON.stringify({ confirm: true }),
    })
  },
  pauseRule(id: string) {
    return request<{ rule: SplitRule }>(`/split-rules/${id}/pause`, { method: 'POST' })
  },
  resumeRule(id: string) {
    return request<{ rule: SplitRule }>(`/split-rules/${id}/resume`, { method: 'POST' })
  },
  previewSplit() {
    return request<{ preview: SplitPreview }>('/splits/run-now/preview')
  },
  runNow(idempotencyKey: string) {
    return request<{ run: RunNowResult }>('/splits/run-now', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
    })
  },
  splitHistory() {
    return request<{ runs: SplitRunSummary[] }>('/splits/history')
  },
  splitRun(id: string) {
    return request<{ run: SplitRun }>(`/splits/history/${id}`)
  },
  exportStatement(format: 'csv' | 'pdf' = 'csv', params: { from?: string; to?: string } = {}) {
    return fetchBlob(`/statements/export${query({ format, ...params })}`)
  },
  receipt(id: string) {
    return fetchBlob(`/transactions/${id}/receipt`)
  },
  banks() {
    return request<{ banks: Bank[]; test_mode?: boolean }>('/banks')
  },
  resolveAccount(account_number: string, bank_code: string) {
    return request<{ account: { account_number: string; account_name: string; bank_code: string } }>(
      '/banks/resolve',
      { method: 'POST', body: JSON.stringify({ account_number, bank_code }) },
    )
  },
  beneficiaries() {
    return request<{ beneficiaries: Beneficiary[] }>('/beneficiaries')
  },
  createBeneficiary(input: {
    name: string
    category: string
    narration?: string
    bank_code: string
    bank_name: string
    account_number: string
  }) {
    return request<{ beneficiary: Beneficiary }>('/beneficiaries', {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },
  updateBeneficiary(id: string, input: { name: string; category: string; narration?: string }) {
    return request<{ beneficiary: Beneficiary }>(`/beneficiaries/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(input),
    })
  },
  deleteBeneficiary(id: string) {
    return request<unknown>(`/beneficiaries/${id}`, { method: 'DELETE' })
  },
  createBeneficiaryRule(
    id: string,
    input: {
      name?: string
      destination?: 'transfer' | 'bills'
      allocation_method: 'percentage' | 'fixed'
      value_bps?: number
      amount_kobo?: number
      priority?: number
    },
  ) {
    return request<{ rule: SplitRule }>(`/beneficiaries/${id}/split-rule`, {
      method: 'POST',
      body: JSON.stringify(input),
    })
  },
  transactions(params: Record<string, string | number | undefined> = {}) {
    return request<{ transactions: Transaction[] }>(`/transactions${query(params)}`)
  },
  transaction(id: string) {
    return request<{ transaction: Transaction }>(`/transactions/${id}`)
  },
  notifications() {
    return request<{ notifications: NotificationPrefs }>('/users/notifications')
  },
  updateNotifications(input: NotificationPrefs) {
    return request<{ notifications: NotificationPrefs }>('/users/notifications', {
      method: 'PATCH',
      body: JSON.stringify(input),
    })
  },
  markNotificationsRead(ids: string[], read = true) {
    return request<{ ok: boolean; read: boolean }>('/notifications/read', {
      method: 'POST',
      body: JSON.stringify({ ids, read }),
    })
  },
  adminOverview() {
    return request<{ overview: AdminOverview }>('/admin/overview')
  },
  adminUsers(params: { q?: string; kyc_status?: string; limit?: number; offset?: number } = {}) {
    return request<{ users: AdminUserListItem[]; total: number }>(`/admin/users${query(params)}`)
  },
  adminProfile() {
    return request<{ user: User }>('/admin/profile')
  },
  adminUpdateProfile(input: { first_name?: string; last_name?: string; phone?: string; full_name?: string }) {
    return request<{ user: User }>('/admin/profile', { method: 'PATCH', body: JSON.stringify(input) })
  },
  adminUser(id: string) {
    return request<{ user: AdminUserDetail }>(`/admin/users/${id}`)
  },
  adminApproveKYC(id: string) {
    return request<{ status: string; user: User }>(`/admin/users/${id}/kyc/approve`, { method: 'POST' })
  },
  adminDeleteBeneficiary(userId: string, beneficiaryId: string) {
    return request<void>(`/admin/users/${userId}/beneficiaries/${beneficiaryId}`, { method: 'DELETE' })
  },
  adminDeleteUser(id: string) {
    return request<void>(`/admin/users/${id}`, { method: 'DELETE' })
  },
  adminPayins() {
    return request<{ payins: PayinIntent[] }>('/admin/pay-ins')
  },
  adminPayouts(params: { status?: string; limit?: number } = {}) {
    return request<{ payouts: AdminTransfer[] }>(`/admin/payouts${query(params)}`)
  },
  adminTransactions(
    params: {
      user_id?: string
      limit?: number
      type?: string
      status?: string
      q?: string
      from?: string
      to?: string
    } = {},
  ) {
    return request<{ transactions: AdminTransaction[] }>(`/admin/transactions${query(params)}`)
  },
  adminRuns(params: { limit?: number; offset?: number } = {}) {
    return request<{ runs: AdminRunSummary[] }>(`/admin/runs${query(params)}`)
  },
  adminRunDetail(id: string) {
    return request<{ run: SplitRun }>(`/admin/runs/${id}`)
  },
  adminReconciliation() {
    return request<{ reconciliation: ReconciliationSummary }>('/admin/reconciliation')
  },
  adminRepairRuns() {
    return request<{ repaired: number }>('/admin/reconciliation/repair', { method: 'POST' })
  },
  adminCreatePayin(user_id: string, amount_kobo: number, idempotencyKey: string) {
    return request<{ payin: PayinIntent; checkout_url: string }>('/admin/pay-ins', {
      method: 'POST',
      headers: { 'Idempotency-Key': idempotencyKey },
      body: JSON.stringify({ user_id, amount_kobo }),
    })
  },
  adminSimulatePayin(id: string) {
    return request<{ status: string; payin_id: string }>(`/admin/pay-ins/${id}/simulate`, { method: 'POST' })
  },
  adminForgotPassword(email: string) {
    return request<{ status: string }>('/admin/auth/forgot-password', {
      method: 'POST',
      body: JSON.stringify({ email }),
    })
  },
  adminResetPassword(token: string, new_password: string) {
    return request<{ status: string }>('/admin/auth/reset-password', {
      method: 'POST',
      body: JSON.stringify({ token, new_password }),
    })
  },
  adminChangePassword(current_password: string, new_password: string) {
    return request<{ status?: string }>('/admin/password', {
      method: 'PATCH',
      body: JSON.stringify({ current_password, new_password }),
    })
  },
  deleteAccount() {
    return request<void>('/auth/delete', { method: 'DELETE' })
  },
}

export type SystemStatus = {
  status: string
  database: string
  paystack: string
  kyc: string
  sandbox_tools_enabled: boolean
  env: string
}

export type NotificationPrefs = {
  email_salary: boolean
  email_splits: boolean
  email_transfers: boolean
  email_receipts: boolean
  notify_push: boolean
  notify_sms: boolean
}
