import { useEffect, useMemo, useState } from 'react'
import { api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { Bank, SplitPreview, SplitRule, Wallet } from '../types'
import { MobileShell } from '../components/MobileShell'
import { Alert, StatusBadge, formatDate, koboToNaira, nairaToKobo, titleCase } from '../ui'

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
      setNotice(
        `Split complete: ${amount} allocated${
          res.run.skipped ? `, ${res.run.skipped} rule(s) skipped` : ''
        }.`,
      )
      await loadPreview()
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not run the split.')
    } finally {
      setRunning(false)
    }
  }

  const sheetNode = editing ? (
    <div className="m-sheet-backdrop" role="presentation" onMouseDown={closeEditor}>
      <div
        className="m-sheet"
        role="dialog"
        aria-modal="true"
        aria-label={editing === 'new' ? 'Add a split rule' : 'Edit split rule'}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="m-sheet-head">
          <h2>{editing === 'new' ? 'Add a Split Rule' : 'Edit Split Rule'}</h2>
          <button type="button" className="m-sheet-close" aria-label="Close" onClick={closeEditor}>
            ×
          </button>
        </div>
        {notice ? <Alert tone="success">{notice}</Alert> : null}
        {error ? <Alert tone="danger">{error}</Alert> : null}
        <form className="pf-form" onSubmit={save}>
          <label className="pf-field">
            <span>Rule Name</span>
            <input
              value={draft.name}
              onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))}
              placeholder="e.g. Rent savings"
              required
            />
          </label>
          <div className="mn-field-row">
            <label className="pf-field">
              <span>Destination</span>
              <select
                value={draft.destination}
                onChange={(e) => setDraft((d) => ({ ...d, destination: e.target.value as Draft['destination'] }))}
                disabled={editing !== 'new'}
              >
                <option value="save">Save to wallet</option>
                <option value="transfer">Transfer to account</option>
                <option value="bills">Pay a bill</option>
              </select>
            </label>
            <label className="pf-field">
              <span>Priority (1 runs first)</span>
              <input
                type="number"
                min={1}
                max={10}
                value={draft.priority}
                onChange={(e) => setDraft((d) => ({ ...d, priority: e.target.value }))}
              />
            </label>
          </div>

          {draft.destination === 'save' ? (
            <label className="pf-field">
              <span>Wallet</span>
              <select
                value={draft.wallet_id}
                onChange={(e) => setDraft((d) => ({ ...d, wallet_id: e.target.value }))}
              >
                <option value="">Default savings wallet</option>
                {wallets.map((wallet) => (
                  <option key={wallet.id} value={wallet.id}>
                    {wallet.name}
                  </option>
                ))}
              </select>
            </label>
          ) : (
            <>
              <label className="pf-field">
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
                <p className="m-hint">Test mode: choose Zenith Bank (057) with account 1000000001 for sandbox payouts.</p>
              ) : null}
              <label className="pf-field">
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
              <button type="button" className="m-resolve-btn" onClick={resolveAccount} disabled={resolving}>
                {resolving ? 'Resolving…' : draft.account_name ? `Verified: ${draft.account_name}` : 'Resolve account'}
              </button>
              <label className="pf-field">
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

          <div className="mn-field-row">
            <label className="pf-field">
              <span>Allocation Method</span>
              <select
                value={draft.allocation_method}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, allocation_method: e.target.value as Draft['allocation_method'] }))
                }
              >
                <option value="percentage">Percentage</option>
                <option value="fixed">Fixed amount</option>
              </select>
            </label>
            {draft.allocation_method === 'percentage' ? (
              <label className="pf-field">
                <span>Percent of Salary</span>
                <input
                  inputMode="decimal"
                  value={draft.percent}
                  onChange={(e) => setDraft((d) => ({ ...d, percent: e.target.value }))}
                  placeholder="10"
                  required
                />
              </label>
            ) : (
              <label className="pf-field">
                <span>Amount (₦)</span>
                <input
                  inputMode="decimal"
                  value={draft.amount}
                  onChange={(e) => setDraft((d) => ({ ...d, amount: e.target.value }))}
                  placeholder="50,000"
                  required
                />
              </label>
            )}
          </div>
          <p className="m-soft-note mn-field-hint">{activePercent.toFixed(2)}% active by percentage right now.</p>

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

          <div className="m-sheet-actions">
            <button type="button" className="m-btn-ghost" onClick={closeEditor} disabled={busy}>
              Cancel
            </button>
            <button type="submit" className="m-btn-primary" disabled={busy}>
              {busy ? 'Saving…' : editing === 'new' ? 'Add Rule' : 'Save Changes'}
            </button>
          </div>
        </form>
      </div>
    </div>
  ) : undefined

  if (loading) {
    return (
      <MobileShell title="Split Rules" tabbar>
        <div className="pf-empty">Loading split rules…</div>
      </MobileShell>
    )
  }

  return (
    <MobileShell
      title="Split Rules"
      tabbar
      right={
        <button type="button" className="m-top-action" onClick={openNew}>
          Add
        </button>
      }
      overlay={sheetNode}
    >
      {notice && !editing ? <Alert tone="success">{notice}</Alert> : null}
      {error && !editing ? <Alert tone="danger">{error}</Alert> : null}
      {user?.kyc_status !== 'approved' ? (
        <Alert tone="warning">Identity verification is required before a rule can be active.</Alert>
      ) : null}
      {!user?.email_verified ? <Alert tone="warning">Verify your email to edit rules.</Alert> : null}

      <div className="mn-stats">
        <div className="pf-card mn-stat">
          <span>Active percentage</span>
          <strong className={activePercent > 100 ? 'mn-danger' : ''}>{activePercent.toFixed(2)}%</strong>
          <em>{activePercent > 100 ? 'Over 100% — pause a rule' : 'of salary by percentage'}</em>
        </div>
        <div className="pf-card mn-stat">
          <span>Active rules</span>
          <strong>
            {activeCount}
            <small> / {rules.length}</small>
          </strong>
          <em>of total rules</em>
        </div>
        <div className="pf-card mn-stat">
          <span>Available salary</span>
          <strong>{koboToNaira(preview?.salary_available_kobo ?? 0)}</strong>
          <em>{preview ? `${preview.items.length} planned allocations` : 'No preview'}</em>
        </div>
        <div className="pf-card mn-stat">
          <span>Priority order</span>
          <strong>1 → 10</strong>
          <em>Lower runs first</em>
        </div>
      </div>

      {rules.length === 0 ? (
        <div className="pf-empty">
          <p>No rules yet. Add a rule for savings, a transfer, or a bill. Fixed and percentage amounts are supported.</p>
          <button type="button" className="p-btn pf-empty-btn" onClick={openNew}>
            Create Your First Rule
          </button>
        </div>
      ) : (
        <>
          <h2 className="pf-section-title">Your rules</h2>
          <div className="sp-rule-list">
            {rules
              .slice()
              .sort((a, b) => a.priority - b.priority)
              .map((rule) => (
                <article className={`sp-rule-card mn-rule-card ${rule.active ? 'active' : ''}`} key={rule.id}>
                  <div className="sp-rule-top">
                    <div className="mn-rule-head">
                      <span className="priority-badge">{rule.priority}</span>
                      <div className="sp-rule-name">
                        <strong>{rule.name}</strong>
                        <span>
                          {titleCase(rule.destination)} ·{' '}
                          {rule.allocation_method === 'fixed'
                            ? koboToNaira(rule.amount_kobo ?? 0)
                            : `${(rule.value_bps / 100).toFixed(2)}%`}
                        </span>
                      </div>
                    </div>
                    <StatusBadge status={rule.status} />
                  </div>
                  <div className="mn-rule-meta">
                    {rule.wallet_id ? <span>Wallet rule</span> : null}
                    {rule.bank_name ? <span>{rule.bank_name}</span> : null}
                    {rule.account_number ? <span className="mono">{rule.account_number}</span> : null}
                    {rule.account_name ? <span>{rule.account_name}</span> : null}
                    {rule.created_at ? <span>Created {formatDate(rule.created_at)}</span> : null}
                  </div>
                  <div className="mn-rule-actions">
                    <button type="button" className="mn-mini-btn" onClick={() => openEdit(rule)} disabled={busy}>
                      Edit
                    </button>
                    <button
                      type="button"
                      className={`mn-mini-btn ${rule.active ? '' : 'primary'}`}
                      onClick={() => void toggle(rule)}
                      disabled={busy}
                    >
                      {rule.active ? 'Pause' : rule.status === 'paused' ? 'Resume' : 'Activate'}
                    </button>
                    <button
                      type="button"
                      className="mn-mini-btn danger"
                      onClick={() => void remove(rule)}
                      disabled={busy}
                    >
                      Delete
                    </button>
                  </div>
                </article>
              ))}
          </div>
        </>
      )}

      <section className="pf-card mn-preview-card">
        <div className="mn-card-head">
          <h2>Run Preview</h2>
          <button type="button" className="mn-mini-btn" onClick={() => void loadPreview()} disabled={previewing}>
            {previewing ? 'Refreshing…' : 'Refresh'}
          </button>
        </div>
        {!preview || preview.items.length === 0 ? (
          <p className="wl-empty">The preview appears when you have active rules and salary available.</p>
        ) : (
          <div className="mn-preview-body">
            <div className="preview-total">
              <span>Salary available</span>
              <strong>{koboToNaira(preview.salary_available_kobo)}</strong>
            </div>
            <div className="preview-list">
              {preview.items.map((item, index) => (
                <div className="preview-row" key={`${item.rule_id ?? item.name}-${index}`}>
                  <span className={`dot ${item.status === 'skipped' ? 'dot-danger' : 'dot-success'}`} />
                  <div className="grow">
                    <strong>{item.name}</strong>
                    <span className="muted small">
                      {item.allocation_method === 'fixed'
                        ? 'Fixed amount'
                        : `${(item.value_bps / 100).toFixed(2)}%`}
                      {item.status === 'skipped' ? ` · ${titleCase(item.skip_reason ?? 'skipped')}` : ''}
                    </span>
                  </div>
                  <span className="strong">{koboToNaira(item.amount_kobo)}</span>
                </div>
              ))}
            </div>
            <div className="preview-summary">
              <div>
                <span className="muted">Allocated</span>
                <strong>{koboToNaira(preview.allocated_kobo)}</strong>
              </div>
              <div>
                <span className="muted">Left in salary</span>
                <strong>{koboToNaira(preview.remainder_kobo)}</strong>
              </div>
            </div>
            <button
              type="button"
              className="p-btn mn-split-now"
              onClick={() => void runNow()}
              disabled={running || activeCount === 0 || preview.salary_available_kobo <= 0}
            >
              {running ? 'Splitting…' : 'Split Now'}
            </button>
            <p className="m-soft-note">
              Run now uses an idempotency key; a repeated tap cannot send a transfer twice.
            </p>
          </div>
        )}
      </section>

      <section className="pf-card mn-how-card">
        <h2>How it works</h2>
        <ol className="steps-list">
          <li>Percentage rules are calculated from the salary amount.</li>
          <li>Fixed rules take their exact amount when enough remains.</li>
          <li>When money runs out, remaining rules are skipped and shown in history.</li>
          <li>Active percentages must not exceed 100%.</li>
        </ol>
      </section>
    </MobileShell>
  )
}
