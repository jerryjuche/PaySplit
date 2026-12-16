import { useEffect, useMemo, useState } from 'react'
import { api } from '../api'
import { useAuth } from '../auth'
import { useLiveEvent } from '../live'
import type { Bank, SplitPreview, SplitRule, Wallet } from '../types'
import {
  Alert,
  Badge,
  Button,
  Card,
  Empty,
  Field,
  Input,
  Loading,
  PageHeader,
  Select,
  StatusBadge,
  formatDate,
  koboToNaira,
  nairaToKobo,
  titleCase,
} from '../ui'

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
    setBusy(true)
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
      setBusy(false)
      return
    }
    if (isFixed && amountKobo <= 0) {
      setError('Enter a fixed amount greater than zero.')
      setBusy(false)
      return
    }
    if (draft.destination !== 'save' && (!payload.account_number || !payload.bank_code)) {
      setError('Transfers and bills need an account number and bank.')
      setBusy(false)
      return
    }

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
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not run the split.')
    } finally {
      setRunning(false)
    }
  }

  if (loading) return <Loading label="Loading split rules…" />

  return (
    <>
      <PageHeader
        eyebrow="Automation"
        title="Split rules"
        description="Choose where each salary naira goes. Rules run by priority until the salary is used."
        action={<Button onClick={openNew}>Add rule</Button>}
      />
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="danger">{error}</Alert> : null}
      {user?.kyc_status !== 'approved' ? (
        <Alert tone="warning">Identity verification is required before a rule can be active.</Alert>
      ) : null}
      {!user?.email_verified ? <Alert tone="warning">Verify your email to edit rules.</Alert> : null}

      <div className="stats-grid">
        <div className="stat stat-accent">
          <div className="stat-label">Active percentage</div>
          <div className="stat-value">{activePercent.toFixed(2)}%</div>
          <div className={`stat-note ${activePercent > 100 ? 'text-danger' : ''}`}>
            {activePercent > 100 ? 'Over 100% — pause a rule' : 'of salary allocated by percentage'}
          </div>
        </div>
        <div className="stat">
          <div className="stat-label">Active rules</div>
          <div className="stat-value">{activeCount}</div>
          <div className="stat-note">of {rules.length} total</div>
        </div>
        <div className="stat">
          <div className="stat-label">Available salary</div>
          <div className="stat-value">{koboToNaira(preview?.salary_available_kobo ?? 0)}</div>
          <div className="stat-note">{preview ? `${preview.items.length} planned allocations` : 'No preview'}</div>
        </div>
        <div className="stat">
          <div className="stat-label">Priority order</div>
          <div className="stat-value">1 → 10</div>
          <div className="stat-note">Lower runs first</div>
        </div>
      </div>

      <div className="grid rules-layout">
        <div className="stack gap">
          {rules.length === 0 ? (
            <Card>
              <Empty
                title="No rules yet"
                message="Add a rule for savings, a transfer, or a bill. Fixed and percentage amounts are supported."
                action={<Button onClick={openNew}>Create your first rule</Button>}
              />
            </Card>
          ) : (
            rules
              .slice()
              .sort((a, b) => a.priority - b.priority)
              .map((rule) => (
                <article className={`rule-card ${rule.active ? 'active' : ''}`} key={rule.id}>
                  <div className="priority-badge">{rule.priority}</div>
                  <div className="grow">
                    <div className="rule-title">
                      <strong>{rule.name}</strong>
                      <StatusBadge status={rule.status} />
                    </div>
                    <div className="rule-meta">
                      <span>{titleCase(rule.destination)}</span>
                      <span>
                        {rule.allocation_method === 'fixed'
                          ? koboToNaira(rule.amount_kobo ?? 0)
                          : `${(rule.value_bps / 100).toFixed(2)}%`}
                      </span>
                      {rule.wallet_id ? <span>Wallet rule</span> : null}
                      {rule.account_number ? <span className="mono">{rule.account_number}</span> : null}
                      {rule.bank_name ? <span>{rule.bank_name}</span> : null}
                    </div>
                    {rule.account_name ? <p className="muted small">{rule.account_name}</p> : null}
                    <div className="muted tiny">Created {formatDate(rule.created_at)}</div>
                  </div>
                  <div className="rule-actions">
                    <Button variant="ghost" onClick={() => openEdit(rule)}>
                      Edit
                    </Button>
                    <Button variant={rule.active ? 'secondary' : 'primary'} onClick={() => toggle(rule)}>
                      {rule.active ? 'Pause' : rule.status === 'paused' ? 'Resume' : 'Activate'}
                    </Button>
                    <Button variant="ghost" className="text-danger" onClick={() => remove(rule)}>
                      Delete
                    </Button>
                  </div>
                </article>
              ))
          )}
        </div>

        <div className="stack gap">
          <Card
            title="Run preview"
            action={
              <Button variant="ghost" onClick={loadPreview} loading={previewing}>
                Refresh
              </Button>
            }
          >
            {!preview || preview.items.length === 0 ? (
              <Empty
                title="Nothing to preview"
                message="The preview appears when you have active rules and salary available."
              />
            ) : (
              <div className="stack">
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
                <Button
                  onClick={runNow}
                  loading={running}
                  disabled={activeCount === 0 || preview.salary_available_kobo <= 0}
                  className="btn-block"
                >
                  Split now
                </Button>
                <p className="muted tiny">
                  Run now uses an idempotency key; a repeated click cannot send a transfer twice.
                </p>
              </div>
            )}
          </Card>
          <Card title="How it works">
            <ol className="steps-list">
              <li>Percentage rules are calculated from the salary amount.</li>
              <li>Fixed rules take their exact amount when enough remains.</li>
              <li>When money runs out, remaining rules are skipped and shown in history.</li>
              <li>Active percentages must not exceed 100%.</li>
            </ol>
          </Card>
        </div>
      </div>

      {editing ? (
        <div className="modal-backdrop" role="presentation" onMouseDown={() => !busy && setEditing(null)}>
          <div className="modal" role="dialog" aria-modal="true" onMouseDown={(e) => e.stopPropagation()}>
            <div className="modal-head">
              <div>
                <div className="eyebrow">{editing === 'new' ? 'New rule' : 'Edit rule'}</div>
                <h2>{editing === 'new' ? 'Add a split rule' : editing.name}</h2>
              </div>
              <button className="icon-btn" onClick={() => setEditing(null)} aria-label="Close">
                ×
              </button>
            </div>
            <form onSubmit={save} className="stack">
              <Field label="Rule name">
                <Input
                  value={draft.name}
                  onChange={(e) => setDraft((d) => ({ ...d, name: e.target.value }))}
                  placeholder="Rent savings"
                  required
                />
              </Field>
              <div className="form-grid two">
                <Field label="Destination">
                  <Select
                    value={draft.destination}
                    onChange={(e) =>
                      setDraft((d) => ({ ...d, destination: e.target.value as Draft['destination'] }))
                    }
                    disabled={editing !== 'new'}
                  >
                    <option value="save">Save to wallet</option>
                    <option value="transfer">Transfer to account</option>
                    <option value="bills">Pay a bill</option>
                  </Select>
                </Field>
                <Field label="Priority" hint="1 runs first, 10 runs last.">
                  <Input
                    type="number"
                    min={1}
                    max={10}
                    value={draft.priority}
                    onChange={(e) => setDraft((d) => ({ ...d, priority: e.target.value }))}
                  />
                </Field>
              </div>

              {draft.destination === 'save' ? (
                <Field label="Wallet">
                  <Select
                    value={draft.wallet_id}
                    onChange={(e) => setDraft((d) => ({ ...d, wallet_id: e.target.value }))}
                  >
                    <option value="">Default savings wallet</option>
                    {wallets.map((wallet) => (
                      <option key={wallet.id} value={wallet.id}>
                        {wallet.name}
                      </option>
                    ))}
                  </Select>
                </Field>
              ) : (
                <div className="stack">
                  <Field
                    label="Bank"
                    hint={testMode ? 'Test mode: choose Zenith Bank (057) with account 1000000001 for sandbox payouts.' : undefined}
                  >
                    <Select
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
                    </Select>
                  </Field>
                  <Field label="Account number">
                    <Input
                      inputMode="numeric"
                      maxLength={10}
                      value={draft.account_number}
                      onChange={(e) =>
                        setDraft((d) => ({ ...d, account_number: e.target.value.replace(/\D/g, '') }))
                      }
                      placeholder="0123456789"
                      required
                    />
                  </Field>
                  <div className="row gap end">
                    <Button type="button" variant="secondary" onClick={resolveAccount} loading={resolving}>
                      Resolve account
                    </Button>
                  </div>
                  <Field label="Account name">
                    <Input
                      value={draft.account_name}
                      onChange={(e) => setDraft((d) => ({ ...d, account_name: e.target.value }))}
                      placeholder="Resolved name"
                      required
                    />
                  </Field>
                </div>
              )}

              <div className="form-grid two">
                <Field label="Allocation method">
                  <Select
                    value={draft.allocation_method}
                    onChange={(e) =>
                      setDraft((d) => ({ ...d, allocation_method: e.target.value as Draft['allocation_method'] }))
                    }
                  >
                    <option value="percentage">Percentage</option>
                    <option value="fixed">Fixed amount</option>
                  </Select>
                </Field>
                {draft.allocation_method === 'percentage' ? (
                  <Field label="Percent of salary" hint={`${activePercent.toFixed(2)}% active now`}>
                    <Input
                      inputMode="decimal"
                      value={draft.percent}
                      onChange={(e) => setDraft((d) => ({ ...d, percent: e.target.value }))}
                      placeholder="10"
                      required
                    />
                  </Field>
                ) : (
                  <Field label="Amount (₦)">
                    <Input
                      inputMode="decimal"
                      value={draft.amount}
                      onChange={(e) => setDraft((d) => ({ ...d, amount: e.target.value }))}
                      placeholder="50,000"
                      required
                    />
                  </Field>
                )}
              </div>

              <label className="switch-row">
                <input
                  type="checkbox"
                  checked={draft.active}
                  onChange={(e) => setDraft((d) => ({ ...d, active: e.target.checked }))}
                />
                <span>
                  <strong>Activate immediately</strong>
                  <small>Requires verified identity and email.</small>
                </span>
              </label>

              <div className="modal-actions">
                <Button type="button" variant="ghost" onClick={() => setEditing(null)}>
                  Cancel
                </Button>
                <Button type="submit" loading={busy}>
                  {editing === 'new' ? 'Add rule' : 'Save changes'}
                </Button>
              </div>
            </form>
          </div>
        </div>
      ) : null}

      {activePercent > 100 ? <Badge tone="danger">Percentage total exceeds 100%</Badge> : null}
    </>
  )
}
