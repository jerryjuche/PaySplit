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
  notify_push?: boolean
  notify_sms?: boolean
  employer?: string
  monthly_salary_kobo?: number
  biometrics_enabled?: boolean
  role: string
  must_change_password: boolean
  created_at: string
}

export type LiveEvent = {
  id: number
  type: string
  payload: Record<string, unknown>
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
  total_allocated_kobo?: number
  total_moved_back_kobo?: number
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
  wallet_kobo?: number
  transfers_kobo?: number
  source?: string
  provider_ref?: string
  admin_id?: string
  admin_email?: string
  user_email?: string
  user_name?: string
  status: string
  created_at: string
  allocations: Allocation[]
}

export type AdminRunSummary = {
  id: string
  user_id: string
  user_email: string
  user_name: string
  source: string
  provider_ref: string
  admin_id?: string
  admin_email?: string
  total_kobo: number
  allocated_kobo: number
  remainder_kobo: number
  status: string
  created_at: string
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
	fee_kobo?: number
	reference: string
	provider_ref?: string
	failure_reason?: string
	memo: string
  wallet_id?: string
  beneficiary_id?: string
  split_run_id?: string
  created_at: string
}

export type AdminTransaction = Transaction & {
  user_email: string
  user_name: string
}

export type CashflowMonth = {
  month: string
  savings_kobo: number
  transfers_kobo: number
  total_kobo: number
}

export type DashboardNotification = {
  id: string
  title: string
  body: string
  created_at: string
  read: boolean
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
  partition_base_kobo: number
  savings_allocation_kobo: number
  transfers_allocation_kobo: number
  last_month_salary_kobo: number
  salary_change_percent: number
  cashflow: CashflowMonth[]
  notifications: DashboardNotification[]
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
  has_active_rule?: boolean
  next_split_date?: string
  linked_rule?: SplitRule
}

export type KYCStatus = {
  kyc_status: string
  id_check_status: string
  liveness_status: string
  id_type: string
  hosted_url: string
  next_step: string
  email_verified: boolean
  profile_complete: boolean
  country: string
  country_supported: boolean
  sandbox_mode: boolean
  sandbox_test_ids?: {
    bvn?: string
    nin?: string
  }
}

export type KYCInitiate = {
  id_type: string
  status: string
  kyc_status: string
  hosted_url: string
  sandbox_mode?: boolean
  sandbox_test_ids?: {
    bvn?: string
    nin?: string
  }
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
  virtual_account_number?: string
  virtual_bank_name?: string
  payin_eligible: boolean
  ineligible_reason: string
  total_salary_paid_kobo?: number
  last_salary_paid_at?: string
}

export type PayinIntent = {
  id: string
  user_id: string
  user_email?: string
  user_name?: string
  source: string
  amount_kobo: number
  status: string
  reference?: string
  provider_ref?: string
  checkout_url?: string
  created_by?: string
  created_at: string
}

export type AdminTransfer = {
  id: string
  user_id: string
  user_email: string
  user_name: string
  reference: string
  provider_ref?: string
  status: string
  amount_kobo: number
  account_number: string
  bank_code: string
  account_name?: string
  failure_reason?: string
  attempts: number
  split_run_id: string
  allocation_id: string
  created_at: string
  updated_at: string
}

export type SalaryPayment = {
  id: string
  provider_ref: string
  amount_kobo: number
  sender_name?: string
  status: string
  received_at: string
}

export type ReconciliationSummary = {
  global_ledger_kobo: number
  ledger_balanced: boolean
  total_users: number
  total_transfers: number
  pending_transfers: number
  processing_transfers: number
  failed_transfers: number
}

export type AdminUserDetail = {
  user: User
  kyc_records: Record<string, unknown>[]
  virtual_account?: VirtualAccount
  salary_payments: SalaryPayment[]
  transactions?: Transaction[]
  wallets: Wallet[]
  beneficiaries: Beneficiary[]
  split_rules: SplitRule[]
  split_runs: SplitRunSummary[]
  rule_allocated_this_month?: Record<string, number>
}
