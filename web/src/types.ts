export type User = {
  id: string
  email: string
  full_name: string
  first_name: string
  last_name: string
  phone?: string
  country?: string
  kyc_status: string
  email_verified: boolean
  expected_salary_day?: number
  notify_salary: boolean
  notify_splits: boolean
  notify_transfers: boolean
  notify_receipts: boolean
  role: string
  must_change_password: boolean
  created_at: string
}

export type Tokens = {
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
}

export type AuthResponse = { user: User; tokens: Tokens }

export type VirtualAccount = {
  id: string
  provider: string
  account_number: string
  account_name: string
  bank_name: string
  status: string
  created_at: string
}

export type Wallet = {
  id: string
  name: string
  category: string
  target_amount_kobo: number
  description: string
  balance_kobo: number
  linked_split_rule_id?: string
  linked_split_rule_name?: string
  created_at: string
}

export type SplitRule = {
  id: string
  name: string
  destination: 'save' | 'transfer' | 'bills'
  allocation_method: 'percentage' | 'fixed'
  value_bps: number
  amount_kobo?: number
  priority: number
  account_name?: string
  account_number?: string
  bank_code?: string
  bank_name?: string
  wallet_id?: string
  status: 'draft' | 'active' | 'paused'
  active: boolean
  created_at?: string
}

export type Allocation = {
  id: string
  split_rule_id?: string
  destination: string
  name: string
  amount_kobo: number
  requested_kobo: number
  available_kobo: number
  status: 'success' | 'pending' | 'failed' | 'skipped'
  skip_reason?: string
  kind: string
  priority: number
  account_number?: string
  bank_code?: string
}

export type SplitRun = {
  id: string
  salary_payment_id: string
  user_id: string
  total_kobo: number
  allocated_kobo: number
  remainder_kobo: number
  status: string
  created_at: string
  allocations: Allocation[]
}

export type SplitRunSummary = Omit<SplitRun, 'allocations' | 'user_id' | 'salary_payment_id'> & {
  salary_payment_id?: string
}

export type PreviewItem = {
  rule_id?: string
  name: string
  destination: string
  allocation_method: string
  value_bps: number
  amount_kobo: number
  requested_kobo: number
  available_kobo: number
  status: string
  skip_reason?: string
  priority: number
  wallet_id?: string
  account_number?: string
  bank_code?: string
}

export type SplitPreview = {
  salary_available_kobo: number
  allocated_kobo: number
  remainder_kobo: number
  items: PreviewItem[]
}

export type RunNowResult = {
  split_run_id: string
  total_kobo: number
  allocated_kobo: number
  remainder_kobo: number
  allocations: number
  skipped: number
  status: string
  replayed: boolean
}

export type Transaction = {
  id: string
  type: string
  status: string
  amount_kobo: number
  reference: string
  memo: string
  wallet_id?: string
  beneficiary_id?: string
  split_run_id?: string
  created_at: string
}

export type Dashboard = {
  virtual_account?: VirtualAccount
  balance_kobo: number
  salary_balance_kobo: number
  total_wallet_kobo: number
  total_salary_received_kobo: number
  total_allocated_kobo: number
  recent_runs: SplitRunSummary[]
  wallets: Wallet[]
  recent_transactions: Transaction[]
  run_now_available: boolean
  email_verified: boolean
  profile_complete: boolean
  kyc_status: string
  next_step: string
  next_salary_date?: string
  next_split_date?: string
  next_salary_expected: boolean
  salary_awaited: boolean
}

export type Bank = { name: string; code: string; slug: string }

export type Beneficiary = {
  id: string
  name: string
  category: string
  narration?: string
  bank_code: string
  bank_name: string
  account_number: string
  account_name: string
  created_at: string
}

export type KYCStatus = {
  kyc_status: string
  id_check_status: string
  liveness_status: string
  widget_ref: string
  id_type: string
  provider: string
  app_id: string
  public_key: string
  widget_id: string
  provider_reference: string
  provider_ucode: string
  hosted_url: string
  next_step: string
  email_verified: boolean
  profile_complete: boolean
  country: string
  country_supported: boolean
  widget_id_configured: boolean
  sandbox_tools_enabled: boolean
  sandbox_mode: boolean
  sandbox_test_ids?: {
    bvn?: string
    nin?: string
  }
}

export type KYCInitiate = {
  widget_ref: string
  provider: string
  id_type: string
  status: string
  kyc_status: string
  hosted_url: string
  sandbox_mode?: boolean
  sandbox_test_ids?: {
    bvn?: string
    nin?: string
  }
  config: Record<string, unknown>
}

export type AdminOverview = {
  total_users: number
  verified_users: number
  unverified_users: number
  total_salary_paid_in_kobo: number
}

export type AdminUserListItem = {
  user: User
  va_status: string
  payin_eligible: boolean
  ineligible_reason: string
}

export type PayinIntent = {
  id: string
  user_id: string
  source: string
  amount_kobo: number
  status: string
  reference?: string
  provider_ref?: string
  checkout_url?: string
  created_by?: string
  created_at: string
}

export type AdminUserDetail = {
  user: User
  kyc_records: Record<string, unknown>[]
  virtual_account?: VirtualAccount
  salary_payments: unknown[]
  wallets: Wallet[]
  beneficiaries: Beneficiary[]
  split_rules: SplitRule[]
  split_runs: SplitRunSummary[]
}
