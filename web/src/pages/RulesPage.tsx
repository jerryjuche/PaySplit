import { useEffect, useMemo, useState } from 'react'
import { api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { Bank, SplitPreview, SplitRule, Wallet } from '../types'
import { koboToNaira, nairaToKobo, titleCase } from '../ui'
import {
  AdminBreadcrumb,
  FilterTabs,
  Pagination,
  Pill,
  SearchBox,
  dateTimeRows,
  txStatusLabel,
} from '../components/adminUi'
import {
  IconClose,
  IconPencil,
  IconTrash,
} from '../components/AdminIcons'

type Draft = {
  name: string
  destination: 'save' | 'transfer' | 'bills'
  allocation_method: 'percentage' | 'fixed'
  percent: string
  amount: string
  priority: string
  wallet_id: string
  account_name: string
  account_number: string
  bank_code: string
  bank_name: string
  active: boolean
}

function draftFromRule(rule?: SplitRule): Draft {
  return {
    name: rule?.name ?? '',
    destination: rule?.destination ?? 'save',
    allocation_method: rule?.allocation_method ?? 'percentage',
    percent: rule?.allocation_method === 'percentage' ? String(rule.value_bps / 100) : '',
    amount: rule?.allocation_method === 'fixed' ? String((rule.amount_kobo ?? 0) / 100) : '',
    priority: String(rule?.priority ?? ''),
    wallet_id: rule?.wallet_id ?? '',
    account_name: rule?.account_name ?? '',
    account_number: rule?.account_number ?? '',
    bank_code: rule?.bank_code ?? '',
    bank_name: rule?.bank_name ?? '',
    active: rule?.active ?? false,
  }
}

export function RulesPage() {
  const { user } = useAuth()
  const [rules, setRules] = useState<SplitRule[]>([])
  const [wallets, setWallets] = useState<Wallet[]>([])
  const [banks, setBanks] = useState<Bank[]>([])
  const [testMode, setTestMode] = useState(false)
  const [preview, setPreview] = useState<SplitPreview | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [previewing, setPreviewing] = useState(false)
  const [running, setRunning] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [editing, setEditing] = useState<SplitRule | 'new' | null>(null)
  const [draft, setDraft] = useState<Draft>(draftFromRule())
  const [resolving, setResolving] = useState(false)
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState('all')
  const [page, setPage] = useState(1)

  async function load() {
    try {
      const [rulesRes, walletsRes, banksRes] = await Promise.all([
        api.rules(),
        api.wallets(),
        api.banks().catch(() => ({ banks: [] as Bank[], test_mode: false })),
      ])
      setRules(rulesRes.rules)
      setWallets(walletsRes.wallets)
      setBanks(banksRes.banks)
      setTestMode(Boolean(banksRes.test_mode))
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load split rules.')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
  }, [])

  useLiveEvent(() => {
    void load()
    void loadPreview()
  }, 'money.updated')

  async function loadPreview() {
    setPreviewing(true)
    try {
      const res = await api.previewSplit()
      setPreview(res.preview)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not preview this salary split.')
    } finally {
      setPreviewing(false)
    }
  }

  useEffect(() => {
    if (!loading) void loadPreview()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loading, rules.length])

  const activePercent = useMemo(
    () =>
      rules
        .filter((rule) => rule.active && rule.allocation_method === 'percentage')
        .reduce((sum, rule) => sum + rule.value_bps, 0) / 100,
    [rules],
  )
  const activeCount = rules.filter((rule) => rule.active).length

  function openNew() {
    setError('')
    setNotice('')
    setDraft(draftFromRule())
    setEditing('new')
  }

  function openEdit(rule: SplitRule) {
    setError('')
    setNotice('')
    setDraft(draftFromRule(rule))
    setEditing(rule)
  }

  function closeEditor() {
    if (busy) return
    setEditing(null)
    setError('')
  }

  async function resolveAccount() {
    if (draft.account_number.length !== 10 || !draft.bank_code) {
      setError('Enter a 10-digit account number and choose a bank first.')
      return
    }
    setError('')
    setResolving(true)
    try {
      const res = await api.resolveAccount(draft.account_number, draft.bank_code)
      setDraft((d) => ({ ...d, account_name: res.account.account_name }))
      setNotice('Account resolved.')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not resolve that account.')
    } finally {
      setResolving(false)
    }
  }

  async function save(event: React.FormEvent) {
    event.preventDefault()
    setError('')
    setNotice('')
    const isFixed = draft.allocation_method === 'fixed'
    const valueBps = Math.round(Number(draft.percent || 0) * 100)
    const amountKobo = nairaToKobo(draft.amount)
    const bank = banks.find((item) => item.code === draft.bank_code)
    const status: SplitRule['status'] = draft.active ? 'active' : 'draft'
    const payload = {
      name: draft.name.trim(),
      destination: draft.destination,
      allocation_method: draft.allocation_method,
      value_bps: isFixed ? 0 : valueBps,
      amount_kobo: isFixed ? amountKobo : 0,
      priority: Number(draft.priority) || 1,
      wallet_id: draft.destination === 'save' ? draft.wallet_id : '',
      account_name: draft.destination === 'save' ? '' : draft.account_name.trim(),
      account_number: draft.destination === 'save' ? '' : draft.account_number.trim(),
      bank_code: draft.destination === 'save' ? '' : draft.bank_code,
      bank_name: draft.destination === 'save' ? '' : bank?.name ?? draft.bank_name,
      status,
      active: draft.active,
    }

    if (!isFixed && (valueBps <= 0 || valueBps > 10000)) {
      setError('Enter a percentage between 0.01% and 100%.')
      return
    }
    if (isFixed && amountKobo <= 0) {
      setError('Enter a fixed amount greater than zero.')
      return
    }
    if (draft.destination !== 'save' && (!payload.account_number || !payload.bank_code)) {
      setError('Transfers and bills need an account number and bank.')
      return
    }

    setBusy(true)
    try {
      if (editing === 'new') {
        await api.addRule(payload as SplitRule)
        setNotice('Rule added.')
      } else if (editing) {
        await api.updateRule(editing.id, payload)
        setNotice('Rule updated.')
      }
      setEditing(null)
      await load()
      await loadPreview()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save the rule.')
    } finally {
      setBusy(false)
    }
  }

  async function toggle(rule: SplitRule) {
    setError('')
    setNotice('')
    setBusy(true)
    try {
      if (rule.active) await api.pauseRule(rule.id)
      else if (rule.status === 'paused') await api.resumeRule(rule.id)
      else await api.activateRule(rule.id)
      setNotice(rule.active ? 'Rule paused.' : 'Rule activated.')
      await load()
      await loadPreview()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not change the rule status.')
    } finally {
      setBusy(false)
    }
  }

  async function remove(rule: SplitRule) {
    if (!window.confirm(`Delete "${rule.name}"?`)) return
    setError('')
    setNotice('')
    setBusy(true)
    try {
      await api.deleteRule(rule.id)
      setNotice('Rule deleted.')
      await load()
      await loadPreview()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not delete the rule.')
    } finally {
      setBusy(false)
    }
  }

  async function runNow() {
    if (!window.confirm('Split the available salary using your active rules now?')) return
    setError('')
    setNotice('')
    setRunning(true)
    try {
      const res = await api.runNow(crypto.randomUUID())
      const amount = koboToNaira(res.run.allocated_kobo)
      setNotice(`Split complete: ${amount} allocated${res.run.skipped ? `, ${res.run.skipped} rule(s) skipped` : ''}.`)
      await loadPreview()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not run the split.')
    } finally {
      setRunning(false)
    }
  }

  const filtered = rules
    .slice()
    .sort((a, b) => a.priority - b.priority)
    .filter((rule) => {
      const q = search.trim().toLowerCase()
      if (filter === 'active' && !rule.active) return false
      if (filter === 'paused' && rule.status !== 'paused') return false
      if (!q) return true
      return [rule.name, rule.destination, rule.bank_name, rule.account_name].join(' ').toLowerCase().includes(q)
    })

  const PAGE = 10
  const pageCount = Math.max(1, Math.ceil(filtered.length / PAGE))
  const safePage = Math.min(page, pageCount)
  const visible = filtered.slice((safePage - 1) * PAGE, safePage * PAGE)

  useEffect(() => {
    setPage(1)
  }, [search, filter])

  const sheetNode = editing ? (
    <div className="adm-modal-backdrop" role="presentation" onMouseDown={closeEditor}>
      <div
        className="adm-modal c-rule-modal"
        role="dialog"
        aria-modal="true"
        aria-label={editing === 'new' ? 'Add a split rule' : 'Edit split rule'}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="adm-modal-head">
          <h2>{editing === 'new' ? 'Create Split Rule' : 'Edit Split Rule'}</h2>
          <button type="button" className="adm-icon-btn" aria-label="Close" onClick={closeEditor}>
            <IconClose size={16} />
          </button>
        </div>
        {notice ? <div className="adm-alert success">{notice}</div> : null}
        {error ? <div className="adm-alert danger">{error}</div> : null}
        <form className="adm-form-stack" onSubmit={save}>
          <label className="adm-field">
            <span>Rule Name *</span>
            <input
              value={draft.name}
              onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))}
              placeholder="e.g Payment for gbese"
              required
            />
          </label>
          <div className="adm-field-grid two">
            <label className="adm-field">
              <span>Priority</span>
              <input
                type="number"
                min={1}
                max={10}
                value={draft.priority}
                onChange={(e) => setDraft((d) => ({ ...d, priority: e.target.value }))}
              />
            </label>
            <label className="adm-field">
              <span>Destination Type *</span>
              <select
                value={draft.destination}
                onChange={(e) => setDraft((d) => ({ ...d, destination: e.target.value as Draft['destination'] }))}
                disabled={editing !== 'new'}
              >
                <option value="save">Move to Wallet</option>
                <option value="transfer">Send to Beneficiary</option>
                <option value="bills">Pay a bill</option>
              </select>
            </label>
          </div>

          {draft.destination === 'save' ? (
            <label className="adm-field">
              <span>Select Wallet *</span>
              <select
                value={draft.wallet_id}
                onChange={(e) => setDraft((d) => ({ ...d, wallet_id: e.target.value }))}
              >
                <option value="">Default savings wallet</option>
                {wallets.map((wallet) => (
                  <option key={wallet.id} value={wallet.id}>
                    {wallet.name} (current bal: {koboToNaira(wallet.balance_kobo)})
                  </option>
                ))}
              </select>
            </label>
          ) : (
            <>
              <label className="adm-field">
                <span>Bank</span>
                <select
                  value={draft.bank_code}
                  onChange={(e) => {
                    const bank = banks.find((item) => item.code === e.target.value)
                    setDraft((d) => ({ ...d, bank_code: e.target.value, bank_name: bank?.name ?? '' }))
                  }}
                  required
                >
                  <option value="">Choose a bank</option>
                  {banks.map((bank) => (
                    <option key={`${bank.code}-${bank.slug}`} value={bank.code}>
                      {bank.name}
                    </option>
                  ))}
                </select>
              </label>
              {testMode ? (
                <p className="adm-muted">Test mode: choose Zenith Bank (057) with account 1000000001 for sandbox payouts.</p>
              ) : null}
              <label className="adm-field">
                <span>Account Number</span>
                <input
                  inputMode="numeric"
                  maxLength={10}
                  value={draft.account_number}
                  onChange={(e) => setDraft((d) => ({ ...d, account_number: e.target.value.replace(/\D/g, '') }))}
                  placeholder="0123456789"
                  required
                />
              </label>
              <button type="button" className="adm-btn ghost sm" onClick={resolveAccount} disabled={resolving}>
                {resolving ? 'Resolving…' : draft.account_name ? `Verified: ${draft.account_name}` : 'Resolve account'}
              </button>
              <label className="adm-field">
                <span>Account Name</span>
                <input
                  value={draft.account_name}
                  onChange={(e) => setDraft((d) => ({ ...d, account_name: e.target.value }))}
                  placeholder="Resolved name"
                  required
                />
              </label>
            </>
          )}

          <div className="adm-field-grid two">
            <label className="adm-field">
              <span>Allocation Method</span>
              <select
                value={draft.allocation_method}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, allocation_method: e.target.value as Draft['allocation_method'] }))
                }
              >
                <option value="percentage">Percentage (%)</option>
                <option value="fixed">Fixed Amount (₦)</option>
              </select>
            </label>
            {draft.allocation_method === 'percentage' ? (
              <label className="adm-field">
                <span>Value *</span>
                <input
                  inputMode="decimal"
                  value={draft.percent}
                  onChange={(e) => setDraft((d) => ({ ...d, percent: e.target.value }))}
                  placeholder="e.g. 10"
                  required
                />
              </label>
            ) : (
              <label className="adm-field">
                <span>Value *</span>
                <input
                  inputMode="decimal"
                  value={draft.amount}
                  onChange={(e) => setDraft((d) => ({ ...d, amount: e.target.value }))}
                  placeholder="e.g. ₦30,000"
                  required
                />
              </label>
            )}
          </div>
          <p className="adm-muted">{activePercent.toFixed(2)}% active by percentage right now.</p>

          <label className="mn-toggle-row">
            <span>
              <strong>Activate immediately</strong>
              <small>Requires verified identity and email.</small>
            </span>
            <span className="pf-switch">
              <input
                type="checkbox"
                checked={draft.active}
                onChange={(e) => setDraft((d) => ({ ...d, active: e.target.checked }))}
                aria-label="Activate immediately"
              />
              <span />
            </span>
          </label>

          <div className="adm-modal-actions">
            <button type="button" className="adm-btn ghost" onClick={closeEditor} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="adm-btn primary" disabled={busy}>
              {busy ? 'Saving…' : editing === 'new' ? 'Save Rule' : 'Save Changes'}
            </button>
          </div>
        </form>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <div className="c-page">
        <div className="adm-loading inline">
          <span className="adm-spinner" /> Loading split rules…
        </div>
      </div>
    )
  }

  return (
    <>
      <div className="c-rules-mobile">
        <h1 className="crm-title">Split Rules</h1>

        <section className="crm-progress-card">
          <div className="crm-progress-head">
            <span>Allocation Progress</span>
            <strong>{activePercent.toFixed(0)}% of Salary</strong>
          </div>
          <div className="crm-progress-bar">
            {rules
              .filter((r) => r.active)
              .map((rule, i) => {
                const width = rule.allocation_method === 'percentage' ? rule.value_bps / 100 : 0
                if (width <= 0) return null
                return (
                  <span
                    key={rule.id}
                    className={`crm-seg crm-seg-${i % 4}`}
                    style={{ width: `${width}%` }}
                    title={rule.name}
                  />
                )
              })}
            <span className="crm-seg-remainder" style={{ width: `${Math.max(0, 100 - activePercent)}%` }} />
          </div>
          <div className="crm-legend">
            {rules.filter((r) => r.active).slice(0, 6).map((rule, i) => (
              <span key={rule.id}>
                <i className={`crm-dot crm-seg-${i % 4}`} /> {rule.name}
              </span>
            ))}
            <span>
              <i className="crm-dot crm-dot-remainder" /> Spend Balance
            </span>
          </div>
        </section>

        <div className="crm-metrics">
          <div className="crm-metric">
            <span>Monthly Salary Baseline</span>
            <strong>{koboToNaira(preview?.salary_available_kobo ?? 0)}</strong>
          </div>
          <div className="crm-metric">
            <span>Spend Account Remainder</span>
            <strong className="green">{koboToNaira(preview?.remainder_kobo ?? 0)}</strong>
          </div>
          <div className="crm-metric">
            <span>Total Allocated</span>
            <strong>{koboToNaira(preview?.allocated_kobo ?? 0)}</strong>
          </div>
          <div className="crm-metric">
            <span>Total Unallocated</span>
            <strong>{koboToNaira(preview?.remainder_kobo ?? 0)}</strong>
          </div>
        </div>

        <div className="crm-rules-head">
          <h2>Salary Rules</h2>
          <div className="crm-filters">
            {[
              { key: 'all', label: 'All' },
              { key: 'active', label: 'Active' },
              { key: 'paused', label: 'Paused' },
            ].map((tab) => (
              <button
                key={tab.key}
                type="button"
                className={filter === tab.key ? 'active' : ''}
                onClick={() => setFilter(tab.key)}
              >
                {tab.label}
              </button>
            ))}
          </div>
          <button type="button" className="crm-add" onClick={openNew}>
            + Add New Rule
          </button>
        </div>

        <div className="crm-rule-list">
          {visible.length === 0 ? (
            <div className="adm-empty">{rules.length === 0 ? 'No rules yet. Create your first split rule.' : 'No rules match the filter.'}</div>
          ) : (
            visible.map((rule) => {
              const status = txStatusLabel(rule.status)
              return (
                <div key={rule.id} className="crm-rule-card">
                  <div className="crm-rule-left">
                    <strong>{rule.name}</strong>
                    <em>
                      {rule.destination === 'save' ? 'Wallet' : rule.destination === 'transfer' ? 'Beneficiary Account' : 'Bills'}
                    </em>
                  </div>
                  <div className="crm-rule-right">
                    <span className="crm-badge">{rule.allocation_method === 'fixed' ? 'Fixed Amount' : 'Percentage'}</span>
                    <button type="button" className="crm-chevron" onClick={() => openEdit(rule)} aria-label={`Edit ${rule.name}`}>
                      ›
                    </button>
                  </div>
                </div>
              )
            })
          )}
        </div>
      </div>

      <div className="c-rules-desktop">
        <div className="c-page">
          <div className="c-page-head">
            <div>
              <h1>Split Rules</h1>
          <AdminBreadcrumb items={[{ label: 'Dashboard', to: '/dashboard' }, { label: 'Split Rules' }]} />
        </div>
        <button type="button" className="adm-btn primary" onClick={openNew}>
          + Create Split Rule
        </button>
      </div>

      {notice && !editing ? <div className="adm-alert success">{notice}</div> : null}
      {error && !editing ? <div className="adm-alert danger">{error}</div> : null}
      {user?.kyc_status !== 'approved' ? (
        <div className="adm-alert warning">Identity verification is required before a rule can be active.</div>
      ) : null}
      {!user?.email_verified ? (
        <div className="adm-alert warning">Verify your email to edit rules.</div>
      ) : null}

      <section className="c-card c-rules-banner">
        <div className="c-rules-banner-left">
          <h2>
            You have {activeCount} active split rule{activeCount === 1 ? '' : 's'}
          </h2>
          <p>
            Total allocated: {activePercent.toFixed(2)}% of monthly salary ·{' '}
            {activePercent > 100 ? 'Over 100% — pause a rule' : 'Within limit'}
          </p>
        </div>
        <div className="c-rules-banner-actions">
          <button type="button" className="adm-btn primary" onClick={() => void runNow()} disabled={running || activeCount === 0}>
            {running ? 'Splitting…' : 'Split Now'}
          </button>
          <button type="button" className="adm-btn ghost" onClick={openNew}>
            + Create Split Rule
          </button>
        </div>
      </section>

      <div className="c-stat-grid four">
        <div className="c-stat-card">
          <div className="c-stat-head">
            <span>Active percentage</span>
          </div>
          <strong className={`c-stat-value ${activePercent > 100 ? 'danger' : ''}`}>{activePercent.toFixed(2)}%</strong>
          <div className="c-stat-note">
            <span>{activePercent > 100 ? 'Over 100%' : 'of salary by percentage'}</span>
          </div>
        </div>
        <div className="c-stat-card">
          <div className="c-stat-head">
            <span>Active rules</span>
          </div>
          <strong className="c-stat-value">{activeCount}</strong>
          <div className="c-stat-note">
            <span>of {rules.length} total rules</span>
          </div>
        </div>
        <div className="c-stat-card">
          <div className="c-stat-head">
            <span>Salary available</span>
          </div>
          <strong className="c-stat-value small">{koboToNaira(preview?.salary_available_kobo ?? 0)}</strong>
          <div className="c-stat-note">
            <span>{preview ? `${preview.items.length} planned allocations` : 'No preview'}</span>
          </div>
        </div>
        <div className="c-stat-card">
          <div className="c-stat-head">
            <span>Priority order</span>
          </div>
          <strong className="c-stat-value">1 → 10</strong>
          <div className="c-stat-note">
            <span>Lower runs first</span>
          </div>
        </div>
      </div>

      <section className="c-panel">
        <div className="c-panel-head">
          <h2>All Salary Rules</h2>
          <div className="c-panel-tools">
            <SearchBox value={search} onChange={setSearch} placeholder="Search" />
            <FilterTabs
              tabs={[
                { key: 'all', label: 'All' },
                { key: 'active', label: 'Active' },
                { key: 'paused', label: 'Paused' },
              ]}
              value={filter}
              onChange={setFilter}
            />
          </div>
        </div>
        {visible.length === 0 ? (
          <div className="adm-empty">
            {rules.length === 0 ? 'No rules yet. Create your first split rule.' : 'No rules match the filter.'}
          </div>
        ) : (
          <div className="c-table-wrap">
            <table className="c-table">
              <thead>
                <tr>
                  <th>Rule Name</th>
                  <th>Destination Type</th>
                  <th>Priority</th>
                  <th>Method</th>
                  <th>Value</th>
                  <th>Status</th>
                  <th className="right">Actions</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((rule) => {
                  const status = txStatusLabel(rule.status)
                  return (
                    <tr key={rule.id}>
                      <td>
                        <strong>{rule.name}</strong>
                        {rule.wallet_id || rule.bank_name ? (
                          <div className="adm-muted small">
                            {rule.wallet_id ? 'Wallet rule' : rule.bank_name}
                            {rule.account_name ? ` · ${rule.account_name}` : ''}
                          </div>
                        ) : null}
                      </td>
                      <td>
                        <span className="adm-cat-pill">
                          {rule.destination === 'save' ? 'Move to Wallet' : rule.destination === 'transfer' ? 'Send to Beneficiary' : 'Pay a bill'}
                        </span>
                      </td>
                      <td>{rule.priority}</td>
                      <td>{titleCase(rule.allocation_method)}</td>
                      <td className="adm-strong">
                        {rule.allocation_method === 'fixed' ? koboToNaira(rule.amount_kobo ?? 0) : `${(rule.value_bps / 100).toFixed(2)}%`}
                      </td>
                      <td>
                        <Pill tone={status.tone}>{status.label}</Pill>
                      </td>
                      <td className="right">
                        <div className="adm-row-actions">
                          <button type="button" className="adm-eye" aria-label={`Edit ${rule.name}`} onClick={() => openEdit(rule)}>
                            <IconPencil size={16} />
                          </button>
                          <button
                            type="button"
                            className="adm-eye"
                            aria-label={rule.active ? `Pause ${rule.name}` : `Activate ${rule.name}`}
                            onClick={() => void toggle(rule)}
                            disabled={busy}
                          >
                            <span className="adm-mini-glyph">{rule.active ? '⏸' : '▶'}</span>
                          </button>
                          <button
                            type="button"
                            className="adm-eye danger"
                            aria-label={`Delete ${rule.name}`}
                            onClick={() => void remove(rule)}
                            disabled={busy}
                          >
                            <IconTrash size={16} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
        <div className="c-panel-foot">
          <span>Showing {visible.length} of {filtered.length} rules</span>
          <Pagination page={safePage} pageCount={pageCount} onChange={setPage} />
        </div>
      </section>

      <section className="c-card">
        <div className="c-card-head">
          <h2>Run Preview</h2>
          <button type="button" className="adm-btn ghost sm" onClick={() => void loadPreview()} disabled={previewing}>
            {previewing ? 'Refreshing…' : 'Refresh'}
          </button>
        </div>
        {!preview || preview.items.length === 0 ? (
          <div className="adm-empty">The preview appears when you have active rules and salary available.</div>
        ) : (
          <div className="c-preview-body">
            <div className="c-preview-total">
              <span>Salary available</span>
              <strong>{koboToNaira(preview.salary_available_kobo)}</strong>
            </div>
            <div className="c-preview-list">
              {preview.items.map((item, index) => (
                <div className="c-preview-row" key={`${item.rule_id ?? item.name}-${index}`}>
                  <span className={`c-preview-dot ${item.status === 'skipped' ? 'danger' : 'success'}`} />
                  <div className="c-preview-grow">
                    <strong>{item.name}</strong>
                    <span className="adm-muted small">
                      {item.allocation_method === 'fixed' ? 'Fixed amount' : `${(item.value_bps / 100).toFixed(2)}%`}
                      {item.status === 'skipped' ? ` · ${titleCase(item.skip_reason ?? 'skipped')}` : ''}
                    </span>
                  </div>
                  <span className="adm-strong">{koboToNaira(item.amount_kobo)}</span>
                </div>
              ))}
            </div>
            <div className="c-preview-summary">
              <div>
                <span className="adm-muted">Allocated</span>
                <strong>{koboToNaira(preview.allocated_kobo)}</strong>
              </div>
              <div>
                <span className="adm-muted">Left in salary</span>
                <strong>{koboToNaira(preview.remainder_kobo)}</strong>
              </div>
            </div>
            <button
              type="button"
              className="adm-btn primary"
              onClick={() => void runNow()}
              disabled={running || activeCount === 0 || preview.salary_available_kobo <= 0}
            >
              {running ? 'Splitting…' : 'Split Now'}
            </button>
            <p className="adm-muted small">Run now uses an idempotency key; a repeated tap cannot send a transfer twice.</p>
          </div>
        )}
      </section>

      <section className="c-card">
        <h2>How it works</h2>
        <ol className="c-steps-list">
          <li>Percentage rules are calculated from the salary amount.</li>
          <li>Fixed rules take their exact amount when enough remains.</li>
          <li>When money runs out, remaining rules are skipped and shown in history.</li>
          <li>Active percentages must not exceed 100%.</li>
        </ol>
      </section>

    </div>
      </div>
      {sheetNode}
    </>
  )
}
