import { Fragment, useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { api } from '../api'
import { useAuth } from '../auth'
import type { Beneficiary, SplitPreview, SplitRule, VirtualAccount, Wallet } from '../types'
import { MobileShell } from '../components/MobileShell'
import { CopyIcon } from '../components/ProfileIcons'
import { koboToNaira, nairaToKobo } from '../ui'

const steps = ['Income', 'Link Account', 'Wallets', 'Recipients', 'Rules']

const walletCategories = ['Savings', 'Rent', 'Utilities', 'Education', 'Emergency', 'Family', 'Personal', 'Other']

function StepIcon({ index }: { index: number }) {
  const props = {
    width: 17,
    height: 17,
    viewBox: '0 0 24 24',
    fill: 'none',
    stroke: 'currentColor',
    strokeWidth: 1.8,
    strokeLinecap: 'round' as const,
    strokeLinejoin: 'round' as const,
  }
  if (index === 0) {
    return (
      <svg {...props}>
        <rect x="3" y="7" width="18" height="12" rx="2.5" />
        <path d="M3 11h18" />
        <path d="M16 15h2" />
      </svg>
    )
  }
  if (index === 1) {
    return (
      <svg {...props}>
        <path d="m3 9 9-5 9 5" />
        <path d="M5 10v7M9 10v7M15 10v7M19 10v7" />
        <path d="M3 20h18" />
      </svg>
    )
  }
  if (index === 2) {
    return (
      <svg {...props}>
        <rect x="4" y="10" width="16" height="10" rx="2" />
        <path d="M8 10V7a4 4 0 0 1 8 0v3" />
      </svg>
    )
  }
  if (index === 3) {
    return (
      <svg {...props}>
        <path d="M4 12h14" />
        <path d="m13 7 5 5-5 5" />
        <path d="M20 5v14" />
      </svg>
    )
  }
  return (
    <svg {...props}>
      <path d="M20 6 9 17l-5-5" />
    </svg>
  )
}

export function SalaryPartitionsPage() {
  const { user, setUser, refreshUser } = useAuth()
  const navigate = useNavigate()
  const [step, setStep] = useState(1)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [savingId, setSavingId] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [activated, setActivated] = useState(false)

  const [employer, setEmployer] = useState(user?.employer ?? '')
  const [monthlySalary, setMonthlySalary] = useState(
    user?.monthly_salary_kobo ? String(user.monthly_salary_kobo / 100) : '',
  )
  const [payday, setPayday] = useState(user?.expected_salary_day ? String(user.expected_salary_day) : '')

  const [va, setVa] = useState<VirtualAccount | null>(null)
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [beneficiaries, setBeneficiaries] = useState<Beneficiary[]>([])
  const [rules, setRules] = useState<SplitRule[]>([])
  const [preview, setPreview] = useState<SplitPreview | null>(null)
  const [previewing, setPreviewing] = useState(false)

  const [idType, setIdType] = useState<'bvn' | 'nin'>('bvn')
  const [idNumber, setIdNumber] = useState('')
  const [creatingVa, setCreatingVa] = useState(false)

  const [walletFormOpen, setWalletFormOpen] = useState(false)
  const [walletForm, setWalletForm] = useState({ name: '', category: 'Savings', target: '' })
  const [walletPct, setWalletPct] = useState<Record<string, string>>({})
  const [benPct, setBenPct] = useState<Record<string, string>>({})
  const [copied, setCopied] = useState(false)

  async function loadAll() {
    try {
      const [vaRes, walletsRes, benRes, rulesRes] = await Promise.all([
        api.virtualAccount().catch(() => ({ virtual_account: null })),
        api.wallets().catch(() => ({ wallets: [] as Wallet[] })),
        api.beneficiaries().catch(() => ({ beneficiaries: [] as Beneficiary[] })),
        api.rules().catch(() => ({ rules: [] as SplitRule[] })),
      ])
      setVa(vaRes.virtual_account ?? null)
      setWallets(walletsRes.wallets)
      setBeneficiaries(benRes.beneficiaries)
      setRules(rulesRes.rules)

      const wp: Record<string, string> = {}
      for (const wallet of walletsRes.wallets) {
        const rule = rulesRes.rules.find((r) => r.destination === 'save' && r.wallet_id === wallet.id)
        if (rule) wp[wallet.id] = String(rule.value_bps / 100)
      }
      setWalletPct(wp)

      const bp: Record<string, string> = {}
      for (const b of benRes.beneficiaries) {
        const rule = rulesRes.rules.find(
          (r) => r.destination !== 'save' && r.account_name === b.account_name && r.bank_code === b.bank_code,
        )
        if (rule) bp[b.id] = String(rule.value_bps / 100)
      }
      setBenPct(bp)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load your salary setup.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadAll()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  useEffect(() => {
    if (step === 5 && !activated) void loadPreview()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [step, activated])

  async function loadPreview() {
    setPreviewing(true)
    try {
      const res = await api.previewSplit()
      setPreview(res.preview)
    } catch {
      setPreview(null)
    } finally {
      setPreviewing(false)
    }
  }

  function goTo(next: number) {
    setError('')
    setNotice('')
    setStep(Math.min(5, Math.max(1, next)))
  }

  function handleBack() {
    if (activated) {
      navigate('/dashboard')
      return
    }
    if (step > 1) goTo(step - 1)
    else navigate('/dashboard')
  }

  async function saveIncome(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (user && !user.email_verified) {
      setError('Verify your email before you save your salary setup.')
      return
    }
    if (!employer.trim()) {
      setError('Enter your employer name.')
      return
    }
    const kobo = nairaToKobo(monthlySalary)
    if (kobo <= 0) {
      setError('Enter your monthly salary amount.')
      return
    }
    if (!payday) {
      setError('Select your expected payday.')
      return
    }
    setBusy(true)
    try {
      const res = await api.updateMe({
        employer: employer.trim(),
        monthly_salary_kobo: kobo,
        expected_salary_day: Number(payday),
      })
      setUser(res.user)
      goTo(2)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save your salary income source.')
    } finally {
      setBusy(false)
    }
  }

  async function createSalaryAccount(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    if (idNumber.length !== 11) {
      setError(`Enter your 11-digit ${idType === 'bvn' ? 'BVN' : 'NIN'}.`)
      return
    }
    setCreatingVa(true)
    try {
      const res = await api.createVirtualAccount({ id_type: idType, id_number: idNumber })
      setVa(res.virtual_account)
      setIdNumber('')
      setNotice('Your salary account is ready.')
      await refreshUser()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create your salary account.')
    } finally {
      setCreatingVa(false)
    }
  }

  async function copyAccount() {
    if (!va) return
    try {
      await navigator.clipboard.writeText(va.account_number)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }

  async function createWallet(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    if (!walletForm.name.trim()) {
      setError('Enter a wallet name.')
      return
    }
    setBusy(true)
    try {
      const res = await api.createWallet({
        name: walletForm.name.trim(),
        category: walletForm.category,
        target_amount_kobo: nairaToKobo(walletForm.target),
      })
      setWalletForm({ name: '', category: 'Savings', target: '' })
      setWalletFormOpen(false)
      setNotice(`${res.wallet.name} is ready.`)
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not create the wallet.')
    } finally {
      setBusy(false)
    }
  }

  async function saveWalletRule(wallet: Wallet) {
    setError('')
    setNotice('')
    const pct = Number(walletPct[wallet.id] ?? '')
    if (!Number.isFinite(pct) || pct <= 0 || pct > 100) {
      setError(`Enter a percentage from 0.01 to 100 for ${wallet.name}.`)
      return
    }
    setSavingId(wallet.id)
    try {
      const existing = rules.find((r) => r.destination === 'save' && r.wallet_id === wallet.id)
      const bps = Math.round(pct * 100)
      if (existing) {
        await api.updateRule(existing.id, {
          name: wallet.name,
          allocation_method: 'percentage',
          value_bps: bps,
          amount_kobo: 0,
        })
        setNotice(`${wallet.name} updated.`)
      } else {
        await api.addRule({
          name: wallet.name,
          destination: 'save',
          allocation_method: 'percentage',
          value_bps: bps,
          amount_kobo: 0,
          priority: Math.min(rules.length + 1, 10),
          wallet_id: wallet.id,
          status: 'draft',
          active: false,
        } as SplitRule)
        setNotice(`${wallet.name} added to your salary split.`)
      }
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save this savings rule.')
    } finally {
      setSavingId('')
    }
  }

  async function saveBeneficiaryRule(beneficiary: Beneficiary) {
    setError('')
    setNotice('')
    const pct = Number(benPct[beneficiary.id] ?? '')
    if (!Number.isFinite(pct) || pct <= 0 || pct > 100) {
      setError(`Enter a percentage from 0.01 to 100 for ${beneficiary.name}.`)
      return
    }
    setSavingId(beneficiary.id)
    try {
      const existing = rules.find(
        (r) => r.destination !== 'save' && r.account_name === beneficiary.account_name && r.bank_code === beneficiary.bank_code,
      )
      const bps = Math.round(pct * 100)
      if (existing) {
        await api.updateRule(existing.id, { allocation_method: 'percentage', value_bps: bps, amount_kobo: 0 })
        setNotice(`${beneficiary.name} updated.`)
      } else {
        await api.createBeneficiaryRule(beneficiary.id, {
          allocation_method: 'percentage',
          value_bps: bps,
          destination: 'transfer',
        })
        setNotice(`${beneficiary.name} added to your salary split.`)
      }
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save this transfer rule.')
    } finally {
      setSavingId('')
    }
  }

  async function removeRule(rule: SplitRule) {
    if (!window.confirm(`Remove "${rule.name}" from your salary split?`)) return
    setError('')
    setNotice('')
    setSavingId(rule.id)
    try {
      await api.deleteRule(rule.id)
      setNotice(`${rule.name} removed.`)
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not remove this rule.')
    } finally {
      setSavingId('')
    }
  }

  const salaryKobo = user?.monthly_salary_kobo ?? 0
  let savingsPlanned = 0
  let transfersPlanned = 0
  for (const rule of rules) {
    const amount =
      rule.allocation_method === 'fixed' ? rule.amount_kobo ?? 0 : Math.round((salaryKobo * rule.value_bps) / 10000)
    if (rule.destination === 'save') savingsPlanned += amount
    else transfersPlanned += amount
  }
  const remainderPlanned = Math.max(salaryKobo - savingsPlanned - transfersPlanned, 0)
  const totalPercent =
    rules.filter((rule) => rule.allocation_method === 'percentage').reduce((sum, rule) => sum + rule.value_bps, 0) / 100

  async function activate() {
    setError('')
    setNotice('')
    if (rules.length === 0) {
      setError('Add at least one savings vault or beneficiary rule before you activate.')
      return
    }
    if (totalPercent > 100) {
      setError('Your split percentages add up to more than 100%. Lower a percentage before you activate.')
      return
    }
    setBusy(true)
    try {
      for (const rule of rules) {
        if (!rule.active || rule.status !== 'active') await api.activateRule(rule.id)
      }
      setActivated(true)
      await refreshUser()
      await loadAll()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not activate your salary partitions.')
    } finally {
      setBusy(false)
    }
  }

  if (loading) {
    return (
      <div className="adm-modal-backdrop"><div className="adm-modal c-setup-modal"><div className="c-setup-body"><div className="adm-loading inline"><span className="adm-spinner" /> Loading your salary setup…</div></div></div></div>
    )
  }

  if (activated) {
    return (
      <div className="adm-modal-backdrop"><div className="adm-modal c-setup-modal"><div className="c-setup-body">
        <div className="sp-success">
          <div className="sp-success-icon" aria-hidden="true">
            <StepIcon index={4} />
          </div>
          <h1>Salary Partitions Active</h1>
          <p>Your salary will now be split automatically each time it lands in your salary account.</p>
          <div className="sp-summary">
            <div>
              <span>Monthly Salary</span>
              <strong>{koboToNaira(salaryKobo)}</strong>
            </div>
            <div>
              <span>Savings Vaults</span>
              <strong>{koboToNaira(savingsPlanned)}</strong>
            </div>
            <div>
              <span>Transfers &amp; Bills</span>
              <strong>{koboToNaira(transfersPlanned)}</strong>
            </div>
            <div>
              <span>Left for Living</span>
              <strong>{koboToNaira(remainderPlanned)}</strong>
            </div>
          </div>
          <button
            type="button"
            className="p-btn"
            onClick={() => navigate('/dashboard', { state: { notice: 'Salary partitions activated.' } })}
          >
            Go to Dashboard
          </button>
        </div>
      </div></div></div>
    )
  }

  return (
    <div className="adm-modal-backdrop"><div className="adm-modal c-setup-modal"><div className="c-setup-body">
      <div className="sp-heading">
        <h1>Configure your Salary Partitions</h1>
        <p>Complete 5 steps to activate automated payroll distribution.</p>
      </div>

      <div className="sp-stepper" role="list" aria-label="Salary partition steps">
        {steps.map((label, index) => {
          const number = index + 1
          const state = number < step ? 'done' : number === step ? 'active' : ''
          return (
            <Fragment key={label}>
              <span className={`sp-step ${state}`} role="listitem" aria-label={`Step ${number}: ${label}`} title={label}>
                {number < step ? <StepIcon index={4} /> : <StepIcon index={index} />}
              </span>
              {index < steps.length - 1 ? <span className={`sp-step-line ${number < step ? 'done' : ''}`} /> : null}
            </Fragment>
          )
        })}
      </div>

      {notice ? <div className="pf-banner">{notice}</div> : null}
      {error ? <div className="pf-banner error">{error}</div> : null}
      {user && !user.email_verified && step === 1 ? (
        <div className="pf-banner error">
          Verify your email before you save your salary setup. <Link to="/verify">Verify email</Link>
        </div>
      ) : null}

      {step === 1 ? (
        <form className="pf-form sp-step-body" onSubmit={saveIncome}>
          <h2 className="sp-section-title">Salary Income Source</h2>
          <label className="pf-field">
            <span>Employer</span>
            <input value={employer} onChange={(e) => setEmployer(e.target.value)} placeholder="e.g. Talent Nation" required />
          </label>
          <label className="pf-field">
            <span>Monthly Salary Amount</span>
            <input
              value={monthlySalary}
              onChange={(e) => setMonthlySalary(e.target.value.replace(/[^\d,.]/g, ''))}
              inputMode="decimal"
              placeholder="e.g. 850,000"
              required
            />
          </label>
          <label className="pf-field">
            <span>Expected Payday of Month</span>
            <select value={payday} onChange={(e) => setPayday(e.target.value)} required>
              <option value="">Select</option>
              {Array.from({ length: 31 }, (_, i) => i + 1).map((day) => (
                <option key={day} value={day}>
                  Day {day}
                </option>
              ))}
            </select>
          </label>
          <button type="submit" className="p-btn sp-next-btn" disabled={busy}>
            {busy ? 'Saving…' : 'Next'}
          </button>
        </form>
      ) : null}

      {step === 2 ? (
        <div className="sp-step-body">
          <h2 className="sp-section-title">Salary Account</h2>
          {va ? (
            <>
              <div className="sp-account-card">
                <div className="sp-account-head">
                  <span>Your salary account</span>
                  <button type="button" className="pf-copy-btn" aria-label="Copy account number" onClick={copyAccount}>
                    <CopyIcon size={18} />
                  </button>
                </div>
                <strong className="sp-account-number">{va.account_number}</strong>
                <span className="sp-account-meta">
                  {va.bank_name} · {va.account_name}
                </span>
                {copied ? <em className="sp-copied">Copied</em> : null}
              </div>
              <p className="m-soft-note">Share this account number with your employer to receive your salary.</p>
              <button type="button" className="p-btn sp-next-btn" onClick={() => goTo(3)}>
                Next
              </button>
            </>
          ) : user?.kyc_status === 'approved' ? (
            <form className="pf-form" onSubmit={createSalaryAccount}>
              <p className="m-soft-note">
                Add your BVN or NIN so we can open your dedicated salary account. We do not store the full number.
              </p>
              <label className="pf-field">
                <span>Identity Type</span>
                <select
                  value={idType}
                  onChange={(e) => {
                    setIdType(e.target.value as 'bvn' | 'nin')
                    setIdNumber('')
                  }}
                >
                  <option value="bvn">BVN — Bank Verification Number</option>
                  <option value="nin">NIN — National Identification Number</option>
                </select>
              </label>
              <label className="pf-field">
                <span>{idType === 'bvn' ? 'BVN Number' : 'NIN Number'}</span>
                <input
                  value={idNumber}
                  onChange={(e) => setIdNumber(e.target.value.replace(/\D/g, '').slice(0, 11))}
                  inputMode="numeric"
                  placeholder={idType === 'bvn' ? '22222222222' : '70123456789'}
                />
              </label>
              <button type="submit" className="p-btn sp-next-btn" disabled={creatingVa || idNumber.length !== 11}>
                {creatingVa ? 'Creating…' : 'Create Salary Account'}
              </button>
            </form>
          ) : (
            <>
              <p className="m-soft-note">
                Verify your identity first to open your salary account. You need an approved BVN or NIN and face check.
              </p>
              <Link to="/kyc" className="p-btn sp-next-btn">
                Go to Verification
              </Link>
            </>
          )}
        </div>
      ) : null}

      {step === 3 ? (
        <div className="sp-step-body">
          <h2 className="sp-section-title">Savings Vaults</h2>
          <p className="m-soft-note">Create a vault, then set the percentage of your salary to move into it each payday.</p>
          {wallets.length === 0 && !walletFormOpen ? (
            <div className="pf-empty">
              <p>You do not have a wallet yet.</p>
              <button type="button" className="p-btn pf-empty-btn" onClick={() => setWalletFormOpen(true)}>
                Create Wallet
              </button>
            </div>
          ) : null}
          {walletFormOpen ? (
            <form className="sp-inline-form" onSubmit={createWallet}>
              <label className="pf-field">
                <span>Wallet Name</span>
                <input
                  value={walletForm.name}
                  onChange={(e) => setWalletForm((f) => ({ ...f, name: e.target.value }))}
                  placeholder="e.g. Rent 2027"
                  required
                />
              </label>
              <label className="pf-field">
                <span>Category</span>
                <select
                  value={walletForm.category}
                  onChange={(e) => setWalletForm((f) => ({ ...f, category: e.target.value }))}
                >
                  {walletCategories.map((category) => (
                    <option key={category}>{category}</option>
                  ))}
                </select>
              </label>
              <label className="pf-field">
                <span>Target Amount (optional)</span>
                <input
                  value={walletForm.target}
                  onChange={(e) => setWalletForm((f) => ({ ...f, target: e.target.value.replace(/[^\d,.]/g, '') }))}
                  inputMode="decimal"
                  placeholder="e.g. 500,000"
                />
              </label>
              <div className="sp-inline-actions">
                <button type="button" className="m-btn-ghost" onClick={() => setWalletFormOpen(false)} disabled={busy}>
                  Cancel
                </button>
                <button type="submit" className="m-btn-primary" disabled={busy}>
                  {busy ? 'Creating…' : 'Save Wallet'}
                </button>
              </div>
            </form>
          ) : null}
          {wallets.length > 0 ? (
            <div className="sp-rule-list">
              {wallets.map((wallet) => {
                const rule = rules.find((r) => r.destination === 'save' && r.wallet_id === wallet.id)
                return (
                  <div className="sp-rule-card" key={wallet.id}>
                    <div className="sp-rule-top">
                      <div className="sp-rule-name">
                        <strong>{wallet.name}</strong>
                        <span>
                          {wallet.category} · {koboToNaira(wallet.balance_kobo)}
                        </span>
                      </div>
                      {rule ? (
                        <button
                          type="button"
                          className="sp-remove"
                          onClick={() => void removeRule(rule)}
                          disabled={savingId === rule.id}
                        >
                          Remove
                        </button>
                      ) : null}
                    </div>
                    <div className="sp-rule-control">
                      <div className="sp-pct-box">
                        <input
                          value={walletPct[wallet.id] ?? ''}
                          onChange={(e) =>
                            setWalletPct((prev) => ({ ...prev, [wallet.id]: e.target.value.replace(/[^\d.]/g, '') }))
                          }
                          inputMode="decimal"
                          placeholder="0"
                          aria-label={`${wallet.name} salary percentage`}
                        />
                        <span>%</span>
                      </div>
                      <button
                        type="button"
                        className="m-btn-primary sp-rule-save"
                        onClick={() => void saveWalletRule(wallet)}
                        disabled={savingId === wallet.id}
                      >
                        {savingId === wallet.id ? 'Saving…' : rule ? 'Update' : 'Add'}
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
          ) : null}
          {wallets.length > 0 && !walletFormOpen ? (
            <button type="button" className="sp-add-link" onClick={() => setWalletFormOpen(true)}>
              + Create another wallet
            </button>
          ) : null}
          <button type="button" className="p-btn sp-next-btn" onClick={() => goTo(4)}>
            Next
          </button>
        </div>
      ) : null}

      {step === 4 ? (
        <div className="sp-step-body">
          <h2 className="sp-section-title">Transfers &amp; Bills</h2>
          <p className="m-soft-note">Choose who gets paid from your salary and set the percentage for each person.</p>
          {beneficiaries.length === 0 ? (
            <div className="pf-empty">
              <p>You have no beneficiaries yet. Add a saved account first, then set its split percentage.</p>
              <Link to="/beneficiaries" className="p-btn pf-empty-btn">
                Add Beneficiary
              </Link>
            </div>
          ) : (
            <div className="sp-rule-list">
              {beneficiaries.map((beneficiary) => {
                const rule = rules.find(
                  (r) =>
                    r.destination !== 'save' &&
                    r.account_name === beneficiary.account_name &&
                    r.bank_code === beneficiary.bank_code,
                )
                return (
                  <div className="sp-rule-card" key={beneficiary.id}>
                    <div className="sp-rule-top">
                      <div className="sp-rule-name">
                        <strong>{beneficiary.name}</strong>
                        <span>{beneficiary.bank_name}</span>
                      </div>
                      {rule ? (
                        <button
                          type="button"
                          className="sp-remove"
                          onClick={() => void removeRule(rule)}
                          disabled={savingId === rule.id}
                        >
                          Remove
                        </button>
                      ) : null}
                    </div>
                    <div className="sp-rule-control">
                      <div className="sp-pct-box">
                        <input
                          value={benPct[beneficiary.id] ?? ''}
                          onChange={(e) =>
                            setBenPct((prev) => ({ ...prev, [beneficiary.id]: e.target.value.replace(/[^\d.]/g, '') }))
                          }
                          inputMode="decimal"
                          placeholder="0"
                          aria-label={`${beneficiary.name} salary percentage`}
                        />
                        <span>%</span>
                      </div>
                      <button
                        type="button"
                        className="m-btn-primary sp-rule-save"
                        onClick={() => void saveBeneficiaryRule(beneficiary)}
                        disabled={savingId === beneficiary.id}
                      >
                        {savingId === beneficiary.id ? 'Saving…' : rule ? 'Update' : 'Add'}
                      </button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
          <Link to="/beneficiaries" className="sp-add-link">
            + Manage beneficiaries
          </Link>
          <button type="button" className="p-btn sp-next-btn" onClick={() => goTo(5)}>
            Next
          </button>
        </div>
      ) : null}

      {step === 5 ? (
        <div className="sp-step-body">
          <h2 className="sp-section-title">Review &amp; Activate</h2>
          <div className="sp-summary">
            <div>
              <span>Monthly Salary</span>
              <strong>{koboToNaira(salaryKobo)}</strong>
            </div>
            <div>
              <span>Savings Vaults</span>
              <strong>{koboToNaira(savingsPlanned)}</strong>
            </div>
            <div>
              <span>Transfers &amp; Bills</span>
              <strong>{koboToNaira(transfersPlanned)}</strong>
            </div>
            <div>
              <span>Left for Living</span>
              <strong>{koboToNaira(remainderPlanned)}</strong>
            </div>
          </div>

          {rules.length === 0 ? (
            <p className="m-soft-note">You have no split rules yet. Go back and add a vault or beneficiary.</p>
          ) : (
            <div className="sp-review-list">
              {rules.map((rule) => (
                <div className="sp-review-row" key={rule.id}>
                  <div>
                    <strong>{rule.name}</strong>
                    <span>{rule.destination === 'save' ? 'Savings Vault' : rule.bank_name || 'Transfer'}</span>
                  </div>
                  <div className="sp-review-right">
                    <strong>
                      {rule.allocation_method === 'percentage'
                        ? `${(rule.value_bps / 100).toFixed(2)}%`
                        : koboToNaira(rule.amount_kobo ?? 0)}
                    </strong>
                    <span className={`sp-rule-status ${rule.active ? 'on' : ''}`}>
                      {rule.active ? 'Active' : 'Draft'}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}

          {previewing ? <p className="m-soft-note">Loading split preview…</p> : null}
          {preview && preview.items.length > 0 ? (
            <div className="sp-preview">
              <span>Available salary now</span>
              <strong>{koboToNaira(preview.salary_available_kobo)}</strong>
              <p>{preview.items.length} rule(s) ready to run when your salary lands.</p>
            </div>
          ) : null}

          {user?.kyc_status !== 'approved' ? (
            <p className="m-soft-note">
              Activation needs an approved identity. <Link to="/kyc">Complete verification</Link> if activation fails.
            </p>
          ) : null}

          <div className="sp-footer-btns">
            <button type="button" className="adm-btn ghost" onClick={() => goTo(4)}>
              Go Back
            </button>
            <button type="button" className="p-btn sp-next-btn" onClick={() => void activate()} disabled={busy}>
              {busy ? 'Activating…' : 'Complete Setup & Launch Dashboard'}
            </button>
          </div>
        </div>
      ) : null}
    </div></div></div>
  )
}
